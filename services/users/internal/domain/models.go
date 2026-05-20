// Package domain contains core business entities for the users service.
package domain

import (
	"time"

	"github.com/google/uuid"
)

// VisaType represents Japan work visa categories.
type VisaType string

const (
	VisaEngineer          VisaType = "engineer"
	VisaHighlySkilled     VisaType = "highly_skilled"
	VisaSpecifiedSkilled1 VisaType = "specified_skilled_1"
	VisaSpecifiedSkilled2 VisaType = "specified_skilled_2"
	VisaPermanentResident VisaType = "permanent_resident"
	VisaCitizen           VisaType = "citizen"
	VisaOther             VisaType = "other"
)

// SubscriptionTier represents a company's platform access level.
type SubscriptionTier string

const (
	TierFree         SubscriptionTier = "free"
	TierStarter      SubscriptionTier = "starter"
	TierProfessional SubscriptionTier = "professional"
	TierEnterprise   SubscriptionTier = "enterprise"
)

// SeekerProfile is the full profile for a job seeker.
type SeekerProfile struct {
	ID                 uuid.UUID              `db:"id"                   json:"id"`
	UserID             uuid.UUID              `db:"user_id"              json:"user_id"`
	NameKanji          *string                `db:"name_kanji"           json:"name_kanji,omitempty"`
	NameKana           *string                `db:"name_kana"            json:"name_kana,omitempty"`
	NameRomaji         *string                `db:"name_romaji"          json:"name_romaji,omitempty"`
	Phone              *string                `db:"phone"                json:"phone,omitempty"`
	LocationPrefecture *string                `db:"location_prefecture"  json:"location_prefecture,omitempty"`
	LocationCity       *string                `db:"location_city"        json:"location_city,omitempty"`
	VisaStatus         *VisaType              `db:"visa_status"          json:"visa_status,omitempty"`
	IsOpenToWork       bool                   `db:"is_open_to_work"      json:"is_open_to_work"`
	DesiredSalaryMin   *int                   `db:"desired_salary_min"   json:"desired_salary_min,omitempty"`
	DesiredSalaryMax   *int                   `db:"desired_salary_max"   json:"desired_salary_max,omitempty"`
	LanguageScores     map[string]interface{} `db:"language_scores"      json:"language_scores,omitempty"`
	SummaryJA          *string                `db:"summary_ja"           json:"summary_ja,omitempty"`
	SummaryEN          *string                `db:"summary_en"           json:"summary_en,omitempty"`
	TaxonomyCodes      []string               `db:"taxonomy_codes"       json:"taxonomy_codes,omitempty"`
	VectorID           *string                `db:"vector_id"            json:"vector_id,omitempty"`
	ProfileCompleteness int8                  `db:"profile_completeness" json:"profile_completeness"`
	CreatedAt          time.Time              `db:"created_at"           json:"created_at"`
	UpdatedAt          time.Time              `db:"updated_at"           json:"updated_at"`

	// Joined relations
	Experiences    []SeekerExperience    `db:"-" json:"experiences,omitempty"`
	Education      []SeekerEducation     `db:"-" json:"education,omitempty"`
	Certifications []SeekerCertification `db:"-" json:"certifications,omitempty"`
	Documents      []Document            `db:"-" json:"documents,omitempty"`
}

// SeekerExperience represents one entry in a seeker's work history.
type SeekerExperience struct {
	ID          uuid.UUID  `db:"id"           json:"id"`
	SeekerID    uuid.UUID  `db:"seeker_id"    json:"seeker_id"`
	CompanyName string     `db:"company_name" json:"company_name"`
	Title       string     `db:"title"        json:"title"`
	TitleJA     *string    `db:"title_ja"     json:"title_ja,omitempty"`
	Description *string    `db:"description"  json:"description,omitempty"`
	Skills      []string   `db:"skills"       json:"skills,omitempty"`
	StartedAt   time.Time  `db:"started_at"   json:"started_at"`
	EndedAt     *time.Time `db:"ended_at"     json:"ended_at,omitempty"`
	IsCurrent   bool       `db:"is_current"   json:"is_current"`
	SortOrder   int16      `db:"sort_order"   json:"sort_order"`
}

// SeekerEducation represents one education entry.
type SeekerEducation struct {
	ID            uuid.UUID  `db:"id"             json:"id"`
	SeekerID      uuid.UUID  `db:"seeker_id"      json:"seeker_id"`
	Institution   string     `db:"institution"    json:"institution"`
	InstitutionJA *string    `db:"institution_ja" json:"institution_ja,omitempty"`
	Degree        *string    `db:"degree"         json:"degree,omitempty"`
	Field         *string    `db:"field"          json:"field,omitempty"`
	FieldJA       *string    `db:"field_ja"       json:"field_ja,omitempty"`
	GraduatedAt   *time.Time `db:"graduated_at"   json:"graduated_at,omitempty"`
	GPA           *float64   `db:"gpa"            json:"gpa,omitempty"`
	SortOrder     int16      `db:"sort_order"     json:"sort_order"`
}

// SeekerCertification represents a professional certification.
type SeekerCertification struct {
	ID            uuid.UUID  `db:"id"             json:"id"`
	SeekerID      uuid.UUID  `db:"seeker_id"      json:"seeker_id"`
	Name          string     `db:"name"           json:"name"`
	Issuer        *string    `db:"issuer"         json:"issuer,omitempty"`
	IssuedAt      *time.Time `db:"issued_at"      json:"issued_at,omitempty"`
	ExpiresAt     *time.Time `db:"expires_at"     json:"expires_at,omitempty"`
	CredentialURL *string    `db:"credential_url" json:"credential_url,omitempty"`
}

// Document represents an uploaded file (resume, cover letter, etc.).
type Document struct {
	ID          uuid.UUID  `db:"id"           json:"id"`
	UserID      uuid.UUID  `db:"user_id"      json:"user_id"`
	DocType     string     `db:"doc_type"     json:"doc_type"`
	Filename    string     `db:"filename"     json:"filename"`
	R2Key       string     `db:"r2_key"       json:"-"`
	MimeType    string     `db:"mime_type"    json:"mime_type"`
	SizeBytes   int64      `db:"size_bytes"   json:"size_bytes"`
	ParseStatus string     `db:"parse_status" json:"parse_status"`
	ParseError  *string    `db:"parse_error"  json:"parse_error,omitempty"`
	PublicURL   string     `db:"-"            json:"url"`
	CreatedAt   time.Time  `db:"created_at"   json:"created_at"`
}

// Company represents a recruiting organisation.
type Company struct {
	ID               uuid.UUID        `db:"id"               json:"id"`
	Name             string           `db:"name"             json:"name"`
	NameJA           *string          `db:"name_ja"          json:"name_ja,omitempty"`
	Description      *string          `db:"description"      json:"description,omitempty"`
	DescriptionJA    *string          `db:"description_ja"   json:"description_ja,omitempty"`
	Website          *string          `db:"website"          json:"website,omitempty"`
	LogoR2Key        *string          `db:"logo_r2_key"      json:"-"`
	LogoURL          string           `db:"-"                json:"logo_url,omitempty"`
	IndustryCode     *string          `db:"industry_code"    json:"industry_code,omitempty"`
	SizeRange        *string          `db:"size_range"       json:"size_range,omitempty"`
	FoundedYear      *int16           `db:"founded_year"     json:"founded_year,omitempty"`
	IsVerified       bool             `db:"is_verified"      json:"is_verified"`
	SubscriptionTier SubscriptionTier `db:"subscription_tier" json:"subscription_tier"`
	CreatedAt        time.Time        `db:"created_at"       json:"created_at"`
	UpdatedAt        time.Time        `db:"updated_at"       json:"updated_at"`
}

// RecruiterProfile is the profile for a recruiter user.
type RecruiterProfile struct {
	ID        uuid.UUID `db:"id"         json:"id"`
	UserID    uuid.UUID `db:"user_id"    json:"user_id"`
	CompanyID uuid.UUID `db:"company_id" json:"company_id"`
	Title     *string   `db:"title"      json:"title,omitempty"`
	IsAdmin   bool      `db:"is_admin"   json:"is_admin"`
	Company   *Company  `db:"-"          json:"company,omitempty"`
}

// ── Input types ───────────────────────────────────────────────────

type UpdateSeekerProfileInput struct {
	NameKanji          *string                `json:"name_kanji"          validate:"omitempty,max=100"`
	NameKana           *string                `json:"name_kana"           validate:"omitempty,max=100"`
	NameRomaji         *string                `json:"name_romaji"         validate:"omitempty,max=100"`
	Phone              *string                `json:"phone"               validate:"omitempty,max=20"`
	LocationPrefecture *string                `json:"location_prefecture" validate:"omitempty,max=50"`
	LocationCity       *string                `json:"location_city"       validate:"omitempty,max=100"`
	VisaStatus         *VisaType              `json:"visa_status"         validate:"omitempty,oneof=engineer highly_skilled specified_skilled_1 specified_skilled_2 permanent_resident citizen other"`
	IsOpenToWork       *bool                  `json:"is_open_to_work"`
	DesiredSalaryMin   *int                   `json:"desired_salary_min"  validate:"omitempty,min=0"`
	DesiredSalaryMax   *int                   `json:"desired_salary_max"  validate:"omitempty,min=0"`
	LanguageScores     map[string]interface{} `json:"language_scores"`
}

type AddExperienceInput struct {
	CompanyName string     `json:"company_name" validate:"required,max=200"`
	Title       string     `json:"title"        validate:"required,max=200"`
	TitleJA     *string    `json:"title_ja"     validate:"omitempty,max=200"`
	Description *string    `json:"description"  validate:"omitempty,max=5000"`
	Skills      []string   `json:"skills"       validate:"omitempty,max=50,dive,max=100"`
	StartedAt   time.Time  `json:"started_at"   validate:"required"`
	EndedAt     *time.Time `json:"ended_at"`
	IsCurrent   bool       `json:"is_current"`
}

type AddEducationInput struct {
	Institution   string     `json:"institution"    validate:"required,max=200"`
	InstitutionJA *string    `json:"institution_ja" validate:"omitempty,max=200"`
	Degree        *string    `json:"degree"         validate:"omitempty,max=100"`
	Field         *string    `json:"field"          validate:"omitempty,max=100"`
	FieldJA       *string    `json:"field_ja"       validate:"omitempty,max=100"`
	GraduatedAt   *time.Time `json:"graduated_at"`
	GPA           *float64   `json:"gpa"            validate:"omitempty,min=0,max=4"`
}

type AddCertificationInput struct {
	Name          string     `json:"name"           validate:"required,max=200"`
	Issuer        *string    `json:"issuer"         validate:"omitempty,max=200"`
	IssuedAt      *time.Time `json:"issued_at"`
	ExpiresAt     *time.Time `json:"expires_at"`
	CredentialURL *string    `json:"credential_url" validate:"omitempty,url"`
}

type CreateCompanyInput struct {
	Name        string  `json:"name"         validate:"required,max=200"`
	NameJA      *string `json:"name_ja"      validate:"omitempty,max=200"`
	Description *string `json:"description"  validate:"omitempty,max=5000"`
	Website     *string `json:"website"      validate:"omitempty,url"`
	SizeRange   *string `json:"size_range"   validate:"omitempty,oneof=1-10 11-50 51-200 201-500 501-1000 1001+"`
}
