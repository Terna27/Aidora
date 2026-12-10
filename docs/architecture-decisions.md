# AIDORA — architecture and policy decisions

## Established decisions (from prior project work; verify implementation)
- Go modular monolith, chi, pgx, PostgreSQL/PostGIS, Goose; web React/TypeScript/Vite; REST /api/v1 and success/data/error envelope.
- Backend roles patient, responder, admin; multiple roles supported. Frontend role names are separate. No implicit privilege escalation.
- Argon2id passwords; Ed25519 access JWT 15 minutes; hashed refresh tokens, 30-day sliding expiry, rotate every successful refresh, reuse revokes active family. AUTH_REFRESH_TOKEN_LIFETIME explicitly required.
- Email-only delivery initially, SMS disabled; no paid usage without approval. Revisit verification friction and phone-only compatibility before launch; no verification bypass.
- SOS GPS finite valid coordinates, optional nonnegative finite accuracy; MANUAL requires village/community, landmark or street address, notes alone insufficient, no GPS fields. Required Idempotency-Key scoped to patient and normalized payload hash, 24h retention, replay 202; one active emergency per patient.
- Main states CREATED -> DISPATCHING -> ACCEPTED -> PICKUP_ARRIVED -> PATIENT_ONBOARD -> HOSPITAL_SELECTED -> IN_TRANSIT -> ARRIVED -> COMPLETED. Other states EXPIRED, ESCALATED, REASSIGNING, FAILED_CONTACT, CANCELLED. Patient cancellation allowed before boarding in approved preboarding states, forbidden from PATIENT_ONBOARD onward. No reassignment after boarding. Verify exact transitions against backend source.

## Provisional / proposed (not permanent approved product policy)
- Frontend maps patient/responder to PATIENT/RESPONDER only, rejects unsupported portal selection; patient-first default for multi-role users is provisional. Admin mapping deferred pending authorization contract.
- Invalidate legacy lowercase browser sessions instead of migrating; verify restoration and token synchronization.
- Keep node:test/tsx, isolated HTTP mocks, explicit test-only URL, reproducible test command. Choose minimal implementation after inspecting current tooling.
- Agent approval boundaries in AGENTS.md are proposed operating defaults; user can explicitly revise them.

## Responder evidence storage and review - 3 December 2026

- Store document metadata and review history in the existing PostgreSQL database. Neon remains the database host until a separate AWS migration is approved. Store file bytes in a private S3-compatible bucket through the Go backend.
- Use AWS SDK for Go v2 and its standard credential chain. An optional HTTPS endpoint supports S3-compatible providers. Future AWS hosting can use the runtime's IAM role. The database connection and object storage credentials are independent.
- Verification officers must have the current backend `admin` role and appear on an explicit account ID allowlist. An officer cannot download or review their own evidence. Browser platform-admin role mapping remains separate.
- Evidence approval affects the document only. Profile verification, suspension and reinstatement remain separate audited decisions.

## Initial dispatch offer creation - approved 9 December 2026

- **Concurrency and expiry.** Allow one pending offer per emergency and one per responder. PostgreSQL enforces both limits with partial unique indexes. The database sets creation and expiration from the same timestamp, 30 seconds apart. A successful replacement records relevant stale offers as expired in the same transaction. Rejected replacements roll back intermediate changes.
- **Internal operation.** The caller supplies the selected emergency ID, responder ID and a stable UUID for the offer. A retry with the same three IDs returns the existing offer and its current effective status. The UUID cannot be reused for another pairing. A retry of an expired offer retains the original deadline. A replacement uses a new UUID.
- **Eligibility and lock order.** Offer creation locks the emergency before the responder profile and reuses the availability evidence predicate. It requires DISPATCHING, no active assignment for the emergency, and a responder with the backend responder role, verified and online status, current mandatory evidence, and no active journey. Patient cancellation uses the emergency lock and closes any pending offer atomically with the state transition and history. Future assignment writers must use the same lock order and recheck current eligibility and expiry before assignment.
- **Scope.** Migration `20261209120000_add_dispatch_offers.sql` adds offer storage. Creation is an internal repository operation. Geographic eligibility and candidate selection belong to the future operational caller. Delivery, automatic expiry processing, retry scheduling, escalation, offer acceptance and assignment remain separate work. Apply the migration before running a backend version that closes offers during cancellation. The Goose down migration drops the offer table and would lose offer history.
