# Football Team Network

Production-oriented Go backend for Nigerian football teams and academies to register, verify their identity, pay for verification, appear in a nationwide directory, arrange matches, and chat privately after a match is accepted.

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
- [x] Required-document policy before review submission/resubmission and final team approval
- [x] Admin team approval/rejection; one-year verification and seven-day rejection resubmission window
- [x] Match request creation, acceptance, decline, cancellation, completion, history, and expiry
- [x] Private accepted-match chat
- [x] Health and database-readiness endpoints
- [x] HTTP server timeouts and bounded request bodies
- [x] Request-context propagation through core request database work
- [x] Docker production image running as a non-root user
- [x] GitHub Actions tests, vet, build, Docker build, and nationwide seed validation

### Remaining production operations

- [ ] Configure a Paystack secret in the production host before enabling real payment flows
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

Apply SQL files in `migrations/` in numeric order, then apply the nationwide location seed. Production migrations should be reviewed and applied deliberately rather than automatically at application startup.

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
2. It uploads the required REGISTRATION and COACH_LETTER documents. TEAM_ID/OWNER_ID remain legacy supported types, not new review requirements.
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

## Staging community-safety implementation (24 November 2026)

New work targets `staging`: feature branch → PR into staging → CI → merge into staging. Do not merge into master without explicit release approval. No co-authored trailers.

This staging history differs from master and is preserved; this batch does not backport or overwrite the earlier Android/deletion changes on master. Existing README sections above describe the older backend baseline and still require reconciliation with staging source.

### Five implementation items

- [x] Versioned Community Terms consent, stored transactionally at registration and required for existing teams before creating content.
- [x] Message reporting limited to another participant's messages in the reporter's match, with evidence snapshots and duplicate-open-report prevention.
- [x] Team reporting with reason/detail validation and private admin visibility.
- [x] Team blocking/unblocking enforced in both directions for chat and new match interactions, with pair locks and owner-only block management.
- [x] Admin moderation queue, message removal, account suspension/restoration and transactional action audit.

Migration `026_community_safety.sql` must be applied to the isolated staging database before setting `COMMUNITY_SAFETY_ENABLED=true` on staging. The switch defaults off and does not configure hosting automatically. Public safety routes require a team JWT; admin routes use the existing admin key. Admin audit identifies the shared credential, not an individual person.

Routes: `/api/community/terms` (GET/POST), `/api/community/reports` (POST), `/api/community/blocks` (GET/POST/DELETE), `/api/admin/community/reports` (GET), `/api/admin/community/action` (POST).

Open release gates: hosted staging smoke testing, operator-approved Terms and report/evidence retention, moderation staffing/response process, privacy/Data Safety reconciliation, signing and device QA. This batch does not establish Play approval or a production release. Reports, consent and audit records must be included in future deletion/retention design; do not enable production release until reviewed.

Implementation verified by isolated-database CI (including both-direction blocking and admin authorization); checkmarks indicate staging code completion. New regression coverage also checks blocking against an in-flight interaction. Hosted staging deployment is not verified here.

## Next five — staging release preparation

- [x] Default-off payment initialization requiring APP_ENVIRONMENT=staging, STAGING_TEST_CHECKOUT_ENABLED=true and a Paystack test key. Live-key initialization is denied.
- [x] Admin-only read-only release diagnostics with configuration presence/schema signals and no credentials in responses.
- [x] Data Safety source inventory and draft export in the matching frontend; final operator declaration remains open.
- [x] Public offline/reconnection recovery in the matching frontend without private caching or queued actions.
- [x] Current registration/coach-letter verification instructions and review error message.

New routes: `/api/payments/capabilities` (authenticated GET) and `/api/admin/release-readiness` (admin GET). No diagnostic changes settings, applies migrations, initiates payments or inspects private user records. Configuration presence is not provider/delivery verification. Overall production readiness deliberately remains false.

The billing classification of verification fees still requires review under Google Play policy; test-only Paystack support is not approval for Android checkout. Existing verification/webhook processing is separate from initialization gating.

Fresh deletion controls have now been selectively reconciled into staging in the deletion-journey batch below. Migrations, operator retention approval and hosted/runtime QA are still required; this does not imply production release.

These five checkmarks mean staging source implementation and CI verification. They do not close the broader billing, Data Safety, deletion, hosting, signing or physical-device release gates.

## Next five — staging deletion journey

- [x] Fresh password verification, 24-hour approval/deactivation expiry and database-backed attempt throttling, reconciled from the earlier reviewed implementation.
- [x] Authenticated owner-only request IDs/statuses without exposing admin notes or another team's records.
- [x] Expanded dependency/policy preview covering community records, schema prerequisites and operator blockers.
- [x] Serialized deactivation/cleanup with protected-request account locks, failure-stage audit, rollback/retry coverage and idempotent completion.
- [x] Password-confirmed owner cancellation before deactivation; cancellation cannot restore a deactivated account.

Apply 025 and 027 to the existing deletion schema; 026 is required when community safety is enabled. No migration is applied remotely by this batch. All deletion execution stays disabled unless DELETION_RETENTION_POLICY_APPROVED=true. If community records exist, COMMUNITY_DELETION_POLICY=redact must also be explicitly selected after operator review.

The proposed redaction option removes the deleted team's consent/block/suspension rows, redacts free-text evidence/details and review notes on reports involving that team, and retains report/decision metadata linked to the anonymized team tombstone. Unrelated reports, opponent-authored chat, payment records and shared fixtures remain. This is a reviewable technical option, not an operator-approved retention decision or a complete legal retention policy. Shared venue fields, logs, email and backup retention still require operator review.

Protected requests hold shared account locks through handler completion; deactivation and cleanup require the exclusive account lock. A busy account returns a retryable conflict rather than allowing a late write. Database rollback cannot restore external objects already removed; idempotent retry is tested. Failure audit contains only a stage label, not passwords, object keys or private document data.

New team routes: GET `/api/account-deletion/my-requests` and POST `/api/account-deletion/cancel`. Public submission remains generic to prevent account enumeration; team owners obtain their IDs after signing in. No production branch, host settings or real accounts are changed.

Implementation verified with disposable PostgreSQL lifecycle/self-service fixtures and the matching frontend tests. Transaction-scoped account leases avoid session-affinity assumptions under pooling. An outstanding email-change confirmation also cannot modify a deactivated account. Hosted migration/storage/device verification and operator policy decisions remain open.


## Next five — staging account security (25 November 2026)

- [x] Server-tracked sign-ins with random identifiers stored only as SHA-256 digests, 24-hour expiry, coarse browser labels and backend-validated frontend session identity.
- [x] Owner-only active-session list and individual revocation, including remote revocation on normal logout and honest local-only fallback feedback.
- [x] Current-password-confirmed sign-out everywhere with a persistent, separate action-attempt budget.
- [x] Atomic password reset and tracked-session revocation; recovery/email tokens cannot authorize team APIs.
- [x] Current-password-confirmed account/squad JSON download with an explicit data whitelist, private response headers and no opponent/credential/document/moderation data.

Apply migration `028_account_security.sql` to isolated staging first, then set `SESSION_TRACKING_ENABLED=true` on the backend. Default is false; this batch does not apply migrations, enable hosting flags or verify a deployed instance. Enabling tracking forces existing stateless sessions to sign in again. Coordinate backend deployment before frontend deployment because session identity now calls `/api/auth/me`. Frontend branch routing remains pinned to staging.

Tracked tokens continue to check their database record even if the issuance switch is later disabled. Disabling the switch permits legacy stateless tokens again; do not use that as a security rollback after enabling tracking. Legacy tokens issued before tracking cannot be individually revoked. Password reset revokes tracked sessions whenever the table exists. Login/reset issuance serialize on the team row. A sign-in performed after sign-out-everywhere may create a new session; change/reset the password if credentials are compromised.

Session metadata is limited to digest, team, coarse browser label and creation/expiry/revocation times. Labels are approximate, derived from untrusted browser headers, and are not device identity. No raw JWT, IP address or raw User-Agent is stored in these tables. At most 50 sessions remain active; expired/revoked identifiers are pruned at the next login. Failed and successful sensitive actions share a per-team/per-action limit of five per 15-minute window. Team deletion cleans both new security tables; operator approval remains mandatory before deletion can run. Broader metadata/log/backup retention remains open.

New authenticated routes: GET `/api/auth/me`, GET `/api/auth/sessions`, POST `/api/auth/sessions/revoke`, POST `/api/auth/sessions/revoke-all`, POST `/api/auth/logout`, POST `/api/account/export`. IDs and ownership come from the authenticated context; request bodies cannot select another team. The limited export covers contact/account fields and squad only, not a complete rights-request response; private documents, payments, shared fixtures/messages and moderation records require support review. Downloads contain personal information and should be removed from shared devices. Data Safety remains a draft.

Checkmarks denote source implementation plus passing CI, not Play approval. Hosted activation/migration, physical-device QA, signing/Play Console, billing classification, operator retention and final disclosures remain unticked release gates.

## Hosted staging activation — 25 November 2026

- [x] Applied repository migrations 025–028 to `football-team-network` → `staging-match-results` → `neondb`. Verified new tables, ownership timestamp, cancellation constraint and session/report indexes.
- [x] Merged staging-service environment settings and completed Render deploy `dep-dc3c12qfngtc73dj3eh0` of backend commit `5f8abce24c6782730425dffa9d7aac0abe73854d`.
- [x] Public backend liveness and database readiness returned HTTP 200; protected read endpoints reject missing authentication.
- [ ] Complete authenticated hosted session, consent, revocation, export and account-recovery checks with explicitly authorized synthetic staging fixtures.
- [ ] Complete protected Vercel frontend walkthrough and prove authenticated frontend/backend behavior.
- [ ] Verify storage isolation, uploads, support/email delivery, matches/chat/maps and Android device journeys.

The operator confirmed that the Render staging service uses the Neon staging branch above; Supabase is not the application database selected for this activation. No production database, production service, or production Git branch was modified.

Staging configuration now sets `APP_ENVIRONMENT=staging`, `COMMUNITY_SAFETY_ENABLED=true` and `SESSION_TRACKING_ENABLED=true`. `DELETION_RETENTION_POLICY_APPROVED=false`, `COMMUNITY_DELETION_POLICY` remains unset/empty, and `STAGING_TEST_CHECKOUT_ENABLED=false`. Existing secrets and unrelated settings were preserved. Old stateless sessions must sign in again. Deletion execution and payment initialization are not enabled by this activation.

Vercel reports the frontend staging deployment `dpl_95TfysLdfALdyv4a3T5ZEYBbkibF` at commit `09f2f0bf594e38d3e0c39481db121e7705e3d9bc` as READY. That is build/deployment evidence, not an authenticated walkthrough. Protected preview access needs separate authorization for the connector's temporary sharing link; do not disable deployment protection as a workaround.

No persistent synthetic test account was created. Authenticated hosted tests remain open until the operator authorizes a named staging fixture and test actions. Prior disposable PostgreSQL CI tests remain the implementation evidence, not a substitute for those hosted tests. This checklist does not close retention, billing, signing/Play Console, Data Safety or final release gates.

## Hosted synthetic account and frontend HTTP verification — 25 November 2026

- [x] Operator-authorized synthetic team #23 created on Neon `staging-match-results`, with fake contact details and UNVERIFIED status; no production account was used.
- [x] Hosted backend login, identity, session listing/revocation, sign-out everywhere, Terms consent, password-confirmed limited export and logout checks passed.
- [x] 34 HTTP checks passed through the protected Vercel staging frontend at commit `ee535945e7e6457011a3bf1cee747c951868f450`, including cookie security, no bearer in login JSON, backend-validated team #23 identity, dashboard/Settings HTML, session revocation, consent state, private owner export and normal/stale logout cookie cleanup.
- [x] All synthetic sessions were revoked; a final database query confirmed zero active sessions for team #23.
- [ ] Complete JavaScript-driven interactive browser, responsive/mobile and physical Android walkthroughs; HTTP and HTML checks do not establish those outcomes.
- [ ] Test actual email recovery delivery, external links/returns, maps/chat/matches, private uploads/storage isolation and interrupted connections.
- [ ] Obtain operator retention and billing decisions, finalize Data Safety and complete Play Console/signing/release gates.

The protected-preview checks used the operator-approved temporary staging-branch sharing link, configured with a 23-hour TTL and expiring at 2026-11-26 10:17:11 UTC. No link secret, password, bearer token or cookie value is recorded here. Vercel protection was not disabled. The synthetic account remains unverified for subsequent authorized staging testing; no account-deletion action was run.

These results supersede the earlier activation entry's pending account creation and frontend HTTP checks. That entry's references to no persistent fixture and pending sharing authorization described the state before the operator approved those actions. Authenticated recovery delivery and full interactive/device QA remain incomplete. No production service, database or Git release branch was modified.
