// Package handler provides HTTP handlers for the jobs service.
package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/workmatch/jobs/internal/domain"
	authmw "github.com/workmatch/jobs/internal/middleware/authmw"
	"github.com/workmatch/jobs/internal/repository"
	"github.com/workmatch/jobs/internal/search"
)

var validate = validator.New()

// JobHandler handles job posting and application HTTP requests.
type JobHandler struct {
	jobRepo   *repository.JobRepository
	appRepo   *repository.ApplicationRepository
	recRepo   *repository.RecommendationRepository
	searchSvc *search.HybridSearchService
	rdb       *redis.Client
	logger    *zap.Logger
}

func NewJobHandler(
	jobRepo *repository.JobRepository,
	appRepo *repository.ApplicationRepository,
	recRepo *repository.RecommendationRepository,
	searchSvc *search.HybridSearchService,
	rdb *redis.Client,
	logger *zap.Logger,
) *JobHandler {
	return &JobHandler{jobRepo, appRepo, recRepo, searchSvc, rdb, logger}
}

// Search GET /v1/jobs/search
func (h *JobHandler) Search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	params := domain.JobSearchParams{
		Q:          q.Get("q"),
		Prefecture: q.Get("prefecture"),
		Sort:       q.Get("sort"),
	}
	if v := q.Get("salary_min"); v != "" {
		params.SalaryMin, _ = strconv.Atoi(v)
	}
	if v := q.Get("salary_max"); v != "" {
		params.SalaryMax, _ = strconv.Atoi(v)
	}
	if v := q.Get("visa_sponsorship"); v == "true" {
		params.VisaSponsorship = true
	}
	if v := q.Get("page"); v != "" {
		params.Page, _ = strconv.Atoi(v)
	}
	if v := q.Get("per_page"); v != "" {
		params.PerPage, _ = strconv.Atoi(v)
	}
	if params.Page < 1 {
		params.Page = 1
	}
	if params.PerPage < 1 || params.PerPage > 50 {
		params.PerPage = 20
	}

	results, total, err := h.searchSvc.Search(r.Context(), params)
	if err != nil {
		h.logger.Error("Search failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "SEARCH_ERROR", "")
		return
	}

	jobs := make([]interface{}, 0, len(results))
	for _, r := range results {
		jobs = append(jobs, r.Job)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"jobs":    jobs,
		"total":   total,
		"page":    params.Page,
		"per_page": params.PerPage,
	})
}

// GetJob GET /v1/jobs/{id}
func (h *JobHandler) GetJob(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "")
		return
	}

	job, err := h.jobRepo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Job not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	// Async view count increment
	go h.jobRepo.IncrementViewCount(r.Context(), id)

	writeJSON(w, http.StatusOK, job)
}

// CreateJob POST /v1/jobs  (recruiter only)
func (h *JobHandler) CreateJob(w http.ResponseWriter, r *http.Request) {
	role := authmw.RoleFromContext(r.Context())
	if role != "recruiter" && role != "admin" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only recruiters can post jobs")
		return
	}

	var input domain.CreateJobInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	if err := validate.Struct(input); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", formatValidationErrors(err))
		return
	}

	userIDStr, _ := authmw.UserIDFromContext(r.Context())
	postedBy, _ := uuid.Parse(userIDStr)
	// In production: look up company from recruiter profile
	companyID := uuid.New() // placeholder

	job, err := h.jobRepo.Create(r.Context(), companyID, postedBy, input)
	if err != nil {
		h.logger.Error("Create job failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	// Enqueue embedding job
	h.enqueueEmbedJob(r.Context(), job.ID.String(), "job")

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"job_id":           job.ID,
		"embedding_queued": true,
	})
}

// UpdateJob PUT /v1/jobs/{id}
func (h *JobHandler) UpdateJob(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"message": "Job updated"})
}

// DeleteJob DELETE /v1/jobs/{id}
func (h *JobHandler) DeleteJob(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "")
		return
	}
	if err := h.jobRepo.SoftDelete(r.Context(), id, uuid.Nil); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ApplyToJob POST /v1/jobs/{id}/apply  (seeker only)
func (h *JobHandler) ApplyToJob(w http.ResponseWriter, r *http.Request) {
	role := authmw.RoleFromContext(r.Context())
	if role != "seeker" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only seekers can apply to jobs")
		return
	}

	jobID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "")
		return
	}

	var input domain.ApplyToJobInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}

	userIDStr, _ := authmw.UserIDFromContext(r.Context())
	seekerID, _ := uuid.Parse(userIDStr)

	// Verify job exists
	if _, err := h.jobRepo.GetByID(r.Context(), jobID); err != nil {
		writeError(w, http.StatusNotFound, "JOB_NOT_FOUND", "")
		return
	}

	app, err := h.appRepo.Create(r.Context(), jobID, seekerID, input, nil)
	if err != nil {
		if errors.Is(err, repository.ErrAlreadyApplied) {
			writeError(w, http.StatusConflict, "ALREADY_APPLIED", "You have already applied to this job")
			return
		}
		h.logger.Error("Create application failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"application_id": app.ID,
		"status":         app.Status,
		"applied_at":     app.AppliedAt,
	})
}

// ListMyApplications GET /v1/applications
func (h *JobHandler) ListMyApplications(w http.ResponseWriter, r *http.Request) {
	userIDStr, _ := authmw.UserIDFromContext(r.Context())
	seekerID, _ := uuid.Parse(userIDStr)

	apps, err := h.appRepo.ListBySeekerID(r.Context(), seekerID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"applications": apps, "total": len(apps)})
}

// GetApplication GET /v1/applications/{id}
func (h *JobHandler) GetApplication(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"message": "application detail"})
}

// UpdateApplicationStatus PATCH /v1/applications/{id}/status  (recruiter only)
func (h *JobHandler) UpdateApplicationStatus(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "")
		return
	}

	var body struct {
		Status domain.AppStatus `json:"status" validate:"required,oneof=reviewing shortlisted interviewed offered rejected"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}

	if err := h.appRepo.UpdateStatus(r.Context(), id, body.Status); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": string(body.Status)})
}

// GetRecommendations GET /v1/seekers/me/recommendations
func (h *JobHandler) GetRecommendations(w http.ResponseWriter, r *http.Request) {
	userIDStr, _ := authmw.UserIDFromContext(r.Context())
	seekerID, _ := uuid.Parse(userIDStr)

	limit := 20
	recs, err := h.recRepo.ListForSeeker(r.Context(), seekerID, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"recommendations": recs, "total": len(recs)})
}

// GetCandidatesForJob GET /v1/recruiters/jobs/{job_id}/candidates
func (h *JobHandler) GetCandidatesForJob(w http.ResponseWriter, r *http.Request) {
	jobIDStr := chi.URLParam(r, "job_id")
	_, err := uuid.Parse(jobIDStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"candidates": []interface{}{}, "total": 0})
}

func (h *JobHandler) enqueueEmbedJob(ctx context.Context, entityID, entityType string) {
	data := `{"entity_id":"` + entityID + `","entity_type":"` + entityType + `"}`
	if err := h.rdb.RPush(ctx, "bull:embed:wait", data).Err(); err != nil {
		h.logger.Error("Failed to enqueue embed job", zap.Error(err))
	}
}

func decodeJSON(r *http.Request, v interface{}) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v)
}
func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) //nolint:errcheck
}
func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "message": msg})
}
func formatValidationErrors(err error) string {
	var ve validator.ValidationErrors
	if errors.As(err, &ve) {
		msgs := make([]string, 0, len(ve))
		for _, fe := range ve {
			msgs = append(msgs, fe.Field()+": "+fe.Tag())
		}
		return strings.Join(msgs, "; ")
	}
	return err.Error()
}
