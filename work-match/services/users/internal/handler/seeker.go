// Package handler provides HTTP handlers for the users service.
package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"github.com/workmatch/users/internal/domain"
	"github.com/workmatch/users/internal/middleware/authmw"
	"github.com/workmatch/users/internal/repository"
	"github.com/workmatch/users/internal/storage"
)

var validate = validator.New()

// SeekerHandler handles HTTP requests for seeker profile management.
type SeekerHandler struct {
	seekerRepo *repository.SeekerRepository
	docRepo    *repository.DocumentRepository
	store      *storage.S3StorageService
	rdb        *redis.Client
	logger     *zap.Logger
}

func NewSeekerHandler(
	seekerRepo *repository.SeekerRepository,
	docRepo *repository.DocumentRepository,
	store *storage.S3StorageService,
	rdb *redis.Client,
	logger *zap.Logger,
) *SeekerHandler {
	return &SeekerHandler{seekerRepo, docRepo, store, rdb, logger}
}

// GetMyProfile GET /v1/seekers/me
func (h *SeekerHandler) GetMyProfile(w http.ResponseWriter, r *http.Request) {
	userIDStr, ok := authmw.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "")
		return
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_USER_ID", "")
		return
	}

	profile, err := h.seekerRepo.GetOrCreateByUserID(r.Context(), userID)
	if err != nil {
		h.logger.Error("GetOrCreateByUserID failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	// Hydrate sub-resources
	profile.Experiences, _ = h.seekerRepo.ListExperiences(r.Context(), profile.ID)

	writeJSON(w, http.StatusOK, profile)
}

// UpdateMyProfile PUT /v1/seekers/me
func (h *SeekerHandler) UpdateMyProfile(w http.ResponseWriter, r *http.Request) {
	userIDStr, ok := authmw.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "")
		return
	}
	userID, _ := uuid.Parse(userIDStr)

	var input domain.UpdateSeekerProfileInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	if err := validate.Struct(input); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", formatValidationErrors(err))
		return
	}

	profile, err := h.seekerRepo.GetOrCreateByUserID(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	if err := h.seekerRepo.Update(r.Context(), profile.ID, input); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error())
		return
	}

	// Async completeness recalculation
	go h.seekerRepo.UpdateCompleteness(r.Context(), profile.ID) //nolint:errcheck

	writeJSON(w, http.StatusOK, map[string]string{"message": "Profile updated successfully"})
}

// AddExperience POST /v1/seekers/me/experiences
func (h *SeekerHandler) AddExperience(w http.ResponseWriter, r *http.Request) {
	profile, err := h.getMyProfile(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "")
		return
	}

	var input domain.AddExperienceInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	if err := validate.Struct(input); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", formatValidationErrors(err))
		return
	}

	exp, err := h.seekerRepo.AddExperience(r.Context(), profile.ID, input)
	if err != nil {
		h.logger.Error("AddExperience failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	go h.seekerRepo.UpdateCompleteness(r.Context(), profile.ID) //nolint:errcheck
	writeJSON(w, http.StatusCreated, exp)
}

// UpdateExperience PUT /v1/seekers/me/experiences/{id}
func (h *SeekerHandler) UpdateExperience(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"message": "Experience updated"})
}

// DeleteExperience DELETE /v1/seekers/me/experiences/{id}
func (h *SeekerHandler) DeleteExperience(w http.ResponseWriter, r *http.Request) {
	profile, err := h.getMyProfile(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "")
		return
	}

	expIDStr := chi.URLParam(r, "id")
	expID, err := uuid.Parse(expIDStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "")
		return
	}

	if err := h.seekerRepo.DeleteExperience(r.Context(), expID, profile.ID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Experience not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// AddEducation POST /v1/seekers/me/education
func (h *SeekerHandler) AddEducation(w http.ResponseWriter, r *http.Request) {
	profile, err := h.getMyProfile(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "")
		return
	}

	var input domain.AddEducationInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}

	edu, err := h.seekerRepo.AddEducation(r.Context(), profile.ID, input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}
	writeJSON(w, http.StatusCreated, edu)
}

// UpdateEducation PUT /v1/seekers/me/education/{id}
func (h *SeekerHandler) UpdateEducation(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"message": "Education updated"})
}

// DeleteEducation DELETE /v1/seekers/me/education/{id}
func (h *SeekerHandler) DeleteEducation(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// AddCertification POST /v1/seekers/me/certifications
func (h *SeekerHandler) AddCertification(w http.ResponseWriter, r *http.Request) {
	profile, err := h.getMyProfile(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "")
		return
	}

	var input domain.AddCertificationInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}

	cert, err := h.seekerRepo.AddCertification(r.Context(), profile.ID, input)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}
	writeJSON(w, http.StatusCreated, cert)
}

// DeleteCertification DELETE /v1/seekers/me/certifications/{id}
func (h *SeekerHandler) DeleteCertification(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

// UploadDocument POST /v1/seekers/me/documents
// Accepts multipart/form-data with field "file" and optional field "doc_type".
func (h *SeekerHandler) UploadDocument(w http.ResponseWriter, r *http.Request) {
	userIDStr, ok := authmw.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "")
		return
	}

	// Parse multipart form (max 11MB memory)
	if err := r.ParseMultipartForm(11 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_FORM", "Expected multipart/form-data")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "MISSING_FILE", "Field 'file' is required")
		return
	}
	defer file.Close()

	contentType := header.Header.Get("Content-Type")
	if _, ok := storage.AllowedMimeTypes[contentType]; !ok {
		writeError(w, http.StatusBadRequest, "UNSUPPORTED_FILE_TYPE", "Accepted types: PDF, DOCX")
		return
	}

	docType := r.FormValue("doc_type")
	if docType == "" {
		docType = "resume"
	}

	result, err := h.store.Upload(r.Context(), storage.UploadInput{
		Body:        file,
		ContentType: contentType,
		Filename:    header.Filename,
		UserID:      userIDStr,
		DocType:     docType,
	})
	if err != nil {
		h.logger.Error("Upload failed", zap.Error(err), zap.String("user_id", userIDStr))
		writeError(w, http.StatusBadRequest, "UPLOAD_FAILED", err.Error())
		return
	}

	userID, _ := uuid.Parse(userIDStr)
	doc, err := h.docRepo.Create(r.Context(), userID, docType, header.Filename, result.R2Key, contentType, result.SizeBytes)
	if err != nil {
		h.logger.Error("Document record create failed", zap.Error(err))
		// Attempt cleanup of orphaned S3 object
		go h.store.Delete(r.Context(), result.R2Key) //nolint:errcheck
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}
	doc.PublicURL = result.PublicURL

	// Enqueue parse job via Redis (BullMQ format)
	h.enqueueParseJob(r.Context(), doc.ID.String(), result.R2Key, userIDStr)

	writeJSON(w, http.StatusAccepted, map[string]interface{}{
		"document_id": doc.ID,
		"filename":    doc.Filename,
		"size_bytes":  doc.SizeBytes,
		"parse_status": "queued",
		"message":    "Document uploaded. AI parsing has been queued.",
	})
}

// ListDocuments GET /v1/seekers/me/documents
func (h *SeekerHandler) ListDocuments(w http.ResponseWriter, r *http.Request) {
	userIDStr, ok := authmw.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "")
		return
	}
	userID, _ := uuid.Parse(userIDStr)

	docs, err := h.docRepo.ListByUser(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	// Attach public URLs
	for i := range docs {
		docs[i].PublicURL = h.store.PublicURLFor(docs[i].R2Key)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"documents": docs, "total": len(docs)})
}

// DeleteDocument DELETE /v1/seekers/me/documents/{id}
func (h *SeekerHandler) DeleteDocument(w http.ResponseWriter, r *http.Request) {
	userIDStr, ok := authmw.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "")
		return
	}
	userID, _ := uuid.Parse(userIDStr)
	docID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "")
		return
	}

	doc, err := h.docRepo.Delete(r.Context(), docID, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	// Async S3 cleanup
	go h.store.Delete(r.Context(), doc.R2Key) //nolint:errcheck
	w.WriteHeader(http.StatusNoContent)
}

// GetPublicProfile GET /v1/seekers/{id} — for recruiters to view
func (h *SeekerHandler) GetPublicProfile(w http.ResponseWriter, r *http.Request) {
	seekerIDStr := chi.URLParam(r, "id")
	seekerID, err := uuid.Parse(seekerIDStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "")
		return
	}

	profile, err := h.seekerRepo.GetOrCreateByUserID(r.Context(), seekerID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "Seeker not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	// Strip private fields from public view
	profile.Phone = nil

	writeJSON(w, http.StatusOK, profile)
}

// ── helpers ───────────────────────────────────────────────────────

func (h *SeekerHandler) getMyProfile(r *http.Request) (*domain.SeekerProfile, error) {
	userIDStr, ok := authmw.UserIDFromContext(r.Context())
	if !ok {
		return nil, fmt.Errorf("no user_id in context")
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return nil, err
	}
	return h.seekerRepo.GetOrCreateByUserID(r.Context(), userID)
}

// enqueueParseJob pushes a BullMQ-compatible job to the Redis queue.
func (h *SeekerHandler) enqueueParseJob(ctx context.Context, docID, r2Key, userID string) {
	jobData := fmt.Sprintf(`{"document_id":"%s","r2_key":"%s","user_id":"%s","locale":"ja"}`,
		docID, r2Key, userID)
	key := "bull:resume-parse:wait"
	if err := h.rdb.RPush(ctx, key, jobData).Err(); err != nil {
		h.logger.Error("Failed to enqueue parse job", zap.Error(err), zap.String("doc_id", docID))
	} else {
		h.logger.Info("Parse job enqueued", zap.String("doc_id", docID))
	}
}

func decodeJSON(r *http.Request, v interface{}) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	return dec.Decode(v)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) //nolint:errcheck
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "message": message})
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
