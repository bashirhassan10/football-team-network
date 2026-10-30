# NFN backend production release — 2026-10-30

Status: **NOT READY TO MERGE**. This branch starts from `master` and currently contains release planning only; no feature reconciliation has been applied.

## Verified
- Client Paystack test checkout and server verification succeeded on Staging; **live payment not tested**.
- Neon Production pre-deploy branch `nfn-production-pre-deploy-backup-20261030` is ready; older snapshot remains.
- Production schema already has `teams.football_division` and `teams.age_category` with check constraints.

## Required before merging
- [ ] Reconcile test branch `test/staging-match-request-guards-20261029` against `master`, preserving master security changes.
- [ ] Review `internal/matches/matches.go`, `internal/teams/teams.go`, `cmd/server/main.go` and category guards for behavioral compatibility.
- [ ] Review `match_chat_reads` and `match_team_completions` migration dependencies; do not copy Staging data into Production.
- [ ] Run backend unit, security, database integration, and authenticated HTTP tests.
- [ ] Verify frontend release compatibility and Paystack production environment without exposing secrets.
- [ ] Obtain explicit Production merge/deploy approval.

Do not merge this checklist-only PR as a feature release.
