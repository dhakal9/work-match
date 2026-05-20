# Work Match — ワークマッチ

**AI-Powered Multilingual Recruitment Platform for Japan**

A production-grade, horizontally scalable recruitment platform with:
- Go microservices backend
- Next.js 15 web application
- Python AI/ML workers (multilingual-e5-large + Claude)
- Vector search via Qdrant
- Real-time WebSocket chat

---

## Quick Start

### Prerequisites
| Tool | Minimum Version | Install |
|------|----------------|---------|
| Docker Desktop | 4.25+ | [docker.com](https://www.docker.com/products/docker-desktop/) |
| Docker Compose | 2.24+ | Included with Docker Desktop |
| Git | 2.40+ | [git-scm.com](https://git-scm.com/) |

> **Go, Python, Node.js are NOT required locally** — everything runs inside Docker.

### 1. Clone & configure

```bash
git clone <repo-url> work-match
cd work-match
cp .env.example .env
```

Edit `.env` — the minimum required changes are:
```
JWT_SECRET=<generate with: openssl rand -base64 64>
POSTGRES_PASSWORD=<strong password>
ANTHROPIC_API_KEY=<your key from console.anthropic.com>
```

### 2. Start

```bash
make up
```

First start downloads Docker images and the HuggingFace embedding model (~2GB). Allow 5–10 minutes.

### 3. Open the platform

| Service | URL |
|---------|-----|
| **Web App** | http://localhost:3000 |
| **Auth API** | http://localhost:8001/health |
| **Jobs API** | http://localhost:8003/health |
| **MinIO Console** | http://localhost:9001 (minioadmin/minioadmin) |
| **Qdrant Dashboard** | http://localhost:6333/dashboard |
| **Grafana** | http://localhost:3001 (admin/admin) |
| **Prometheus** | http://localhost:9090 |

Default admin login: `admin@workmatch.jp` / `Admin@WorkMatch2026!`

---

## Architecture Overview

```
┌─────────────────────────────────────┐
│  Clients                            │
│  Next.js Web (PWA)                  │
└───────────────┬─────────────────────┘
                │ HTTP / WebSocket
┌───────────────▼─────────────────────┐
│  Backend Microservices (Go 1.22)    │
│  auth · users · jobs · chat         │
│  notifications · payments           │
└───────────────┬─────────────────────┘
                │
┌───────────────▼─────────────────────┐
│  AI / ML Workers (Python 3.12)      │
│  resume-parser · embedding          │
│  match-engine (Claude API)          │
└───────────────┬─────────────────────┘
                │
┌───────────────▼─────────────────────┐
│  Data Layer                         │
│  PostgreSQL 16 · Redis 7.2          │
│  Qdrant (vectors) · MinIO (files)   │
└─────────────────────────────────────┘
```

---

## Developer Commands

```bash
make help          # Show all commands
make up            # Start everything
make down          # Stop everything
make logs          # Tail all logs
make health        # Check all service health endpoints
make build         # Rebuild all Docker images
make migrate       # Re-apply database schema
make test-go       # Run Go unit tests
make lint-go       # Run Go linter
make nuke          # Destroy all containers + data (destructive)
```

---

## Project Structure

```
work-match/
├── apps/web/              # Next.js 15 frontend
├── services/
│   ├── auth/              # JWT auth, OAuth, TOTP
│   ├── users/             # Profiles, document upload
│   ├── jobs/              # Job CRUD, hybrid search
│   ├── chat/              # WebSocket real-time chat
│   ├── notifications/     # Email, SMS, push
│   └── payments/          # Stripe subscriptions
├── ai/
│   ├── resume_parser/     # OCR + spaCy NLP worker
│   ├── embedding/         # multilingual-e5-large FastAPI
│   └── match_engine/      # Bidirectional ANN + Claude
├── scripts/
│   └── schema.sql         # Full PostgreSQL schema
├── infra/monitoring/      # Prometheus + Grafana config
├── .github/workflows/     # CI/CD pipeline
├── docker-compose.yml     # Local dev orchestration
├── Makefile               # Developer commands
└── .env.example           # All environment variables
```

---

## API Reference

### Authentication
```
POST /v1/auth/register        Register a new user
POST /v1/auth/login           Login (returns JWT + refresh cookie)
POST /v1/auth/refresh         Rotate access token using httpOnly cookie
POST /v1/auth/logout          Revoke session
POST /v1/auth/verify-email    Verify email with token
POST /v1/auth/forgot-password Request password reset
POST /v1/auth/reset-password  Set new password
POST /v1/auth/totp/setup      Initialize TOTP 2FA
POST /v1/auth/totp/verify     Confirm TOTP setup
POST /v1/auth/oauth/{provider} Google / Apple Sign-In
```

### Jobs & Search
```
GET  /v1/jobs/search          Hybrid vector + keyword search
GET  /v1/jobs/{id}            Get single job posting
POST /v1/jobs                 Create job (recruiter)
POST /v1/jobs/{id}/apply      Apply to job (seeker)
GET  /v1/applications         List my applications
```

### Profiles
```
GET  /v1/seekers/me           Get seeker profile
PUT  /v1/seekers/me           Update seeker profile
POST /v1/seekers/me/documents Upload resume (triggers AI parse)
GET  /v1/seekers/me/recommendations  AI job recommendations
```

### Real-time Chat
```
WS   /v1/ws/chat?token=<jwt>  WebSocket connection
```

---

## Environment Variables

See `.env.example` for the complete list with descriptions. Key variables:

| Variable | Required | Description |
|----------|----------|-------------|
| `DATABASE_URL` | ✅ | PostgreSQL connection string |
| `REDIS_URL` | ✅ | Redis connection string |
| `JWT_SECRET` | ✅ | Min 32 chars, used for all JWT signing |
| `ANTHROPIC_API_KEY` | ✅ | For match reasoning (Claude API) |
| `SENDGRID_API_KEY` | ⚪ | Email (dev: logs to console) |
| `STRIPE_SECRET_KEY` | ⚪ | Payments (dev: use test key) |

---

## Production Deployment

For cloud deployment (AWS ap-northeast-1):

1. Use the Terraform configs in `infra/terraform/`
2. Push to `main` branch → GitHub Actions CI/CD runs automatically
3. Images are built, pushed to ECR, deployed to EKS via Helm

See `docs/adr/` for Architecture Decision Records.

---

## License

MIT © 2026 Work Match Inc.
