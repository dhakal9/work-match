// Package repository provides data access for the jobs service.
package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"github.com/workmatch/jobs/internal/domain"
)

var ErrNotFound = errors.New("not found")
var ErrAlreadyApplied = errors.New("already applied")

// JobRepository handles job posting database operations.
type JobRepository struct {
	db     *pgxpool.Pool
	logger *zap.Logger
}

func NewJobRepository(db *pgxpool.Pool, logger *zap.Logger) *JobRepository {
	return &JobRepository{db: db, logger: logger}
}

// Create inserts a new job posting and returns it with its generated ID.
func (r *JobRepository) Create(ctx context.Context, companyID, postedBy uuid.UUID, input domain.CreateJobInput) (*domain.JobPosting, error) {
	const q = `
		INSERT INTO job_postings
			(id, company_id, posted_by, title, title_ja, description, description_ja,
			 required_skills, preferred_skills, location_prefecture, location_city,
			 is_remote, is_hybrid, salary_min, salary_max, visa_sponsorship, expires_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		RETURNING id, company_id, posted_by, title, title_ja, description, description_ja,
		          required_skills, preferred_skills, location_prefecture, location_city,
		          is_remote, is_hybrid, salary_min, salary_max, visa_sponsorship,
		          is_active, expires_at, view_count, application_count, created_at, updated_at`

	j := &domain.JobPosting{}
	err := r.db.QueryRow(ctx, q,
		uuid.New(), companyID, postedBy,
		input.Title, input.TitleJA, input.Description, input.DescriptionJA,
		input.RequiredSkills, input.PreferredSkills,
		input.LocationPrefecture, input.LocationCity,
		input.IsRemote, input.IsHybrid,
		input.SalaryMin, input.SalaryMax, input.VisaSponsorship, input.ExpiresAt,
	).Scan(
		&j.ID, &j.CompanyID, &j.PostedBy, &j.Title, &j.TitleJA, &j.Description, &j.DescriptionJA,
		&j.RequiredSkills, &j.PreferredSkills, &j.LocationPrefecture, &j.LocationCity,
		&j.IsRemote, &j.IsHybrid, &j.SalaryMin, &j.SalaryMax, &j.VisaSponsorship,
		&j.IsActive, &j.ExpiresAt, &j.ViewCount, &j.ApplicationCount, &j.CreatedAt, &j.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create job: %w", err)
	}
	return j, nil
}

// GetByID fetches a single active job posting by its UUID.
func (r *JobRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.JobPosting, error) {
	const q = `
		SELECT id, company_id, posted_by, title, title_ja, description, description_ja,
		       required_skills, preferred_skills, location_prefecture, location_city,
		       is_remote, is_hybrid, salary_min, salary_max, visa_sponsorship,
		       is_active, expires_at, view_count, application_count, created_at, updated_at
		FROM job_postings WHERE id = $1 AND deleted_at IS NULL`

	j := &domain.JobPosting{}
	err := r.db.QueryRow(ctx, q, id).Scan(
		&j.ID, &j.CompanyID, &j.PostedBy, &j.Title, &j.TitleJA, &j.Description, &j.DescriptionJA,
		&j.RequiredSkills, &j.PreferredSkills, &j.LocationPrefecture, &j.LocationCity,
		&j.IsRemote, &j.IsHybrid, &j.SalaryMin, &j.SalaryMax, &j.VisaSponsorship,
		&j.IsActive, &j.ExpiresAt, &j.ViewCount, &j.ApplicationCount, &j.CreatedAt, &j.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get job by id: %w", err)
	}
	return j, nil
}

// GetManyByIDs fetches multiple jobs by their UUIDs in a single query.
func (r *JobRepository) GetManyByIDs(ctx context.Context, ids []uuid.UUID) ([]*domain.JobPosting, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	const q = `
		SELECT id, company_id, posted_by, title, title_ja, description, description_ja,
		       required_skills, preferred_skills, location_prefecture, location_city,
		       is_remote, is_hybrid, salary_min, salary_max, visa_sponsorship,
		       is_active, expires_at, view_count, application_count, created_at, updated_at
		FROM job_postings WHERE id = ANY($1) AND is_active = true AND deleted_at IS NULL`

	rows, err := r.db.Query(ctx, q, ids)
	if err != nil {
		return nil, fmt.Errorf("get many jobs: %w", err)
	}
	defer rows.Close()

	jobMap := make(map[uuid.UUID]*domain.JobPosting, len(ids))
	for rows.Next() {
		j := &domain.JobPosting{}
		if err := rows.Scan(
			&j.ID, &j.CompanyID, &j.PostedBy, &j.Title, &j.TitleJA, &j.Description, &j.DescriptionJA,
			&j.RequiredSkills, &j.PreferredSkills, &j.LocationPrefecture, &j.LocationCity,
			&j.IsRemote, &j.IsHybrid, &j.SalaryMin, &j.SalaryMax, &j.VisaSponsorship,
			&j.IsActive, &j.ExpiresAt, &j.ViewCount, &j.ApplicationCount, &j.CreatedAt, &j.UpdatedAt,
		); err != nil {
			return nil, err
		}
		jobMap[j.ID] = j
	}

	// Return in original ID order (preserves vector search rank)
	result := make([]*domain.JobPosting, 0, len(ids))
	for _, id := range ids {
		if j, ok := jobMap[id]; ok {
			result = append(result, j)
		}
	}
	return result, rows.Err()
}

// FullTextSearch executes a PostgreSQL full-text search query.
func (r *JobRepository) FullTextSearch(ctx context.Context, params domain.JobSearchParams) ([]*domain.JobPosting, int, error) {
	// Dynamic WHERE clause builder
	conditions := []string{"j.is_active = true", "j.deleted_at IS NULL",
		"(j.expires_at IS NULL OR j.expires_at > NOW())"}
	args := []interface{}{}
	argIdx := 1

	if params.Q != "" {
		conditions = append(conditions,
			fmt.Sprintf("(to_tsvector('english', j.title || ' ' || j.description) @@ plainto_tsquery('english', $%d) OR to_tsvector('simple', COALESCE(j.title_ja,'') || ' ' || COALESCE(j.description_ja,'')) @@ plainto_tsquery('simple', $%d))", argIdx, argIdx))
		args = append(args, params.Q)
		argIdx++
	}
	if params.Prefecture != "" {
		conditions = append(conditions, fmt.Sprintf("j.location_prefecture = $%d", argIdx))
		args = append(args, params.Prefecture)
		argIdx++
	}
	if params.SalaryMin > 0 {
		conditions = append(conditions, fmt.Sprintf("j.salary_max >= $%d", argIdx))
		args = append(args, params.SalaryMin)
		argIdx++
	}
	if params.VisaSponsorship {
		conditions = append(conditions, "j.visa_sponsorship = true")
	}

	where := ""
	for i, c := range conditions {
		if i == 0 {
			where = "WHERE " + c
		} else {
			where += " AND " + c
		}
	}

	orderBy := "j.created_at DESC"
	if params.Sort == "salary_desc" {
		orderBy = "j.salary_max DESC NULLS LAST"
	}

	perPage := params.PerPage
	if perPage <= 0 || perPage > 50 {
		perPage = 20
	}
	page := params.Page
	if page <= 0 {
		page = 1
	}
	offset := (page - 1) * perPage

	countQ := fmt.Sprintf("SELECT COUNT(*) FROM job_postings j %s", where)
	var total int
	r.db.QueryRow(ctx, countQ, args...).Scan(&total) //nolint:errcheck

	listQ := fmt.Sprintf(`
		SELECT j.id, j.company_id, j.posted_by, j.title, j.title_ja, j.description, j.description_ja,
		       j.required_skills, j.preferred_skills, j.location_prefecture, j.location_city,
		       j.is_remote, j.is_hybrid, j.salary_min, j.salary_max, j.visa_sponsorship,
		       j.is_active, j.expires_at, j.view_count, j.application_count, j.created_at, j.updated_at
		FROM job_postings j %s ORDER BY %s LIMIT %d OFFSET %d`, where, orderBy, perPage, offset)

	rows, err := r.db.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("full text search: %w", err)
	}
	defer rows.Close()

	var jobs []*domain.JobPosting
	for rows.Next() {
		j := &domain.JobPosting{}
		if err := rows.Scan(
			&j.ID, &j.CompanyID, &j.PostedBy, &j.Title, &j.TitleJA, &j.Description, &j.DescriptionJA,
			&j.RequiredSkills, &j.PreferredSkills, &j.LocationPrefecture, &j.LocationCity,
			&j.IsRemote, &j.IsHybrid, &j.SalaryMin, &j.SalaryMax, &j.VisaSponsorship,
			&j.IsActive, &j.ExpiresAt, &j.ViewCount, &j.ApplicationCount, &j.CreatedAt, &j.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		jobs = append(jobs, j)
	}
	return jobs, total, rows.Err()
}

// IncrementViewCount atomically increments the view counter for a job.
func (r *JobRepository) IncrementViewCount(ctx context.Context, jobID uuid.UUID) {
	r.db.Exec(ctx, "UPDATE job_postings SET view_count = view_count + 1 WHERE id = $1", jobID) //nolint
}

// SoftDelete marks a job as deleted.
func (r *JobRepository) SoftDelete(ctx context.Context, id, companyID uuid.UUID) error {
	result, err := r.db.Exec(ctx,
		"UPDATE job_postings SET deleted_at = NOW(), is_active = false WHERE id = $1 AND company_id = $2",
		id, companyID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ApplicationRepository handles application CRUD.
type ApplicationRepository struct {
	db     *pgxpool.Pool
	logger *zap.Logger
}

func NewApplicationRepository(db *pgxpool.Pool, logger *zap.Logger) *ApplicationRepository {
	return &ApplicationRepository{db: db, logger: logger}
}

func (r *ApplicationRepository) Create(ctx context.Context, jobID, seekerID uuid.UUID, input domain.ApplyToJobInput, matchScore *float64) (*domain.Application, error) {
	const q = `
		INSERT INTO applications (id, job_id, seeker_id, cover_letter, doc_id, match_score)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, job_id, seeker_id, status, cover_letter, doc_id, match_score, applied_at, updated_at`

	app := &domain.Application{}
	err := r.db.QueryRow(ctx, q,
		uuid.New(), jobID, seekerID, input.CoverLetter, input.DocID, matchScore,
	).Scan(
		&app.ID, &app.JobID, &app.SeekerID, &app.Status, &app.CoverLetter,
		&app.DocID, &app.MatchScore, &app.AppliedAt, &app.UpdatedAt,
	)
	if err != nil {
		if containsStr(err.Error(), "23505", "unique") {
			return nil, ErrAlreadyApplied
		}
		return nil, fmt.Errorf("create application: %w", err)
	}

	// Increment application count
	r.db.Exec(ctx, "UPDATE job_postings SET application_count = application_count + 1 WHERE id = $1", jobID) //nolint
	return app, nil
}

func (r *ApplicationRepository) ListBySeekerID(ctx context.Context, seekerID uuid.UUID) ([]*domain.Application, error) {
	const q = `
		SELECT id, job_id, seeker_id, status, cover_letter, doc_id, match_score,
		       recruiter_notes, recruiter_rating, applied_at, reviewed_at, updated_at
		FROM applications WHERE seeker_id = $1 ORDER BY applied_at DESC`

	rows, err := r.db.Query(ctx, q, seekerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var apps []*domain.Application
	for rows.Next() {
		a := &domain.Application{}
		if err := rows.Scan(
			&a.ID, &a.JobID, &a.SeekerID, &a.Status, &a.CoverLetter, &a.DocID, &a.MatchScore,
			&a.RecruiterNotes, &a.RecruiterRating, &a.AppliedAt, &a.ReviewedAt, &a.UpdatedAt,
		); err != nil {
			return nil, err
		}
		apps = append(apps, a)
	}
	return apps, rows.Err()
}

func (r *ApplicationRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.AppStatus) error {
	result, err := r.db.Exec(ctx,
		"UPDATE applications SET status = $1, reviewed_at = NOW(), updated_at = NOW() WHERE id = $2",
		status, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RecommendationRepository handles pre-computed match records.
type RecommendationRepository struct {
	db     *pgxpool.Pool
	logger *zap.Logger
}

func NewRecommendationRepository(db *pgxpool.Pool, logger *zap.Logger) *RecommendationRepository {
	return &RecommendationRepository{db: db, logger: logger}
}

func (r *RecommendationRepository) ListForSeeker(ctx context.Context, seekerID uuid.UUID, limit int) ([]*domain.Recommendation, error) {
	const q = `
		SELECT id, seeker_id, job_id, score, rank, computed_at, is_seen
		FROM job_recommendations
		WHERE seeker_id = $1
		ORDER BY score DESC LIMIT $2`

	rows, err := r.db.Query(ctx, q, seekerID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var recs []*domain.Recommendation
	for rows.Next() {
		rec := &domain.Recommendation{}
		if err := rows.Scan(&rec.ID, &rec.SeekerID, &rec.JobID, &rec.Score, &rec.Rank, &rec.ComputedAt, &rec.IsSeen); err != nil {
			return nil, err
		}
		recs = append(recs, rec)
	}
	return recs, rows.Err()
}

func containsStr(s string, substrs ...string) bool {
	for _, sub := range substrs {
		for i := 0; i <= len(s)-len(sub); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
	}
	return false
}
