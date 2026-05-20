// Package domain contains job posting and application business entities.
package domain

import (
	"time"

	"github.com/google/uuid"
)

// JobPosting represents a recruiter's published job listing.
type JobPosting struct {
	ID                 uuid.UUID  `db:"id"                   json:"id"`
	CompanyID          uuid.UUID  `db:"company_id"           json:"company_id"`
	PostedBy           uuid.UUID  `db:"posted_by"            json:"posted_by"`
	Title              string     `db:"title"                json:"title"`
	TitleJA            *string    `db:"title_ja"             json:"title_ja,omitempty"`
	Description        string     `db:"description"          json:"description"`
	DescriptionJA      *string    `db:"description_ja"       json:"description_ja,omitempty"`
	Requirements       interface{} `db:"requirements"        json:"requirements,omitempty"`
	Benefits           interface{} `db:"benefits"            json:"benefits,omitempty"`
	TaxonomyCodes      []string   `db:"taxonomy_codes"       json:"taxonomy_codes,omitempty"`
	RequiredSkills     []string   `db:"required_skills"      json:"required_skills,omitempty"`
	PreferredSkills    []string   `db:"preferred_skills"     json:"preferred_skills,omitempty"`
	LocationPrefecture *string    `db:"location_prefecture"  json:"location_prefecture,omitempty"`
	LocationCity       *string    `db:"location_city"        json:"location_city,omitempty"`
	IsRemote           bool       `db:"is_remote"            json:"is_remote"`
	IsHybrid           bool       `db:"is_hybrid"            json:"is_hybrid"`
	SalaryMin          *int       `db:"salary_min"           json:"salary_min,omitempty"`
	SalaryMax          *int       `db:"salary_max"           json:"salary_max,omitempty"`
	VisaSponsorship    bool       `db:"visa_sponsorship"     json:"visa_sponsorship"`
	AcceptedVisaTypes  []string   `db:"accepted_visa_types"  json:"accepted_visa_types,omitempty"`
	IsActive           bool       `db:"is_active"            json:"is_active"`
	ExpiresAt          *time.Time `db:"expires_at"           json:"expires_at,omitempty"`
	ViewCount          int        `db:"view_count"           json:"view_count"`
	ApplicationCount   int        `db:"application_count"    json:"application_count"`
	VectorID           *string    `db:"vector_id"            json:"-"`
	CreatedAt          time.Time  `db:"created_at"           json:"created_at"`
	UpdatedAt          time.Time  `db:"updated_at"           json:"updated_at"`

	// Injected at query time
	MatchScore   *float64 `db:"-" json:"match_score,omitempty"`
	MatchReasons []string `db:"-" json:"match_reasons,omitempty"`
}

// Application represents a seeker's job application.
type Application struct {
	ID              uuid.UUID   `db:"id"               json:"id"`
	JobID           uuid.UUID   `db:"job_id"           json:"job_id"`
	SeekerID        uuid.UUID   `db:"seeker_id"        json:"seeker_id"`
	Status          AppStatus   `db:"status"           json:"status"`
	CoverLetter     *string     `db:"cover_letter"     json:"cover_letter,omitempty"`
	DocID           *uuid.UUID  `db:"doc_id"           json:"doc_id,omitempty"`
	MatchScore      *float64    `db:"match_score"      json:"match_score,omitempty"`
	MatchReasoning  interface{} `db:"match_reasoning"  json:"match_reasoning,omitempty"`
	RecruiterNotes  *string     `db:"recruiter_notes"  json:"recruiter_notes,omitempty"`
	RecruiterRating *int8       `db:"recruiter_rating" json:"recruiter_rating,omitempty"`
	AppliedAt       time.Time   `db:"applied_at"       json:"applied_at"`
	ReviewedAt      *time.Time  `db:"reviewed_at"      json:"reviewed_at,omitempty"`
	UpdatedAt       time.Time   `db:"updated_at"       json:"updated_at"`

	Job *JobPosting `db:"-" json:"job,omitempty"`
}

// AppStatus is the state machine for an application lifecycle.
type AppStatus string

const (
	StatusPending     AppStatus = "pending"
	StatusReviewing   AppStatus = "reviewing"
	StatusShortlisted AppStatus = "shortlisted"
	StatusInterviewed AppStatus = "interviewed"
	StatusOffered     AppStatus = "offered"
	StatusRejected    AppStatus = "rejected"
	StatusWithdrawn   AppStatus = "withdrawn"
)

// Recommendation is a pre-computed job-to-seeker or seeker-to-job match.
type Recommendation struct {
	ID         uuid.UUID `db:"id"          json:"id"`
	SeekerID   uuid.UUID `db:"seeker_id"   json:"seeker_id"`
	JobID      uuid.UUID `db:"job_id"      json:"job_id"`
	Score      float64   `db:"score"       json:"score"`
	Rank       *int16    `db:"rank"        json:"rank,omitempty"`
	ComputedAt time.Time `db:"computed_at" json:"computed_at"`
	IsSeen     bool      `db:"is_seen"     json:"is_seen"`
	Job        *JobPosting `db:"-"         json:"job,omitempty"`
}

// ── Input types ───────────────────────────────────────────────────

type CreateJobInput struct {
	Title              string     `json:"title"               validate:"required,max=300"`
	TitleJA            *string    `json:"title_ja"            validate:"omitempty,max=300"`
	Description        string     `json:"description"         validate:"required,max=20000"`
	DescriptionJA      *string    `json:"description_ja"      validate:"omitempty,max=20000"`
	RequiredSkills     []string   `json:"required_skills"     validate:"omitempty,max=50,dive,max=100"`
	PreferredSkills    []string   `json:"preferred_skills"    validate:"omitempty,max=50,dive,max=100"`
	LocationPrefecture *string    `json:"location_prefecture" validate:"omitempty,max=50"`
	LocationCity       *string    `json:"location_city"       validate:"omitempty,max=100"`
	IsRemote           bool       `json:"is_remote"`
	IsHybrid           bool       `json:"is_hybrid"`
	SalaryMin          *int       `json:"salary_min"          validate:"omitempty,min=1000000"`
	SalaryMax          *int       `json:"salary_max"          validate:"omitempty,min=1000000"`
	VisaSponsorship    bool       `json:"visa_sponsorship"`
	AcceptedVisaTypes  []string   `json:"accepted_visa_types"`
	ExpiresAt          *time.Time `json:"expires_at"`
}

type ApplyToJobInput struct {
	CoverLetter *string    `json:"cover_letter" validate:"omitempty,max=5000"`
	DocID       *uuid.UUID `json:"doc_id"`
}

type JobSearchParams struct {
	Q               string   `schema:"q"`
	Prefecture      string   `schema:"prefecture"`
	SalaryMin       int      `schema:"salary_min"`
	SalaryMax       int      `schema:"salary_max"`
	VisaSponsorship bool     `schema:"visa_sponsorship"`
	TaxonomyCodes   []string `schema:"taxonomy_codes"`
	IsRemote        *bool    `schema:"is_remote"`
	Page            int      `schema:"page"`
	PerPage         int      `schema:"per_page"`
	Sort            string   `schema:"sort"` // relevance | salary_desc | recent
}
