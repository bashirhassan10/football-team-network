# Football Team Network

A Go backend for Nigerian football teams and academies to register, complete paid verification, appear in a location based directory, and arrange matches with other verified teams.

> **Status:** Backend MVP in progress. The API handlers and an initial PostgreSQL schema exist. Seed data includes all 36 states and the FCT, plus LGAs for Benue (23), Kano (44), and Jigawa (27, including Dutse). Other states' LGAs still need a reviewed dataset before nationwide registration. This is not production ready.

## How it works

1. A team registers with its contact details, category, pitch address, state, and LGA.
2. The team logs in with email and password to receive a 24 hour JWT.
3. A ₦5,000 verification payment is initialized through Paystack. Verification can be confirmed through the verify endpoint or a signed webhook.
4. After a successful payment, the team submits for admin review. An admin approves or rejects it. Approval lasts one year; rejection permits resubmission within seven days.
5. Verified teams appear in the directory and can send, accept, decline, cancel, or complete match requests. Pending requests expire after their match date.

## Stack and layout

- Go 1.26 (per `go.mod`), standard library `net/http`
- PostgreSQL using `pgx/v5`
- bcrypt password hashes, HS256 JWTs, Paystack REST API

| Path | Responsibility |
| --- | --- |
| `cmd/server/main.go` | Routes, startup checks, hourly expiry ticker, HTTP server on port 8080 |
| `internal/teams` | Registration, verified directory, review decisions, verification expiry |
| `internal/auth` | Password hashing, login, JWT middleware |
| `internal/payments` | Paystack initialization, verification, signed webhook |
| `internal/matches` | Match requests, state changes, team history, expiry |
| `internal/states` | State and LGA lookup |
| `internal/admin` | Admin key middleware |
| `internal/database` | PostgreSQL connection |
| `db/migrations` | Initial schema and starter location seed |

## Feature checklist

A checked box means code for the feature is present in this branch's baseline, **not** that the feature has been tested or hardened for production.

### Implemented

- [x] Register Academy or Normal Team with required fields, minimum 8 character password, bcrypt hashing, and LGA/state relationship validation
- [x] Email/password login and 24 hour JWT issuance
- [x] JWT protection for match routes; sender identity taken from token
- [x] Public directory of unexpired verified teams, filterable by state ID, LGA ID, and category
- [x] State list and state specific LGA list endpoints
- [x] Initialize ₦5,000 Paystack payment and save a pending reference
- [x] Verify payment through Paystack; validate status, reference, amount, and currency
- [x] Paystack `charge.success` webhook with HMAC-SHA512 signature validation
- [x] Submit paid team for review; admin key protected approval and rejection
- [x] One year approval, seven day rejection resubmission window, and hourly verification expiry
- [x] Verified team match creation and authenticated participant actions: accept, decline, cancel, complete
- [x] Authenticated verified team match history and hourly pending match expiry

### Needed before production

- [x] Initial PostgreSQL schema for `teams`, `payments`, `match_requests`, `states`, and `lgas`, with constraints and indexes
- [x] Re-runnable location seeds for 36 states, FCT, and LGAs in Benue (23), Kano (44), and Jigawa (27)
- [ ] Complete and verify LGA seed data for the other 33 states and FCT; add a migration tracking/rollback process
- [ ] Require authenticated team ownership for payment initialization and review submission; review payment verification access and eligibility rules
- [ ] Tests for registration, auth, authorization, verification state changes, payment/webhook idempotency, and match transitions
- [ ] CI to run formatting, vetting, tests, and build on each change
- [ ] Bound request bodies, set HTTP server timeouts, propagate request contexts to database and upstream calls, and use a shared connection pool
- [ ] Add rate limits for login and payment endpoints, secret management, and an admin identity/role system in place of one shared key
- [ ] Define payment renewal rules for expired teams and prevent an old successful payment from authorizing an unintended new review
- [ ] Document API contracts and consistent JSON error responses; add health/readiness endpoints and structured logs/metrics
- [ ] Provide deployment configuration, TLS termination, database backups, migration rollout and rollback procedures, and operational monitoring
- [ ] Run a staging end to end test with PostgreSQL and Paystack test keys before accepting real payments

## Local development

### Prerequisites

Install Go 1.26 (or the version declared by `go.mod`) and PostgreSQL. Obtain Paystack **test** credentials for payment development.

### Configuration

Set these in your shell or secret manager; the application reads environment variables directly and does not load a `.env` file itself:

| Variable | Purpose |
| --- | --- |
| `DATABASE_URL` | PostgreSQL connection string |
| `JWT_SECRET` | Secret used to sign team JWTs |
| `ADMIN_API_KEY` | Value supplied through `X-Admin-Key` on admin routes |
| `PAYSTACK_SECRET_KEY` | Paystack test secret for local development |

For example, supply your own values (do not commit them):

```sh
export DATABASE_URL='postgres://USER:PASSWORD@localhost:5432/football_team_network?sslmode=disable'
export JWT_SECRET='replace-with-a-long-random-secret'
export ADMIN_API_KEY='replace-with-a-separate-random-secret'
export PAYSTACK_SECRET_KEY='sk_test_replace_me'

# Create the empty database first, then apply schema and location seed in order.
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f db/migrations/001_initial_schema.sql
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f db/migrations/002_seed_locations.sql
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f db/migrations/003_seed_kano_jigawa_lgas.sql

go run ./cmd/server
```

The server listens on `http://localhost:8080`. `GET /` returns a plain text startup message.

Run the schema once on a **new, empty database**. The seed is safe to rerun. These SQL files are not automatically applied by the Go server; use a migration tracking tool before operating an existing production database. Benue, Kano, and Jigawa have complete LGA lists in these starter seeds; Dutse belongs to Jigawa. Other states have no LGAs in the seed yet. The server checks expiry tables during startup and exits if the schema is missing.

### Example requests

After applying the SQL, find the correct IDs (do not assume they start at 1):

```sh
psql "$DATABASE_URL" -c "SELECT s.id AS state_id, l.id AS lga_id FROM states s JOIN lgas l ON l.state_id = s.id WHERE s.name = 'Benue' AND l.name = 'Makurdi';"
```

Then register a team, replacing `STATE_ID` and `LGA_ID` below with those two numbers:

```sh
curl -X POST http://localhost:8080/api/teams \
  -H 'Content-Type: application/json' \
  -d '{"team_name":"Makurdi FC","category":"Normal Team","contact_name":"Team Manager","phone":"08000000000","email":"team@example.com","password":"change-this-password","pitch_address":"Makurdi","state_id":STATE_ID,"lga_id":LGA_ID}'
```

Then log in and use the returned `token` for match endpoints:

```sh
curl -X POST http://localhost:8080/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"team@example.com","password":"change-this-password"}'

curl 'http://localhost:8080/api/teams?category=Normal%20Team&state_id=STATE_ID'
```

The payment and review endpoints currently accept `team_id` in the request body without team authentication. Treat them as development endpoints until ownership authorization is added.

## API reference

`Authorization: Bearer <token>` is required for match routes. Admin routes use `X-Admin-Key: <ADMIN_API_KEY>`. JSON request bodies need `Content-Type: application/json`.

| Method | Route | Body / query | Access |
| --- | --- | --- | --- |
| GET | `/` | — | Public |
| GET | `/api/states` | — | Public |
| GET | `/api/states/{state_id}/lgas` | — | Public |
| POST | `/api/teams` | `team_name`, `category`, `contact_name`, `phone`, `email`, `password`, `pitch_address`, `state_id`, `lga_id` | Public |
| GET | `/api/teams` | Optional `state_id`, `lga_id`, `category` query filters | Public |
| POST | `/api/auth/login` | `email`, `password` | Public |
| POST | `/api/payments` | `team_id` | Currently public |
| POST | `/api/payments/verify` | `reference` | Currently public |
| POST | `/api/payments/webhook` | Paystack event and signature header | Paystack |
| POST | `/api/teams/submit-review` | `team_id` | Currently public |
| POST | `/api/teams/approve` | `team_id` | Admin key |
| POST | `/api/teams/reject` | `team_id`, `reason` | Admin key |
| POST | `/api/matches` | `receiver_team_id`, RFC3339 `match_date`, `location`, optional `message` | Verified team JWT |
| POST | `/api/matches/accept` | `match_request_id` | Verified receiver JWT |
| POST | `/api/matches/decline` | `match_request_id` | Verified receiver JWT |
| POST | `/api/matches/cancel` | `match_request_id` | Verified sender JWT |
| POST | `/api/matches/complete` | `match_request_id` | Verified participant JWT |
| GET | `/api/matches/team` | — | Verified team JWT |

Paystack receives `500000` kobo; local payment rows store `5000` naira. Register a Paystack webhook URL ending in `/api/payments/webhook` in the Paystack dashboard when testing an externally reachable deployment.

## Roadmap: from first run to production

1. **Reproducible setup:** complete the remaining LGA data and introduce migration tracking and rollback. The initial schema and Benue, Kano, and Jigawa seeds are committed.
2. **Secure workflows:** tie payment and review operations to the logged in team; specify renewal and repayment rules. Add meaningful integration tests with a disposable database and mocked Paystack responses.
3. **Reliable service:** pool database connections, use contexts and timeouts, make webhooks safely repeatable, limit abusive traffic, and expose health checks and logs.
4. **Release process:** add CI, configuration documentation, container/deployment files, TLS, staging with Paystack test mode, migrations, backups, monitoring, and a rollback plan.
5. **Production gate:** verify the full register → pay → review → directory → match journey in staging, including failure and retry cases, then switch to production credentials through managed secrets.

## Current limitations

There is an initial schema and starter location seed, but no complete nationwide LGA seed, migration runner, automated tests, CI workflow, frontend, or deployment files. The expiry jobs run inside the HTTP process at startup and every hour; multiple replicas would each run them. This README describes current code and a path to production, rather than claiming the service is ready to deploy.
