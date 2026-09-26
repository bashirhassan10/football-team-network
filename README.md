# Football Team Network

A Go backend for Nigerian football teams and academies to register, complete paid verification, appear in a location-based directory, arrange matches, and privately chat after a match request is accepted.

> **Status:** Backend MVP in progress. Core registration, authentication, payment/verification, directory, match, and accepted-match chat workflows are implemented. Versioned PostgreSQL migrations are committed, and location seed data currently covers Kano and Jigawa. Payment initialization, manual verification, and review submission enforce authenticated team ownership, and verification payments are consumed per review cycle. The service still needs broader Nigeria location data, automated tests, CI, further security hardening, and production operations work before production use.

## How it works

1. A team registers with its contact details, category, pitch address, state, and LGA.
2. The team logs in with email and password to receive a 24-hour JWT.
3. The authenticated team initializes its own ₦5,000 verification payment through Paystack. Manual verification is restricted to a payment reference belonging to the authenticated team; a signed Paystack webhook can also confirm payment.
4. After a successful payment, the authenticated team submits itself for admin review. A successful payment is consumed for that review cycle. An admin approves or rejects it. Approval lasts one year; rejection permits resubmission within seven days without another payment.
5. Verified teams appear in the directory and can send, accept, decline, cancel, or complete match requests. Pending requests expire after their match date.
6. Participants in an accepted match can send and retrieve private match messages.

## Stack and layout

- Go 1.26 (per `go.mod`), standard library `net/http`
- PostgreSQL using `pgx/v5`
- bcrypt password hashes, HS256 JWTs, Paystack REST API

| Path | Responsibility |
| --- | --- |
| `cmd/server/main.go` | Routes, configuration validation, startup checks, hourly expiry ticker, HTTP server |
| `internal/teams` | Registration, verified directory, review decisions, verification expiry and payment-backed review lifecycle |
| `internal/auth` | Password hashing, login, JWT middleware, authenticated team ownership enforcement |
| `internal/payments` | Paystack initialization, authenticated manual verification, signed webhook |
| `internal/matches` | Match requests, state changes, team history, expiry |
| `internal/chat` | Private messaging for participants in accepted matches |
| `internal/states` | State and LGA lookup |
| `internal/admin` | Admin key middleware |
| `internal/config` | Required environment validation |
| `internal/database` | PostgreSQL connection |
| `migrations` | Versioned PostgreSQL schema migrations |
| `seeds` | Location seed data; currently Kano and Jigawa |

## Feature checklist

A checked box means code/data for the feature is present in the repository, **not** that it has been fully tested or hardened for production.

### Implemented

- [x] Register Academy or Normal Team with required fields, minimum 8-character password, bcrypt hashing, and LGA/state relationship validation
- [x] Email/password login and 24-hour JWT issuance
- [x] JWT protection for match routes; sender identity taken from token
- [x] Public directory of unexpired verified teams, filterable by state ID, LGA ID, and category
- [x] State list and state-specific LGA list endpoints
- [x] Initialize ₦5,000 Paystack payment and save a pending reference
- [x] Authenticated manual payment verification bound to the owning team; status, reference, amount, and currency validated through Paystack
- [x] Idempotent repeated/concurrent payment verification handling
- [x] Paystack `charge.success` webhook with HMAC-SHA512 signature validation
- [x] Submit paid team for review; admin-key-protected approval and rejection
- [x] Authenticated team ownership enforced for payment initialization, manual payment verification, and review submission
- [x] Successful payment consumed once per new verification review cycle
- [x] New verification payment blocked while a team is under review or actively verified
- [x] One-year approval, seven-day rejection resubmission without another payment, and hourly verification expiry
- [x] Versioned migration for payment review-consumption tracking and lookup index
- [x] Verified team match creation and authenticated participant actions: accept, decline, cancel, complete
- [x] Authenticated verified team match history and hourly pending match expiry
- [x] Private chat for authenticated participants after a match is accepted
- [x] Versioned PostgreSQL migrations for states, LGAs, teams, payments, match requests, and match messages
- [x] Kano state and all 44 Kano LGAs seeded
- [x] Jigawa state and all 27 Jigawa LGAs seeded, including Dutse
- [x] `.env.example` and required environment configuration validation
- [x] Configurable server `PORT`, defaulting to `8080`

### Next development steps

- [ ] Expand location seed data from Kano and Jigawa to all 36 Nigerian states plus the FCT and their LGAs
- [ ] Add automated tests for registration, auth, authorization, location validation, verification state changes, payment/webhook idempotency, payment review-cycle consumption, match transitions, and private chat authorization
- [ ] Add CI to run formatting, vetting, tests, and build on each change
- [ ] Bound request bodies, set HTTP server timeouts, propagate request contexts throughout database and upstream calls, and use a shared connection pool
- [ ] Add rate limits for login and payment endpoints, secret management, and an admin identity/role system instead of one shared key
- [ ] Document consistent API contracts and JSON errors; add health/readiness endpoints and structured logs/metrics
- [ ] Provide deployment configuration, TLS termination, database backups, migration rollout/rollback procedures, and operational monitoring
- [ ] Run a staging end-to-end test with PostgreSQL and Paystack test keys before accepting real payments

## Local development

### Prerequisites

Install Go 1.26 (or the version declared by `go.mod`) and PostgreSQL. Obtain Paystack **test** credentials for payment development.

### Configuration

Copy `.env.example` as a reference for required configuration. The application reads environment variables directly; do not commit real secrets.

| Variable | Purpose |
| --- | --- |
| `DATABASE_URL` | PostgreSQL connection string |
| `JWT_SECRET` | Secret used to sign team JWTs |
| `ADMIN_API_KEY` | Value supplied through `X-Admin-Key` on admin routes |
| `PAYSTACK_SECRET_KEY` | Paystack test secret for local development |
| `PORT` | Optional HTTP server port; defaults to `8080` |

Example:

```sh
export DATABASE_URL='postgres://USER:PASSWORD@localhost:5432/football_team_network?sslmode=disable'
export JWT_SECRET='replace-with-a-long-random-secret'
export ADMIN_API_KEY='replace-with-a-separate-random-secret'
export PAYSTACK_SECRET_KEY='sk_test_replace_me'
export PORT='8080'
go run ./cmd/server
```

Apply the SQL files in `migrations/` in numeric order, then apply `seeds/001_states_lgas.sql`. Current committed seed coverage is Kano and Jigawa only.

## API reference

`Authorization: Bearer <token>` is required for protected team routes. Admin routes use `X-Admin-Key: <ADMIN_API_KEY>`. JSON request bodies need `Content-Type: application/json`.

| Method | Route | Body / query | Access |
| --- | --- | --- | --- |
| GET | `/` | — | Public |
| GET | `/api/states` | — | Public |
| GET | `/api/states/{state_id}/lgas` | — | Public |
| POST | `/api/teams` | Team registration fields | Public |
| GET | `/api/teams` | Optional `state_id`, `lga_id`, `category` filters | Public |
| POST | `/api/auth/login` | `email`, `password` | Public |
| POST | `/api/payments` | `team_id` | Authenticated owning team JWT |
| POST | `/api/payments/verify` | `reference` | Authenticated owning team JWT; reference must belong to the authenticated team |
| POST | `/api/payments/webhook` | Paystack event and signature header | Paystack |
| POST | `/api/teams/submit-review` | `team_id` | Authenticated owning team JWT |
| POST | `/api/teams/approve` | `team_id` | Admin key |
| POST | `/api/teams/reject` | `team_id`, `reason` | Admin key |
| POST | `/api/matches` | `receiver_team_id`, RFC3339 `match_date`, `location`, optional `message` | Verified team JWT |
| POST | `/api/matches/accept` | `match_request_id` | Verified receiver JWT |
| POST | `/api/matches/decline` | `match_request_id` | Verified receiver JWT |
| POST | `/api/matches/cancel` | `match_request_id` | Verified sender JWT |
| POST | `/api/matches/complete` | `match_request_id` | Verified participant JWT |
| GET | `/api/matches/team` | — | Verified team JWT |
| GET | `/api/chat/messages?match_request_id=...` | `match_request_id` query | Accepted-match participant JWT |
| POST | `/api/chat/messages` | `match_request_id`, `message` | Accepted-match participant JWT |

## Roadmap: MVP to production

1. **Complete nationwide location coverage:** expand the current Kano/Jigawa seed to all 36 states plus FCT and their LGAs, while preserving state/LGA relationship validation.
2. **Test payment and verification lifecycle:** add automated coverage for authenticated ownership, manual verification, webhook idempotency, review payment consumption, rejected-team resubmission, active-verification blocking, and expired-team renewal.
3. **Test the core journey:** cover register → login → pay → review → directory → match → accepted-match chat, including authorization and failure cases.
4. **Reliable service:** add CI, connection pooling, request contexts/timeouts, rate limiting, health checks, logs, and metrics.
5. **Release process:** add deployment configuration, TLS, staging with Paystack test mode, backups, migration rollout/rollback, monitoring, and managed secrets.
6. **Production gate:** verify the complete workflow in staging before switching to production credentials.

## Current limitations

- Location seed data currently covers Kano and Jigawa only; nationwide Nigeria coverage is not complete.
- Automated tests and CI are not yet committed, including automated coverage of the new payment lifecycle rules.
- Production deployment, monitoring, backup, and rollback configuration are not yet committed.
- Expiry jobs run inside the HTTP process at startup and every hour; multiple replicas would each run them.

This README tracks the current implemented backend and the remaining path to production.