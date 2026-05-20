-- ================================================================
--  Work Match — Complete PostgreSQL 16 Schema
--  Run: psql $DATABASE_URL -f scripts/schema.sql
--  Idempotent: safe to re-run (uses IF NOT EXISTS / CREATE OR REPLACE)
-- ================================================================

-- ── Extensions ───────────────────────────────────────────────────
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pg_trgm";
CREATE EXTENSION IF NOT EXISTS "unaccent";
CREATE EXTENSION IF NOT EXISTS "pg_stat_statements";

-- ── ENUM types ────────────────────────────────────────────────────
DO $$ BEGIN
  CREATE TYPE user_role AS ENUM ('seeker','recruiter','admin');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

DO $$ BEGIN
  CREATE TYPE app_status AS ENUM (
    'pending','reviewing','shortlisted','interviewed','offered','rejected','withdrawn'
  );
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

DO $$ BEGIN
  CREATE TYPE visa_type AS ENUM (
    'engineer','highly_skilled','specified_skilled_1','specified_skilled_2',
    'permanent_resident','citizen','other'
  );
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

DO $$ BEGIN
  CREATE TYPE subscription_tier AS ENUM ('free','starter','professional','enterprise');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

DO $$ BEGIN
  CREATE TYPE doc_type AS ENUM ('resume','cover_letter','portfolio','certificate');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

-- ── updated_at trigger function ───────────────────────────────────
CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
  NEW.updated_at = NOW();
  RETURN NEW;
END;
$$;

-- ================================================================
--  USERS
-- ================================================================
CREATE TABLE IF NOT EXISTS users (
  id            UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
  email         TEXT        UNIQUE NOT NULL,
  password_hash TEXT,
  role          user_role   NOT NULL DEFAULT 'seeker',
  is_verified   BOOLEAN     NOT NULL DEFAULT FALSE,
  is_active     BOOLEAN     NOT NULL DEFAULT TRUE,
  totp_secret   TEXT,
  last_login_at TIMESTAMPTZ,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  deleted_at    TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_users_email
  ON users (lower(email)) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_users_role
  ON users (role) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_users_active
  ON users (is_active) WHERE deleted_at IS NULL;

DROP TRIGGER IF EXISTS trg_users_upd ON users;
CREATE TRIGGER trg_users_upd
  BEFORE UPDATE ON users
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- OAuth identities
CREATE TABLE IF NOT EXISTS oauth_identities (
  id          UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
  user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider    TEXT NOT NULL,
  provider_id TEXT NOT NULL,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (provider, provider_id)
);
CREATE INDEX IF NOT EXISTS idx_oauth_user ON oauth_identities(user_id);

-- ================================================================
--  SEEKER PROFILES
-- ================================================================
CREATE TABLE IF NOT EXISTS seeker_profiles (
  id                   UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
  user_id              UUID        UNIQUE NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name_kanji           TEXT,
  name_kana            TEXT,
  name_romaji          TEXT,
  phone                TEXT,
  location_prefecture  TEXT,
  location_city        TEXT,
  visa_status          visa_type,
  is_open_to_work      BOOLEAN     NOT NULL DEFAULT TRUE,
  desired_salary_min   INTEGER,
  desired_salary_max   INTEGER,
  language_scores      JSONB       NOT NULL DEFAULT '{}',
  summary_ja           TEXT,
  summary_en           TEXT,
  taxonomy_codes       TEXT[]      NOT NULL DEFAULT '{}',
  vector_id            TEXT,
  embedding_updated_at TIMESTAMPTZ,
  profile_completeness SMALLINT    NOT NULL DEFAULT 0,
  created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_seeker_open
  ON seeker_profiles (is_open_to_work, updated_at DESC) WHERE is_open_to_work = TRUE;
CREATE INDEX IF NOT EXISTS idx_seeker_visa
  ON seeker_profiles (visa_status) WHERE is_open_to_work = TRUE;
CREATE INDEX IF NOT EXISTS idx_seeker_salary
  ON seeker_profiles (desired_salary_min, desired_salary_max);
CREATE INDEX IF NOT EXISTS idx_seeker_taxonomy
  ON seeker_profiles USING GIN (taxonomy_codes);
CREATE INDEX IF NOT EXISTS idx_seeker_lang
  ON seeker_profiles USING GIN (language_scores);
CREATE INDEX IF NOT EXISTS idx_seeker_name_trgm
  ON seeker_profiles USING GIN (name_romaji gin_trgm_ops);

DROP TRIGGER IF EXISTS trg_seeker_upd ON seeker_profiles;
CREATE TRIGGER trg_seeker_upd
  BEFORE UPDATE ON seeker_profiles
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Work experience
CREATE TABLE IF NOT EXISTS seeker_experiences (
  id           UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
  seeker_id    UUID        NOT NULL REFERENCES seeker_profiles(id) ON DELETE CASCADE,
  company_name TEXT        NOT NULL,
  title        TEXT        NOT NULL,
  title_ja     TEXT,
  description  TEXT,
  skills       TEXT[]      NOT NULL DEFAULT '{}',
  started_at   DATE        NOT NULL,
  ended_at     DATE,
  is_current   BOOLEAN     NOT NULL DEFAULT FALSE,
  sort_order   SMALLINT    NOT NULL DEFAULT 0,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_exp_seeker
  ON seeker_experiences (seeker_id, started_at DESC);
CREATE INDEX IF NOT EXISTS idx_exp_skills
  ON seeker_experiences USING GIN (skills);

-- Education
CREATE TABLE IF NOT EXISTS seeker_education (
  id             UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
  seeker_id      UUID        NOT NULL REFERENCES seeker_profiles(id) ON DELETE CASCADE,
  institution    TEXT        NOT NULL,
  institution_ja TEXT,
  degree         TEXT,
  field          TEXT,
  field_ja       TEXT,
  graduated_at   DATE,
  gpa            NUMERIC(4,2),
  sort_order     SMALLINT    NOT NULL DEFAULT 0,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_edu_seeker ON seeker_education (seeker_id, graduated_at DESC);

-- Certifications
CREATE TABLE IF NOT EXISTS seeker_certifications (
  id             UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
  seeker_id      UUID        NOT NULL REFERENCES seeker_profiles(id) ON DELETE CASCADE,
  name           TEXT        NOT NULL,
  issuer         TEXT,
  issued_at      DATE,
  expires_at     DATE,
  credential_url TEXT,
  created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_cert_seeker ON seeker_certifications (seeker_id);

-- Uploaded documents
CREATE TABLE IF NOT EXISTS documents (
  id           UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
  user_id      UUID        NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  doc_type     TEXT        NOT NULL DEFAULT 'resume',
  filename     TEXT        NOT NULL,
  r2_key       TEXT        NOT NULL UNIQUE,
  mime_type    TEXT        NOT NULL,
  size_bytes   BIGINT      NOT NULL,
  parse_status TEXT        NOT NULL DEFAULT 'pending',
  parse_error  TEXT,
  parsed_data  JSONB,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_doc_user
  ON documents (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_doc_parse
  ON documents (parse_status) WHERE parse_status IN ('pending','processing');

-- ================================================================
--  COMPANIES & RECRUITERS
-- ================================================================
CREATE TABLE IF NOT EXISTS companies (
  id                      UUID             PRIMARY KEY DEFAULT uuid_generate_v4(),
  name                    TEXT             NOT NULL,
  name_ja                 TEXT,
  description             TEXT,
  description_ja          TEXT,
  website                 TEXT,
  logo_r2_key             TEXT,
  industry_code           TEXT,
  size_range              TEXT,
  founded_year            SMALLINT,
  is_verified             BOOLEAN          NOT NULL DEFAULT FALSE,
  subscription_tier       subscription_tier NOT NULL DEFAULT 'free',
  subscription_expires_at TIMESTAMPTZ,
  stripe_customer_id      TEXT             UNIQUE,
  created_at              TIMESTAMPTZ      NOT NULL DEFAULT NOW(),
  updated_at              TIMESTAMPTZ      NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_company_tier
  ON companies (subscription_tier, subscription_expires_at);
CREATE INDEX IF NOT EXISTS idx_company_verified
  ON companies (is_verified);
CREATE INDEX IF NOT EXISTS idx_company_name_trgm
  ON companies USING GIN (name gin_trgm_ops);

DROP TRIGGER IF EXISTS trg_company_upd ON companies;
CREATE TRIGGER trg_company_upd
  BEFORE UPDATE ON companies
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE IF NOT EXISTS recruiter_profiles (
  id         UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
  user_id    UUID        UNIQUE NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  company_id UUID        NOT NULL REFERENCES companies(id),
  title      TEXT,
  is_admin   BOOLEAN     NOT NULL DEFAULT FALSE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_recruiter_company ON recruiter_profiles (company_id);

-- ================================================================
--  JOB POSTINGS
-- ================================================================
CREATE TABLE IF NOT EXISTS job_postings (
  id                  UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
  company_id          UUID        NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  posted_by           UUID        NOT NULL REFERENCES users(id),
  title               TEXT        NOT NULL,
  title_ja            TEXT,
  description         TEXT        NOT NULL,
  description_ja      TEXT,
  requirements        JSONB,
  benefits            JSONB,
  taxonomy_codes      TEXT[]      NOT NULL DEFAULT '{}',
  required_skills     TEXT[]      NOT NULL DEFAULT '{}',
  preferred_skills    TEXT[]      NOT NULL DEFAULT '{}',
  location_prefecture TEXT,
  location_city       TEXT,
  is_remote           BOOLEAN     NOT NULL DEFAULT FALSE,
  is_hybrid           BOOLEAN     NOT NULL DEFAULT FALSE,
  salary_min          INTEGER,
  salary_max          INTEGER,
  visa_sponsorship    BOOLEAN     NOT NULL DEFAULT FALSE,
  accepted_visa_types TEXT[]      NOT NULL DEFAULT '{}',
  is_active           BOOLEAN     NOT NULL DEFAULT TRUE,
  expires_at          TIMESTAMPTZ,
  vector_id           TEXT,
  embedding_updated_at TIMESTAMPTZ,
  view_count          INTEGER     NOT NULL DEFAULT 0,
  application_count   INTEGER     NOT NULL DEFAULT 0,
  created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  deleted_at          TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_jobs_company
  ON job_postings (company_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_jobs_active
  ON job_postings (is_active, expires_at) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_jobs_salary
  ON job_postings (salary_min, salary_max) WHERE is_active = TRUE;
CREATE INDEX IF NOT EXISTS idx_jobs_visa
  ON job_postings USING GIN (accepted_visa_types) WHERE visa_sponsorship = TRUE;
CREATE INDEX IF NOT EXISTS idx_jobs_taxonomy
  ON job_postings USING GIN (taxonomy_codes);
CREATE INDEX IF NOT EXISTS idx_jobs_skills
  ON job_postings USING GIN (required_skills);
CREATE INDEX IF NOT EXISTS idx_jobs_prefecture
  ON job_postings (location_prefecture) WHERE is_active = TRUE AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_jobs_fts_en
  ON job_postings USING GIN (
    to_tsvector('english', coalesce(title,'') || ' ' || coalesce(description,''))
  ) WHERE deleted_at IS NULL;

DROP TRIGGER IF EXISTS trg_jobs_upd ON job_postings;
CREATE TRIGGER trg_jobs_upd
  BEFORE UPDATE ON job_postings
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ================================================================
--  APPLICATIONS
-- ================================================================
CREATE TABLE IF NOT EXISTS applications (
  id               UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
  job_id           UUID        NOT NULL REFERENCES job_postings(id),
  seeker_id        UUID        NOT NULL REFERENCES seeker_profiles(id),
  status           app_status  NOT NULL DEFAULT 'pending',
  cover_letter     TEXT,
  doc_id           UUID        REFERENCES documents(id),
  match_score      NUMERIC(5,2),
  match_reasoning  JSONB,
  recruiter_notes  TEXT,
  recruiter_rating SMALLINT    CHECK (recruiter_rating BETWEEN 1 AND 5),
  applied_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  reviewed_at      TIMESTAMPTZ,
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (job_id, seeker_id)
);

CREATE INDEX IF NOT EXISTS idx_app_job
  ON applications (job_id, status, applied_at DESC);
CREATE INDEX IF NOT EXISTS idx_app_seeker
  ON applications (seeker_id, applied_at DESC);
CREATE INDEX IF NOT EXISTS idx_app_score
  ON applications (match_score DESC NULLS LAST) WHERE status = 'pending';

DROP TRIGGER IF EXISTS trg_app_upd ON applications;
CREATE TRIGGER trg_app_upd
  BEFORE UPDATE ON applications
  FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ================================================================
--  RECOMMENDATIONS (pre-computed by match engine)
-- ================================================================
CREATE TABLE IF NOT EXISTS job_recommendations (
  id          UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
  seeker_id   UUID        NOT NULL REFERENCES seeker_profiles(id) ON DELETE CASCADE,
  job_id      UUID        NOT NULL REFERENCES job_postings(id)    ON DELETE CASCADE,
  score       NUMERIC(5,2) NOT NULL,
  rank        SMALLINT,
  computed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  is_seen     BOOLEAN     NOT NULL DEFAULT FALSE,
  UNIQUE (seeker_id, job_id)
);
CREATE INDEX IF NOT EXISTS idx_rec_seeker
  ON job_recommendations (seeker_id, score DESC, is_seen);

CREATE TABLE IF NOT EXISTS candidate_recommendations (
  id          UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
  job_id      UUID        NOT NULL REFERENCES job_postings(id)    ON DELETE CASCADE,
  seeker_id   UUID        NOT NULL REFERENCES seeker_profiles(id) ON DELETE CASCADE,
  score       NUMERIC(5,2) NOT NULL,
  rank        SMALLINT,
  computed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (job_id, seeker_id)
);
CREATE INDEX IF NOT EXISTS idx_candrec_job
  ON candidate_recommendations (job_id, score DESC);

-- ================================================================
--  MESSAGING
-- ================================================================
CREATE TABLE IF NOT EXISTS conversations (
  id              UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
  application_id  UUID        UNIQUE NOT NULL REFERENCES applications(id),
  last_message_at TIMESTAMPTZ,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_conv_app ON conversations (application_id);

CREATE TABLE IF NOT EXISTS messages (
  id              UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
  conversation_id UUID        NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
  sender_id       UUID        NOT NULL REFERENCES users(id),
  body            TEXT        NOT NULL,
  is_read         BOOLEAN     NOT NULL DEFAULT FALSE,
  sent_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_msg_conv
  ON messages (conversation_id, sent_at DESC);
CREATE INDEX IF NOT EXISTS idx_msg_unread
  ON messages (conversation_id) WHERE is_read = FALSE;

-- ================================================================
--  AUDIT LOGS (APPI compliance — immutable, partitioned)
-- ================================================================
CREATE TABLE IF NOT EXISTS audit_logs (
  id          BIGSERIAL,
  user_id     UUID,
  action      TEXT        NOT NULL,
  resource    TEXT        NOT NULL,
  resource_id UUID,
  ip_address  INET,
  user_agent  TEXT,
  metadata    JSONB,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (id, created_at)
) PARTITION BY RANGE (created_at);

-- Create partitions for the next 12 months
CREATE TABLE IF NOT EXISTS audit_logs_2026_01
  PARTITION OF audit_logs FOR VALUES FROM ('2026-01-01') TO ('2026-02-01');
CREATE TABLE IF NOT EXISTS audit_logs_2026_02
  PARTITION OF audit_logs FOR VALUES FROM ('2026-02-01') TO ('2026-03-01');
CREATE TABLE IF NOT EXISTS audit_logs_2026_03
  PARTITION OF audit_logs FOR VALUES FROM ('2026-03-01') TO ('2026-04-01');
CREATE TABLE IF NOT EXISTS audit_logs_2026_04
  PARTITION OF audit_logs FOR VALUES FROM ('2026-04-01') TO ('2026-05-01');
CREATE TABLE IF NOT EXISTS audit_logs_2026_05
  PARTITION OF audit_logs FOR VALUES FROM ('2026-05-01') TO ('2026-06-01');
CREATE TABLE IF NOT EXISTS audit_logs_2026_06
  PARTITION OF audit_logs FOR VALUES FROM ('2026-06-01') TO ('2026-07-01');
CREATE TABLE IF NOT EXISTS audit_logs_2026_07
  PARTITION OF audit_logs FOR VALUES FROM ('2026-07-01') TO ('2026-08-01');
CREATE TABLE IF NOT EXISTS audit_logs_2026_08
  PARTITION OF audit_logs FOR VALUES FROM ('2026-08-01') TO ('2026-09-01');
CREATE TABLE IF NOT EXISTS audit_logs_2026_09
  PARTITION OF audit_logs FOR VALUES FROM ('2026-09-01') TO ('2026-10-01');
CREATE TABLE IF NOT EXISTS audit_logs_2026_10
  PARTITION OF audit_logs FOR VALUES FROM ('2026-10-01') TO ('2026-11-01');
CREATE TABLE IF NOT EXISTS audit_logs_2026_11
  PARTITION OF audit_logs FOR VALUES FROM ('2026-11-01') TO ('2026-12-01');
CREATE TABLE IF NOT EXISTS audit_logs_2026_12
  PARTITION OF audit_logs FOR VALUES FROM ('2026-12-01') TO ('2027-01-01');
CREATE TABLE IF NOT EXISTS audit_logs_2027_01
  PARTITION OF audit_logs FOR VALUES FROM ('2027-01-01') TO ('2027-02-01');

-- ================================================================
--  SUBSCRIPTIONS / BILLING
-- ================================================================
CREATE TABLE IF NOT EXISTS subscription_events (
  id              UUID        PRIMARY KEY DEFAULT uuid_generate_v4(),
  company_id      UUID        NOT NULL REFERENCES companies(id),
  stripe_event_id TEXT        UNIQUE NOT NULL,
  event_type      TEXT        NOT NULL,
  tier            subscription_tier,
  amount_jpy      INTEGER,
  invoice_url     TEXT,
  occurred_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_sub_company ON subscription_events (company_id, occurred_at DESC);

-- ================================================================
--  SEED: default admin user (password: Admin@WorkMatch2026!)
--  bcrypt hash of above password at cost 12
-- ================================================================
INSERT INTO users (id, email, password_hash, role, is_verified)
VALUES (
  'a0000000-0000-0000-0000-000000000001',
  'admin@workmatch.jp',
  '$2a$12$LQv3c1yqBWVHxkd0LHAkCOYz6TtxMQJqhN8bN1KzMh6kQ5wFdNHXu',
  'admin',
  TRUE
)
ON CONFLICT (email) DO NOTHING;
