// Package repository provides PostgreSQL data access for the users service.
package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"github.com/workmatch/users/internal/domain"
)

var ErrNotFound = errors.New("record not found")

// SeekerRepository handles all database operations for seeker profiles.
type SeekerRepository struct {
	db     *pgxpool.Pool
	logger *zap.Logger
}

func NewSeekerRepository(db *pgxpool.Pool, logger *zap.Logger) *SeekerRepository {
	return &SeekerRepository{db: db, logger: logger}
}

// GetOrCreateByUserID fetches a seeker profile or creates a blank one if none exists.
func (r *SeekerRepository) GetOrCreateByUserID(ctx context.Context, userID uuid.UUID) (*domain.SeekerProfile, error) {
	const q = `
		SELECT id, user_id, name_kanji, name_kana, name_romaji, phone,
		       location_prefecture, location_city, visa_status, is_open_to_work,
		       desired_salary_min, desired_salary_max, language_scores,
		       summary_ja, summary_en, taxonomy_codes, vector_id, profile_completeness,
		       created_at, updated_at
		FROM seeker_profiles WHERE user_id = $1`

	p := &domain.SeekerProfile{}
	var langScoresRaw []byte
	err := r.db.QueryRow(ctx, q, userID).Scan(
		&p.ID, &p.UserID, &p.NameKanji, &p.NameKana, &p.NameRomaji, &p.Phone,
		&p.LocationPrefecture, &p.LocationCity, &p.VisaStatus, &p.IsOpenToWork,
		&p.DesiredSalaryMin, &p.DesiredSalaryMax, &langScoresRaw,
		&p.SummaryJA, &p.SummaryEN, &p.TaxonomyCodes, &p.VectorID, &p.ProfileCompleteness,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Auto-create blank profile
			return r.create(ctx, userID)
		}
		return nil, fmt.Errorf("get seeker by user_id: %w", err)
	}
	if langScoresRaw != nil {
		json.Unmarshal(langScoresRaw, &p.LanguageScores) //nolint
	}
	return p, nil
}

func (r *SeekerRepository) create(ctx context.Context, userID uuid.UUID) (*domain.SeekerProfile, error) {
	const q = `
		INSERT INTO seeker_profiles (id, user_id)
		VALUES ($1, $2)
		RETURNING id, user_id, name_kanji, name_kana, name_romaji, phone,
		          location_prefecture, location_city, visa_status, is_open_to_work,
		          desired_salary_min, desired_salary_max, language_scores,
		          summary_ja, summary_en, taxonomy_codes, vector_id, profile_completeness,
		          created_at, updated_at`
	p := &domain.SeekerProfile{}
	var langScoresRaw []byte
	err := r.db.QueryRow(ctx, q, uuid.New(), userID).Scan(
		&p.ID, &p.UserID, &p.NameKanji, &p.NameKana, &p.NameRomaji, &p.Phone,
		&p.LocationPrefecture, &p.LocationCity, &p.VisaStatus, &p.IsOpenToWork,
		&p.DesiredSalaryMin, &p.DesiredSalaryMax, &langScoresRaw,
		&p.SummaryJA, &p.SummaryEN, &p.TaxonomyCodes, &p.VectorID, &p.ProfileCompleteness,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create seeker profile: %w", err)
	}
	if langScoresRaw != nil {
		json.Unmarshal(langScoresRaw, &p.LanguageScores) //nolint
	}
	return p, nil
}

// Update applies allowed field updates to a seeker profile.
func (r *SeekerRepository) Update(ctx context.Context, seekerID uuid.UUID, input domain.UpdateSeekerProfileInput) error {
	langJSON, _ := json.Marshal(input.LanguageScores)
	const q = `
		UPDATE seeker_profiles SET
			name_kanji          = COALESCE($2, name_kanji),
			name_kana           = COALESCE($3, name_kana),
			name_romaji         = COALESCE($4, name_romaji),
			phone               = COALESCE($5, phone),
			location_prefecture = COALESCE($6, location_prefecture),
			location_city       = COALESCE($7, location_city),
			visa_status         = COALESCE($8::visa_type, visa_status),
			is_open_to_work     = COALESCE($9, is_open_to_work),
			desired_salary_min  = COALESCE($10, desired_salary_min),
			desired_salary_max  = COALESCE($11, desired_salary_max),
			language_scores     = CASE WHEN $12::text IS NOT NULL THEN $12::jsonb ELSE language_scores END,
			updated_at          = NOW()
		WHERE id = $1`

	var langArg *string
	if len(langJSON) > 2 {
		s := string(langJSON)
		langArg = &s
	}

	result, err := r.db.Exec(ctx, q,
		seekerID,
		input.NameKanji, input.NameKana, input.NameRomaji, input.Phone,
		input.LocationPrefecture, input.LocationCity, input.VisaStatus,
		input.IsOpenToWork, input.DesiredSalaryMin, input.DesiredSalaryMax, langArg,
	)
	if err != nil {
		return fmt.Errorf("update seeker profile: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AddExperience inserts a new work experience entry.
func (r *SeekerRepository) AddExperience(ctx context.Context, seekerID uuid.UUID, input domain.AddExperienceInput) (*domain.SeekerExperience, error) {
	const q = `
		INSERT INTO seeker_experiences
			(id, seeker_id, company_name, title, title_ja, description, skills, started_at, ended_at, is_current, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10,
			COALESCE((SELECT MAX(sort_order)+1 FROM seeker_experiences WHERE seeker_id=$2), 0))
		RETURNING id, seeker_id, company_name, title, title_ja, description, skills,
		          started_at, ended_at, is_current, sort_order`

	exp := &domain.SeekerExperience{}
	err := r.db.QueryRow(ctx, q,
		uuid.New(), seekerID, input.CompanyName, input.Title, input.TitleJA,
		input.Description, input.Skills, input.StartedAt, input.EndedAt, input.IsCurrent,
	).Scan(
		&exp.ID, &exp.SeekerID, &exp.CompanyName, &exp.Title, &exp.TitleJA,
		&exp.Description, &exp.Skills, &exp.StartedAt, &exp.EndedAt, &exp.IsCurrent, &exp.SortOrder,
	)
	if err != nil {
		return nil, fmt.Errorf("add experience: %w", err)
	}
	return exp, nil
}

// ListExperiences returns all work experiences for a seeker, ordered by start date descending.
func (r *SeekerRepository) ListExperiences(ctx context.Context, seekerID uuid.UUID) ([]domain.SeekerExperience, error) {
	const q = `
		SELECT id, seeker_id, company_name, title, title_ja, description, skills,
		       started_at, ended_at, is_current, sort_order
		FROM seeker_experiences WHERE seeker_id = $1 ORDER BY started_at DESC`

	rows, err := r.db.Query(ctx, q, seekerID)
	if err != nil {
		return nil, fmt.Errorf("list experiences: %w", err)
	}
	defer rows.Close()

	var exps []domain.SeekerExperience
	for rows.Next() {
		var e domain.SeekerExperience
		if err := rows.Scan(
			&e.ID, &e.SeekerID, &e.CompanyName, &e.Title, &e.TitleJA,
			&e.Description, &e.Skills, &e.StartedAt, &e.EndedAt, &e.IsCurrent, &e.SortOrder,
		); err != nil {
			return nil, err
		}
		exps = append(exps, e)
	}
	return exps, rows.Err()
}

// DeleteExperience removes an experience entry (only if it belongs to the seeker).
func (r *SeekerRepository) DeleteExperience(ctx context.Context, id, seekerID uuid.UUID) error {
	const q = `DELETE FROM seeker_experiences WHERE id = $1 AND seeker_id = $2`
	result, err := r.db.Exec(ctx, q, id, seekerID)
	if err != nil {
		return fmt.Errorf("delete experience: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AddEducation inserts a new education record.
func (r *SeekerRepository) AddEducation(ctx context.Context, seekerID uuid.UUID, input domain.AddEducationInput) (*domain.SeekerEducation, error) {
	const q = `
		INSERT INTO seeker_education
			(id, seeker_id, institution, institution_ja, degree, field, field_ja, graduated_at, gpa, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9,
			COALESCE((SELECT MAX(sort_order)+1 FROM seeker_education WHERE seeker_id=$2), 0))
		RETURNING id, seeker_id, institution, institution_ja, degree, field, field_ja, graduated_at, gpa, sort_order`

	edu := &domain.SeekerEducation{}
	err := r.db.QueryRow(ctx, q,
		uuid.New(), seekerID, input.Institution, input.InstitutionJA, input.Degree,
		input.Field, input.FieldJA, input.GraduatedAt, input.GPA,
	).Scan(
		&edu.ID, &edu.SeekerID, &edu.Institution, &edu.InstitutionJA, &edu.Degree,
		&edu.Field, &edu.FieldJA, &edu.GraduatedAt, &edu.GPA, &edu.SortOrder,
	)
	if err != nil {
		return nil, fmt.Errorf("add education: %w", err)
	}
	return edu, nil
}

// AddCertification inserts a certification record.
func (r *SeekerRepository) AddCertification(ctx context.Context, seekerID uuid.UUID, input domain.AddCertificationInput) (*domain.SeekerCertification, error) {
	const q = `
		INSERT INTO seeker_certifications (id, seeker_id, name, issuer, issued_at, expires_at, credential_url)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, seeker_id, name, issuer, issued_at, expires_at, credential_url`

	cert := &domain.SeekerCertification{}
	err := r.db.QueryRow(ctx, q,
		uuid.New(), seekerID, input.Name, input.Issuer, input.IssuedAt, input.ExpiresAt, input.CredentialURL,
	).Scan(
		&cert.ID, &cert.SeekerID, &cert.Name, &cert.Issuer, &cert.IssuedAt, &cert.ExpiresAt, &cert.CredentialURL,
	)
	if err != nil {
		return nil, fmt.Errorf("add certification: %w", err)
	}
	return cert, nil
}

// UpdateCompleteness recalculates and persists the profile completeness score.
func (r *SeekerRepository) UpdateCompleteness(ctx context.Context, seekerID uuid.UUID) error {
	const q = `
		UPDATE seeker_profiles SET
			profile_completeness = (
				CASE WHEN name_romaji IS NOT NULL THEN 15 ELSE 0 END +
				CASE WHEN phone IS NOT NULL THEN 10 ELSE 0 END +
				CASE WHEN visa_status IS NOT NULL THEN 15 ELSE 0 END +
				CASE WHEN desired_salary_min IS NOT NULL THEN 10 ELSE 0 END +
				CASE WHEN (SELECT COUNT(*) FROM seeker_experiences WHERE seeker_id=seeker_profiles.id) > 0 THEN 25 ELSE 0 END +
				CASE WHEN (SELECT COUNT(*) FROM seeker_education WHERE seeker_id=seeker_profiles.id) > 0 THEN 15 ELSE 0 END +
				CASE WHEN (SELECT COUNT(*) FROM documents WHERE user_id=seeker_profiles.user_id AND doc_type='resume' AND parse_status='done') > 0 THEN 10 ELSE 0 END
			),
			updated_at = NOW()
		WHERE id = $1`
	_, err := r.db.Exec(ctx, q, seekerID)
	return err
}

// CompanyRepository handles database operations for companies.
type CompanyRepository struct {
	db     *pgxpool.Pool
	logger *zap.Logger
}

func NewCompanyRepository(db *pgxpool.Pool, logger *zap.Logger) *CompanyRepository {
	return &CompanyRepository{db: db, logger: logger}
}

func (r *CompanyRepository) Create(ctx context.Context, input domain.CreateCompanyInput) (*domain.Company, error) {
	const q = `
		INSERT INTO companies (id, name, name_ja, description, website, size_range)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, name, name_ja, description, description_ja, website, logo_r2_key,
		          industry_code, size_range, founded_year, is_verified, subscription_tier,
		          created_at, updated_at`

	c := &domain.Company{}
	err := r.db.QueryRow(ctx, q,
		uuid.New(), input.Name, input.NameJA, input.Description, input.Website, input.SizeRange,
	).Scan(
		&c.ID, &c.Name, &c.NameJA, &c.Description, &c.DescriptionJA, &c.Website, &c.LogoR2Key,
		&c.IndustryCode, &c.SizeRange, &c.FoundedYear, &c.IsVerified, &c.SubscriptionTier,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create company: %w", err)
	}
	return c, nil
}

func (r *CompanyRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Company, error) {
	const q = `
		SELECT id, name, name_ja, description, description_ja, website, logo_r2_key,
		       industry_code, size_range, founded_year, is_verified, subscription_tier,
		       created_at, updated_at
		FROM companies WHERE id = $1`

	c := &domain.Company{}
	err := r.db.QueryRow(ctx, q, id).Scan(
		&c.ID, &c.Name, &c.NameJA, &c.Description, &c.DescriptionJA, &c.Website, &c.LogoR2Key,
		&c.IndustryCode, &c.SizeRange, &c.FoundedYear, &c.IsVerified, &c.SubscriptionTier,
		&c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get company: %w", err)
	}
	return c, nil
}

// DocumentRepository handles document record CRUD.
type DocumentRepository struct {
	db     *pgxpool.Pool
	logger *zap.Logger
}

func NewDocumentRepository(db *pgxpool.Pool, logger *zap.Logger) *DocumentRepository {
	return &DocumentRepository{db: db, logger: logger}
}

func (r *DocumentRepository) Create(ctx context.Context, userID uuid.UUID, docType, filename, r2Key, mimeType string, sizeBytes int64) (*domain.Document, error) {
	const q = `
		INSERT INTO documents (id, user_id, doc_type, filename, r2_key, mime_type, size_bytes)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, user_id, doc_type, filename, r2_key, mime_type, size_bytes, parse_status, parse_error, created_at`

	doc := &domain.Document{}
	err := r.db.QueryRow(ctx, q,
		uuid.New(), userID, docType, filename, r2Key, mimeType, sizeBytes,
	).Scan(
		&doc.ID, &doc.UserID, &doc.DocType, &doc.Filename, &doc.R2Key,
		&doc.MimeType, &doc.SizeBytes, &doc.ParseStatus, &doc.ParseError, &doc.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create document: %w", err)
	}
	return doc, nil
}

func (r *DocumentRepository) ListByUser(ctx context.Context, userID uuid.UUID) ([]domain.Document, error) {
	const q = `
		SELECT id, user_id, doc_type, filename, r2_key, mime_type, size_bytes, parse_status, parse_error, created_at
		FROM documents WHERE user_id = $1 ORDER BY created_at DESC`

	rows, err := r.db.Query(ctx, q, userID)
	if err != nil {
		return nil, fmt.Errorf("list documents: %w", err)
	}
	defer rows.Close()

	var docs []domain.Document
	for rows.Next() {
		var d domain.Document
		if err := rows.Scan(
			&d.ID, &d.UserID, &d.DocType, &d.Filename, &d.R2Key,
			&d.MimeType, &d.SizeBytes, &d.ParseStatus, &d.ParseError, &d.CreatedAt,
		); err != nil {
			return nil, err
		}
		docs = append(docs, d)
	}
	return docs, rows.Err()
}

func (r *DocumentRepository) Delete(ctx context.Context, id, userID uuid.UUID) (*domain.Document, error) {
	const q = `
		DELETE FROM documents WHERE id = $1 AND user_id = $2
		RETURNING id, r2_key`
	doc := &domain.Document{}
	err := r.db.QueryRow(ctx, q, id, userID).Scan(&doc.ID, &doc.R2Key)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("delete document: %w", err)
	}
	return doc, nil
}
