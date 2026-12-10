# AIDORA — project handover

Checkpoint: 3 December 2026, after step 410. This is a conversation-derived handover, not a fresh repository audit.

## Context
Maternal emergency transport for Nigeria. Repository github.com/Terna27/Aidora; expected current branch feature/patient-sos-integration. Local Windows repository root is the folder opened in VS Code. Backend apps/backend (Go, chi, pgx, PostgreSQL/PostGIS, Goose); web apps/web (React, TypeScript, Vite, tsx/node:test). Render staging API https://aidora-emergency-service.onrender.com/api/v1; Neon production-named branch is used for prelaunch testing, not a safe disposable test database. See existing database-state-and-migrations.md. Do not access live services during routine tests.

## Backend baseline and evidence
Historical MVP report references 644fdb6, not independently audited here. Auth registration, login, current user, logout, JWT and refresh rotation implemented per prior source/reports. Emergency creation, idempotency, state history, cancellation and tracking foundations reported implemented; verify exact router contracts. Responder application foundation exists; verification/availability, facility discovery, dispatch offers, complete journey and real-time delivery remain incomplete or unverified. Nine migrations applied, 21 tables verified on Neon Nov 24. Render health, CORS, patient registration and role persistence verified. Patient profile not automatically created in inspected registration path; revisit rather than backfill blindly.

Email-only Brevo delivery: corrected SMTP login configuration; inbox delivery, confirmation and DB verification timestamp verified. SMS disabled. Sanitized SMTP diagnostic change locally tested; commit/deploy unconfirmed. Live frontend login succeeded; active DB session and initial 30-day expiry verified. Independent /auth/me, rotation/reuse/logout live tests pending. Mandatory verification and emergency-access friction require later policy review.

## Current frontend work
Root cause: backend lowercase patient role compared against uppercase PATIENT guard. Proposed/partially implemented centralized roleMapper, backend role type separation, target role validation and session restoration including API token. Verify actual diff. Supported mapping patient -> PATIENT, responder -> RESPONDER; no admin mapping. Patient-first default is provisional. Existing frontend registration verification UI and refresh workflow pending. Other portal registration/invitation and recovery service methods were stubs in inspected frontend; do not infer backend absence from stub messages.

Latest test evidence: role mapper 15/15 passed. Initial full suite failed imports because import.meta.env is undefined in Node. After temporary isolated API URL and environment compatibility correction, all test files executed: 55 tests, 36 pass, 19 fail (auth 11/13 failures, patient 8/8 failures). Dispatcher 9/9, facility 3/3, responder 7/7 pass existing tests, not proof of backend integration. Auth failures include unmocked fetch and unsupported portal stubs; patient failures include demo profile expectations, missing authenticated fixture and unconnected cancellation. Typecheck/build results not yet supplied. Do not restore simulated production behavior.

## Working tree cautions
Previously observed untracked backend README-INTEGRATION.md, aidora_provider_integration_patch.zip, root package-lock.json and a stray filename resembling tatus --short. Current status unknown; preserve them. Prior commits reported pushed: ae3d114 env protection, 2a63650 database docs, f826424 web API configuration, 11f4c34 independent delivery channels, 450b770 CORS. Verify actual Git history. Do not assume later changes committed.

## Next milestones
Sprint 001: auth stabilization, isolated test infrastructure, reconcile legacy tests, typecheck/build, session restoration and role guard validation. Then independently verify current-user API and controlled staging SOS with explicit approval; frontend verification and refresh, cancellation/tracking, responder/facility/dispatch and real-time workflows follow. No arbitrary completion percentages.
