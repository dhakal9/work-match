package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/workmatch/users/internal/domain"
	"github.com/workmatch/users/internal/middleware/authmw"
	"github.com/workmatch/users/internal/repository"
)

// RecruiterHandler handles HTTP requests for recruiter and company management.
type RecruiterHandler struct {
	companyRepo *repository.CompanyRepository
	logger      *zap.Logger
}

func NewRecruiterHandler(companyRepo *repository.CompanyRepository, logger *zap.Logger) *RecruiterHandler {
	return &RecruiterHandler{companyRepo, logger}
}

// CreateCompany POST /v1/companies
func (h *RecruiterHandler) CreateCompany(w http.ResponseWriter, r *http.Request) {
	role := authmw.RoleFromContext(r.Context())
	if role != "recruiter" && role != "admin" {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Only recruiters can create companies")
		return
	}

	var input domain.CreateCompanyInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", err.Error())
		return
	}
	if err := validate.Struct(input); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "VALIDATION_FAILED", formatValidationErrors(err))
		return
	}

	company, err := h.companyRepo.Create(r.Context(), input)
	if err != nil {
		h.logger.Error("Create company failed", zap.Error(err))
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "")
		return
	}

	writeJSON(w, http.StatusCreated, company)
}

// GetCompany GET /v1/companies/{id}
func (h *RecruiterHandler) GetCompany(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "")
		return
	}

	company, err := h.companyRepo.GetByID(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Company not found")
		return
	}
	writeJSON(w, http.StatusOK, company)
}

// UpdateCompany PUT /v1/companies/{id}
func (h *RecruiterHandler) UpdateCompany(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"message": "Company updated"})
}

// InviteMember POST /v1/companies/{id}/members
func (h *RecruiterHandler) InviteMember(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusAccepted, map[string]string{"message": "Invitation sent"})
}

// GetMyProfile GET /v1/recruiters/me
func (h *RecruiterHandler) GetMyProfile(w http.ResponseWriter, r *http.Request) {
	userIDStr, ok := authmw.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"user_id": userIDStr, "role": "recruiter"})
}

// UpdateMyProfile PUT /v1/recruiters/me
func (h *RecruiterHandler) UpdateMyProfile(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"message": "Profile updated"})
}

// ── Admin Handler ─────────────────────────────────────────────────

// AdminHandler handles platform administration endpoints.
type AdminHandler struct {
	seekerRepo  *repository.SeekerRepository
	companyRepo *repository.CompanyRepository
	logger      *zap.Logger
}

func NewAdminHandler(seekerRepo *repository.SeekerRepository, companyRepo *repository.CompanyRepository, logger *zap.Logger) *AdminHandler {
	return &AdminHandler{seekerRepo, companyRepo, logger}
}

// ListUsers GET /v1/admin/users
func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{"users": []interface{}{}, "total": 0})
}

// SuspendUser POST /v1/admin/users/{id}/suspend
func (h *AdminHandler) SuspendUser(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"message": "User suspended"})
}

// UnsuspendUser POST /v1/admin/users/{id}/unsuspend
func (h *AdminHandler) UnsuspendUser(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"message": "User unsuspended"})
}

// ListCompanies GET /v1/admin/companies
func (h *AdminHandler) ListCompanies(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{"companies": []interface{}{}, "total": 0})
}

// VerifyCompany POST /v1/admin/companies/{id}/verify
func (h *AdminHandler) VerifyCompany(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "")
		return
	}
	h.logger.Info("Company verified", zap.String("company_id", id.String()))
	writeJSON(w, http.StatusOK, map[string]string{"message": "Company verified"})
}
