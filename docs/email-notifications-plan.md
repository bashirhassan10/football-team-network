# NFN Email Notifications — Staging Rollout

## Goal
Send transactional email to a team's registered address when important verification, payment and match events happen. Keep production unchanged until staging end-to-end checks pass.

## Event rollout
1. Document APPROVED or REJECTED: include document type, status and rejection reason where applicable. Never attach private identity documents.
2. Team VERIFIED or REJECTED: include next steps and verified expiration if applicable.
3. Payment confirmed: only after server-side verified Paystack transaction; avoid duplicate email on webhook retries.
4. Match request created: notify the receiving team. Match accepted or declined: notify the requesting team. Avoid exposing private contact details.

## Design requirements
- Use server-side RESEND_API_KEY and a verified EMAIL_FROM sender; never expose the key to browsers.
- Resolve recipient email from authenticated database team records, not from user-supplied event payloads.
- Do not fail a successful business operation solely because Resend is unavailable. Persist or queue failed notifications for retry; log non-sensitive delivery metadata.
- Add idempotency by event ID and recipient, particularly for Paystack webhook retries.
- Escape untrusted strings for HTML email, or send plain text only. Avoid passwords, API keys, payment card data, identity documents or other sensitive data in email.
- Use a configurable APP_URL pointing to the appropriate environment; no production links from staging notifications.
- In staging, route messages to a designated test inbox or explicitly authorized test team accounts only; do not email real teams during tests.
- Check Resend sending limits and bounce behavior. Add notification opt-out policy for non-essential emails; security and transactional notices remain distinct.

## Release gates
- [ ] Map exact existing backend event handlers and team-email lookup queries.
- [ ] Implement reusable mail sender and event-specific templates.
- [ ] Unit-test sender failure, template escaping and event idempotency.
- [ ] Run Go tests and build in CI.
- [ ] Deploy staging with staging-only credentials and recipients.
- [ ] Test approve/reject, payment, verification and match flows without changing production data.
- [ ] Review logs, privacy and operational fallback before merge.
