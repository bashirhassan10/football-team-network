# Football Team Network

Production-oriented Go backend for Nigerian football teams and academies to register, verify their identity, pay for verification, appear in a nationwide directory, arrange matches, and chat privately after a match is accepted.

Updated: 24 November 2026. This README describes code on `master`; deployed configuration and end-to-end production behavior still require verification.

Frontend: https://github.com/bashirhassan10/football-team-network-frontend

Website: https://naijafootballnetwork.com

## Status

The core backend is implemented and deployed. PostgreSQL schema migrations are versioned, nationwide location data covers all 36 Nigerian states plus the FCT and all 774 LGAs, CI validates the Go service and seed data, and verification documents are stored privately.

### Implemented

- [x] Team/academy registration with bcrypt password hashing
- [x] JWT login and authenticated team routes
- [x] All 37 states/FCT and 774 LGAs
- [x] Verified-team directory with state, LGA, and category filters
- [x] Paystack payment initialization, verification, signed webhook, ownership checks, and review-cycle consumption
- [x] Private verification-document upload for REGISTRATION, TEAM_ID, OWNER_ID, and OTHER
- [x] PDF/JPEG/PNG validation, 10 MiB document limit, SHA-256 metadata, private Supabase S3-compatible storage
- [x] Admin document listing, secure private viewing, approval, and rejection
- [x] Resubmission history with one active document per team/type
- [x] Current REGISTRATION and COACH_LETTER document policy before review submission/resubmission and final approval (some legacy error messages still name the previous three documents)
- [x] Admin team approval/rejection; one-year verification and seven-day rejection resubmission window
- [x] Match request creation, acceptance, decline, cancellation, completion, history, and expiry
- [x] Private accepted-match chat
- [x] Health and database-readiness endpoints
- [x] HTTP server timeouts and bounded request bodies
- [x] Request-context propagation through core request database work
- [x] Docker production image running as a non-root user
- [x] GitHub Actions tests, vet, build, Docker build, and nationwide seed validation

- [x] Password recovery, verified email-change flow and deletion-pending account access checks
- [x] Team logos, squad management, profile/settings and registration classification
- [x] Football division/age compatibility, accepted fixtures, result submissions, chat read tracking and per-team completion
- [x] Email notification code for verification, final review, payments and matches
- [x] Account-deletion requests, session ownership checks, admin impact/review, deactivation and private-data cleanup endpoints

These deletion endpoints exist in source; a complete, independently authenticated and regression-tested deletion workflow is not yet verified.

### Remaining production operations

- [ ] Verify production Paystack configuration, signed webhook delivery and complete payment/review flow securely; this review did not inspect secret values
- [ ] Confirm the production host deploys from the protected/default release branch
- [ ] Run a complete staging/production smoke test after final configuration
- [ ] Add centralized logs/metrics, alerting, and a documented backup/restore drill
- [ ] Consider a shared pgx connection pool and distributed/background job strategy before horizontal scaling
- [ ] Replace the shared admin API key with individual admin identities/roles as the admin product grows

## Architecture

| Component | Responsibility |
| --- | --- |
| `cmd/server` | Routing, startup validation, health/readiness, expiry scheduler, HTTP server |
| `internal/auth` | Password hashing, login, JWT validation, team ownership |
| `internal/teams` | Registration, directory, team review and verification lifecycle |
| `internal/verification` | Document validation, private storage, admin review, team status |
| `internal/payments` | Paystack initialization, verification, webhook |
| `internal/matches` | Match lifecycle |
| `internal/chat` | Accepted-match private messaging |
| `internal/deletion` | Request queue, ownership, review, deactivation and private-data cleanup |
| `internal/notifications` | Email delivery and test-recipient routing |
| `internal/states` | State/LGA lookup |
| `internal/admin` | Admin API-key protection |
| `internal/database` | PostgreSQL connections |
| `migrations` | Versioned PostgreSQL schema |
| `seeds` | Nationwide Nigerian state/LGA data |

## Technology

- Go 1.26
- PostgreSQL / Neon
- `pgx/v5`
- Supabase private object storage through its S3-compatible API
- Paystack
- HS256 JWT + bcrypt
- Docker
- GitHub Actions

## Configuration

The application reads configuration from environment variables. Never commit production secrets.

| Variable | Required | Purpose |
| --- | --- | --- |
| `DATABASE_URL` | Yes | PostgreSQL connection string |
| `JWT_SECRET` | Yes | JWT signing secret |
| `ADMIN_API_KEY` | Yes | Admin-route credential |
| `PAYSTACK_SECRET_KEY` | For payments | Paystack server secret |
| `RESEND_API_KEY`, `EMAIL_FROM` | For email | Email provider key and verified sender |
| `APP_URL` | For recovery/email change | Frontend return/link origin |
| `API_PUBLIC_URL` | For email change | Public backend confirmation-link origin |
| `NOTIFICATION_EMAILS_ENABLED` | Optional | Set to `true` to enable notification flows that use this switch |
| `ADMIN_NOTIFICATION_EMAIL` | Optional | Admin notification recipient |
| `NOTIFICATION_TEST_EMAIL` | Staging/testing | Notification-recipient override; verify before production use |
| `PORT` | No | HTTP port; defaults to 8080 |
| `VERIFICATION_STORAGE_PROVIDER` | For document storage | `supabase` or `local` |
| `SUPABASE_STORAGE_BUCKET` | Supabase mode | Private bucket name |
| `SUPABASE_S3_ENDPOINT` | Supabase mode | S3-compatible endpoint |
| `SUPABASE_S3_REGION` | Supabase mode | Storage region |
| `SUPABASE_S3_ACCESS_KEY_ID` | Supabase mode | Server-side access key |
| `SUPABASE_S3_SECRET_ACCESS_KEY` | Supabase mode | Server-side secret key |
| `VERIFICATION_STORAGE_DIR` | Local mode | Local private storage directory |

For local development, use test credentials and follow `.env.example`.

## Database setup

Review and apply SQL files in dependency order, then apply the nationwide location seed. Filenames mix numeric and date prefixes; do not assume a simple lexical sort is a complete migration runner. Migration `024_production_release_schema_preparation.sql` adds deletion tables, `teams.deletion_pending_at` and the coach-letter document type. Apply and verify required schema before code that queries it; do not infer production application from the file's presence. Production migrations should be reviewed and applied deliberately rather than automatically at application startup.

## API

Team routes use `Authorization: Bearer <token>`. Admin routes use `X-Admin-Key`.

| Method | Route | Access / purpose |
| --- | --- | --- |
| GET/HEAD | `/health` | Public liveness |
| GET/HEAD | `/ready` | Public database readiness |
| GET | `/api/states` | Public states/FCT |
| GET | `/api/states/{id}/lgas` | Public LGAs |
| GET | `/api/teams` | Public verified-team directory |
| POST | `/api/teams` | Public registration |
| POST | `/api/auth/login` | Public login |
| POST | `/api/payments` | Authenticated owning team |
| POST | `/api/payments/verify` | Authenticated owning team |
| POST | `/api/payments/webhook` | Signed Paystack webhook |
| POST | `/api/verification/documents` | Authenticated team document upload |
| GET | `/api/verification/status` | Authenticated team's document status/history |
| POST | `/api/teams/submit-review` | Authenticated owning team; payment/document gated |
| GET | `/api/admin/verification/documents` | Admin document queue/history |
| GET/HEAD | `/api/admin/verification/documents/view` | Admin private document retrieval |
| POST | `/api/admin/verification/documents/approve` | Admin document approval |
| POST | `/api/admin/verification/documents/reject` | Admin document rejection |
| POST | `/api/teams/approve` | Admin final team approval |
| POST | `/api/teams/reject` | Admin team rejection |
| POST | `/api/matches` | Authenticated match creation |
| POST | `/api/matches/accept` | Authenticated receiver |
| POST | `/api/matches/decline` | Authenticated receiver |
| POST | `/api/matches/cancel` | Authenticated sender |
| POST | `/api/matches/complete` | Authenticated participant |
| GET | `/api/matches/team` | Authenticated team history |
| GET/POST | `/api/chat/messages` | Accepted-match participants |

Normal JSON bodies are bounded; verification multipart uploads have a dedicated 10 MiB document limit.

## Verification lifecycle

1. A team registers and logs in.
2. It uploads the current required REGISTRATION and COACH_LETTER documents. Legacy TEAM_ID and OWNER_ID types remain supported for historical records; OTHER is also accepted.
3. Admin reviews each private document.
4. The team completes its verification payment.
5. Review submission requires the latest copy of both required document types to be APPROVED.
6. Admin final approval independently rechecks those required documents before marking the team VERIFIED.
7. Approval lasts one year. A rejected team has a seven-day resubmission window; required documents are still enforced.
8. Rejected document attempts remain as history while only the latest attempt for each type represents current status.

## Development and CI

Run locally:

```sh
go mod download
go test ./...
go vet ./...
go run ./cmd/server
```

CI checks module tidiness, tests, vet, server compilation, production Docker build, and nationwide location-seed integrity.

## Deployment

A production Dockerfile is included. The service expects TLS termination and secret injection from the hosting platform. Health probes should use `/health`; readiness probes should use `/ready`.

Current hosted API:

`https://football-team-network.onrender.com`

Before enabling production payments, configure `PAYSTACK_SECRET_KEY` privately in the hosting platform and test the complete payment webhook/review flow. Do not place secret values in GitHub, README files, screenshots, or chat messages.

## Security notes

- Passwords are bcrypt-hashed.
- JWT-protected ownership checks prevent teams from acting on another team's payment/review resources.
- Admin verification documents are served through authenticated backend routes rather than public storage URLs.
- Upload types, sizes, extensions, and content signatures are validated.
- A partial PostgreSQL unique index plus typed SQLSTATE handling protects concurrent active-document uploads.
- HTTP timeouts and request-size limits reduce resource-exhaustion exposure.
- Database errors and storage configuration details are not intentionally exposed to clients.

## License

Add the project's chosen license before public distribution if one has not already been selected.

## Additional API surface

See `cmd/server/main.go` for the authoritative route registration.

| Routes | Purpose |
| --- | --- |
| `/api/auth/forgot-password`, `/api/auth/reset-password` | Password recovery |
| `/api/auth/request-email-change`, `/api/auth/confirm-email-change` | Request and confirm new email |
| `/api/teams/{id}`, `/api/team/settings`, `/api/team/football-category` | Authenticated profiles/settings/classification |
| `/api/team/logo`, `/api/teams/logo` | Team upload and public logo retrieval |
| `/api/squad`, `/api/squad/{id}` | Authenticated squad management |
| `/api/matches/fixtures`, `/api/matches/result` | Accepted fixture list and score submission |
| `/api/payments/status` | Authenticated payment status |
| `/api/account-deletion/requests` | Public deletion request submission |
| `/api/account-deletion/verify-ownership` | Authenticated session/request identity check |
| `/api/admin/account-deletion/requests`, `/api/admin/account-deletion/requests/update` | Admin queue and review status |
| `/api/admin/account-deletion/impact`, `/api/admin/account-deletion/approve` | Dependency inspection and review approval |
| `/api/admin/account-deletion/prepare-deactivation` | Mark approved team deletion-pending |
| `/api/admin/account-deletion/execute` | Erase private data after deactivation |
| `/api/admin/teams/pending-review`, `/api/admin/teams/registration-classification` | Admin team queue/classification |

Directory list handling and frontend access restrictions should be reviewed together; the frontend currently requires sign-in for discovery. Do not assume the backend list is private solely because its frontend proxy is authenticated.

## Account deletion: implemented mechanics and open gates

Source implements request submission, matching signed-in ownership, admin inspection/approval, deactivation, external verification-object deletion and transactional database cleanup. It removes verification rows, logos and squad records; redacts sender-authored messages and team personal fields; retains a team tombstone plus payment/shared-match associations; and records completion.

- [x] Require the current password for ownership verification; approval/deactivation require a verification timestamp within 24 hours (migration 025).
- [x] Add explicit frontend deactivation before erasure, paired with preparation-state API and authenticated proxy tests (frontend PR #63).
- [ ] Verify access revocation across login, JWT-protected handlers, recovery and email-change flows.
- [ ] Define retention/minimization for payments, shared match locations, deletion audit, logs, email and backups.
- [ ] Test external-object failure/retry, partial cleanup, concurrent execution and database rollback with disposable staging accounts.
- [ ] Add dedicated deletion regression coverage; the existing green Go suite does not establish complete deletion correctness.

External objects are deleted before the database transaction; database rollback cannot restore them. Do not describe this as an atomic storage-and-database operation. Older deletion/release documents saying there is no execution endpoint are stale.

## Android / Google Play dependency checklist

Android packaging is owned by the frontend's isolated [preparation branch](https://github.com/bashirhassan10/football-team-network-frontend/tree/chore/android-play-release-prep). It records package ID `com.naijafootballnetwork.app`. As of 24 November 2026, inspected run 45404641520 generated the TWA project and verified API 36 settings, but the unsigned AAB build passed in frontend PR run 45414505882 after fixing minimum SDK 24 and canonical www host; no signed Play release was verified.

- [ ] Complete production-like account deletion QA and obtain operator retention approval.
- [ ] Add chat reporting/blocking, moderation handling and appropriate Terms acceptance.
- [ ] Assess Paystack verification-payment eligibility under current Play Billing rules.
- [ ] Reconcile Data Safety with actual database, document, location, chat, payment, email and hosting data flows.
- [ ] Verify current deployed schema/configuration and full staging journeys before release.

## Contribution workflow

Branch from current `master`, commit and push scoped changes, open a PR, wait for applicable CI checks to pass, then merge when authorized. Keep implementation checkboxes current and do not add co-authored trailers.

Documentation-only merges do not apply database migrations, execute deletions, change production secrets or authorize Android publication.

## First five release items: deletion implementation

Migration `025_deletion_fresh_ownership.sql` must be applied before deploying these handlers. Old session-only verifications have no timestamp and cannot approve or prepare deletion without reauthentication. Admin impact includes `deactivation_prepared` for the matching frontend.

`DELETION_RETENTION_POLICY_APPROVED=true` is required for preparation and execution. It defaults off: the operator has not approved retention periods or shared-record policy. Do not enable it merely because CI passes. Existing payment/shared-match retention behavior is a technical baseline, not an approved retention policy.

`TestDeletionLifecycle` exercises disposable-schema password rejection, expired verification, review/deactivation order, policy gating, storage-failure retry, database rollback after object removal, anonymization and preservation of opponent/payment records. CI explicitly requires this database test to pass without skipping. Production-like Supabase cleanup, concurrency/recovery validation and operator retention approval remain unticked under the broader release gate.
