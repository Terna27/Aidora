# AIDORA — Backend development tracker

Last updated: 25 November 2026

## Baseline and maintenance

Reference: AIDORA Pre-deployment Backend Implementation Summary (historical report in project conversation), reported MVP commit `644fdb6`. Historical claims have not been independently audited at that commit. Preserve the baseline and append dated changes rather than rewriting historical status. Update implementation and verification status separately after each milestone. Record supporting commits, tests and outstanding blockers. Do not treat a passing package test as proof of live integration.

| Feature | Baseline implementation | Current verification / next action |
|---|---|---|
| Core API, routing, middleware, response envelope | Implemented | Render health passed; continue endpoint testing |
| Database schema and migrations | Nine migrations defined | All nine applied; 21 tables verified in Neon |
| User registration and patient role | Implemented | User and role observed in Neon; HTTP response not captured |
| Patient profile initialization | Missing from inspected registration path | Revisit contract and dependencies; do not backfill yet |
| Password hashing, JWT, sessions, refresh rotation, logout | Implemented | Historical tests reported; live login pending |
| Email/phone verification | Implemented per baseline report | Email request and confirmation live tests pending; SMS disabled |
| Password recovery | Implemented per baseline report | Live delivery and recovery pending |
| SMTP and Africa's Talking adapters | Implemented | Brevo configured; live delivery unverified |
| Independent delivery channels | Added during deployment | Email-only configuration; verify live behavior |
| Frontend verification request/confirmation | Outside backend baseline | Inspect frontend; implementation status unknown |
| Authentication rate limiting | Implemented per baseline report | Live behavior not yet verified |
| Emergency creation, idempotency, state machine | Implemented | Authenticated frontend SOS pending |
| Patient cancellation | Implemented per baseline report | Live and full database verification pending |
| Patient/responder tracking and snapshot | Core implemented per baseline report | Live integration pending |
| Responder application | Foundation implemented | Integration and responder-specific tests pending |
| Responder verification, documents, availability | Partial/schema foundation | Deferred |
| Healthcare facilities | Schema foundation | Discovery and selection APIs deferred |
| Automated dispatch and offer lifecycle | Deferred | Pending |
| Complete journey orchestration | Deferred | Pending |
| WebSocket, reconnect, push and device tokens | Deferred | Pending |
| Production readiness | Unverified | Monitoring, security, backups, load tests pending |

## Current work item: AUTH-VERIFY-01

Status: blocked at SMTP authentication. User and patient role exist; patient profile absent. Direct verification request returned HTTP 500 and challenge count increased from zero to one. Render reported SMTP authentication failed; Brevo showed no transactional logs. Registration intentionally does not initiate verification. Earlier missing-users-table error was addressed by migrations. Underlying SMTP authentication cause remains unknown.

Next: commit and deploy the locally tested sanitized SMTP diagnostics, verify deployed revision, then issue one direct POST to `/api/v1/auth/verify/email/request` for the registered test account; capture HTTP status, sanitized response, Render logs, challenge count and inbox/Brevo outcome. Inspect frontend request and confirmation integration if direct delivery works. Do not bypass verification or manually change verification timestamps. Keep SMS disabled; reassess costs and emergency-access friction before changing policy.

## Deployment change log

- `11f4c34`: independent email/SMS delivery support.
- `f826424`: frontend API integration configuration.
- `2a63650`: database state and migration documentation, pushed.
- `ae3d114`: backend environment ignore rules, pushed.
- Render database URL updated and confirmed by user; exact deployed revision not independently verified.

## Revisit queue

- Patient profile lifecycle and existing patient records.
- Phone-only registration compatibility with email-only delivery.
- PostGIS initialization automation.
- Effective Git ignore rules and remaining untracked files.
- Verification friction and emergency access policy.

## Checkpoint — 25 November 2026 (Steps 291–321)

- AUTH-04: verification challenge persistence verified.
- AUTH-05: live delivery blocked at SMTP authentication; TCP and STARTTLS succeeded assuming deployed code matches inspected sender and configured port 2525.
- AUTH-11: sanitized SMTP status, timeout and EOF diagnostics implemented locally; notification tests and full reported Go test run passed; git diff --check clean. Commit and deployment pending.
- AUTH-12: revisit challenge lifecycle following failed delivery.
- QA-01: investigate absence of internal/config and internal/emergency from latest test output; no conclusion about removal. Five packages passed, three had no test files. Timeout diagnostic branch lacks an explicit regression test in submitted diff.
- Keep SMTP credentials, port and TLS unchanged for next diagnostic request. No paid upgrade or verification bypass.

## Checkpoint — 3 December 2026 (through step 410)
This supersedes older current-status entries above without erasing history. Evidence is user-reported execution and prior inspected source; repository audit pending.

| ID | Status | Evidence / next action |
|---|---|---|
| AUTH-05/07 | Verified | Corrected Brevo SMTP login; inbox delivery, confirmation and Neon email_verified_at observed |
| AUTH-09/D/F | Verified in part | Frontend login, active session and initial 30-day lifetime observed; independent token/current-user validation pending |
| AUTH-10 | Pending live verification | Rotation, sliding renewal, reuse and logout |
| AUTH-11 | Locally tested | Diagnostic commit/deploy unconfirmed |
| FE-01A/B/E/H | Root cause confirmed; unit tests pass | Lowercase/uppercase mismatch; 15 mapper tests passed |
| FE-01D/F/G | Pending validation | Type separation, session restoration, API token synchronization |
| FE-02/03 | Pending | Verification UI, refresh workflow |
| FE-04/05/06 | Pending | Recovery and other portal integration |
| QA-02 | Passed | 15/15 mapper tests |
| QA-03/04 | Pending | Auth service tests and Node type checking |
| QA-05 | Runtime blocker resolved | All files execute with isolated URL; reproducible config pending |
| QA-06 | Failing | 55 total, 36 pass, 19 fail; auth 11 and patient 8 failures |
| QA-07/08/09/10 | Pending | Build, HTTP mocks, authenticated fixtures, reproducible isolation |
| SOS-02 | Pending | Authenticated frontend SOS, controlled staging only |
| SOS-03/04 | Pending frontend integration | Cancellation and journey; backend implementation separately verify |

Keep prior revisit queue and QA-01. Next: sprint 001. Do not claim unimplemented portal workflows are complete because mocks pass.

## Sprint 001 checkpoint - 3 December 2026

Branch: `feature/patient-sos-integration` at `cda1173`, with local changes. Baseline with the network-denying preload: 55 web tests, 36 passed and 19 failed (11 auth, eight patient).

| Work item | Implementation | Verification |
|---|---|---|
| FE-01 / QA-02/03/08 | Patient and responder are the supported portal roles. Login validates token and user fields before saving the session. Denied sessions are revoked on a best-effort basis using their issued token. Logout clears local state immediately. | All 15 mapper tests pass. Mocked service tests cover role selection, rejected login and revocation, invalid or expired restored sessions, restored bearer usage, logout and HTTP errors. Server-rendered guard tests check access to patient content. Browser navigation and live revocation remain unverified. |
| QA-04/05/06/07/09/10 | Web test script sets a reserved test URL and blocks unmatched fetch. Auth and patient fixtures validate URL, HTTP method, headers and JSON, and restore test state. | 56 passed, zero failed or skipped. TypeScript includes all six test files and the fixture module. Production build passed with the reserved URL. Dispatcher, facility and responder fixture suites add no backend integration evidence. |
| SOS-02 | Patient role required locally. Concurrent submission is blocked while confirmation is pending. Pending request body and key are retained for replay. Confirmed records are scoped to the patient. | Mocked GPS/manual HTTP, validation, duplicate prevention, replay, conflict and malformed-response checks pass. Live SOS and recovery from an unresolved or expired key remain unverified. |

### Deferred requirements and verification

- **Patient registration UI (FE-02/QA-03)**. Password confirmation and terms agreement are handled in the registration screen. Browser coverage for those checks, full name and phone validation, and matching the approved email-only onboarding flow is pending. Verify patient registration followed by verification and login as separate steps.
- **Portal onboarding and authorization (FE-04/05/06)**. Recovery UI, responder application and pending verification, hospital license and pending approval, staff invitation validity/expiry and organization binding, dispatcher token validity and region/organization binding, and hospital/dispatcher/admin portal login need backend-connected coverage. Admin-to-platform role mapping requires an approved authorization contract. The local responder availability test still covers pending and suspended users.
- **Session lifecycle (AUTH-09/10, FE-03)**. Verify browser login/reload/denied navigation/logout, authoritative current-user lookup, refresh rotation and reuse handling. A failed revocation response can leave the backend session active until expiry or revocation. The frontend currently clears local state in that case.
- **Patient profile**. Source clinical data, gestational age, blood group and emergency contacts from a persistent backend profile. The registration/profile lifecycle and contact persistence stay open. Tests cover only authenticated identity and local contact edits.
- **SOS-03/04**. Connect preboarding cancellation and postboarding refusal, and verify both against the backend. Connect authoritative status, responder assignment, tracked journey through completion, active-case clearing and history. Current tests verify that disconnected cancellation and journey methods cannot change confirmed state.
- **Staging and database verification**. The Sprint 001 suite uses HTTP mocks. An authorized staging test or a disposable backend environment is still required for live current-user, logout and controlled SOS validation. Backend and database tests were outside this frontend change.

## Local browser and backend authentication checkpoint - 3 December 2026

Ran the real React app in headless Microsoft Edge against the Go router, auth service and PostgreSQL 18.7 auth repositories. The database was a fresh loopback-only cluster. Its auth schema used the unchanged up SQL from migrations `20261111024911`, `20261111031933`, `20261113113507` and `20261113235712`. The test server used ephemeral signing keys and injected an in-memory email sender. It submitted the captured code through the real verification handler. No verification timestamps were set directly and no external delivery was used.

| Work item | Implementation | Observed verification |
|---|---|---|
| FE-01 and AUTH-09 | Existing login, role guard and restoration code exercised without production changes | Anonymous `/patient` redirected to `/login`. Verified patient login opened `/patient`, reload preserved the route, and direct `/admin` navigation went to `/unauthorized`. Anonymous `GET /auth/me` returned 401. An authenticated call returned 200 with the same account and patient role. |
| AUTH-05/07 | Backend request and confirm exercised with an in-memory mailbox | Registration returned 201. Login before verification returned 401, verification request returned 202, and confirmation returned 200. This verifies the application path with injected delivery. SMTP and browser verification UI were outside this run. |
| AUTH-10 | Browser sign-out and backend logout exercised without changing session policy | Logout returned 200, cleared browser session storage, and restored the protected-route redirect to login. Reuse of the logged-out refresh token returned 401. The previously issued access JWT still returned 200 from `/auth/me` immediately after logout. Access JWTs have a 15-minute lifetime and verification does not consult refresh-session state. Immediate access-token invalidation would require an approved policy and implementation change. Refresh rotation and reuse detection across an active token family remain pending. |
| SOS-02/03/04 | Emergency schema and workflows outside this run | No installed PostgreSQL version included PostGIS. An isolated PostGIS environment with the full migration set is needed before a controlled end-to-end emergency check. No emergency request was sent. |

The temporary browser harness and database were in Git-ignored workspace locations. The harness exited successfully and the disposable PostgreSQL server stopped. No deployed backend, external notification provider, or production data was used.

## Local SOS contract simulation - 3 December 2026

Neon provides PostGIS for the deployed environment. For this local simulation, the web suite used controlled HTTP responses and the Go suites exercised the router and handlers with test doubles. No database connection was configured for these tests. The simulation checked manual and GPS payloads, authentication and identity forwarding, duplicate and replay behavior, malformed confirmations, and cancellation response handling. It did not verify PostGIS geography storage, spatial constraints, indexes, or the persistence of an SOS and its state history.

- From `apps/web`, `npm.cmd test` passed all 56 tests, including nine patient-service tests.
- From `apps/backend`, with `TEST_DATABASE_URL` cleared, `go test -v -count=1 ./internal/emergency ./internal/location ./internal/httpapi` passed 29 top-level tests. Twenty database integration tests skipped. No tests failed.

No Neon connection, deployed API call, migration change, or actual emergency request was made. Full repository verification still needs an isolated PostGIS database with the full migration set. The upstream Windows ZIP packages can be evaluated for a workspace-only installation alongside a copied PostgreSQL distribution. https://www.postgis.net/documentation/getting_started/install_windows/released_versions/

## Web email verification and recovery integration - 3 December 2026

| Work item | Implementation | Verification |
|---|---|---|
| FE-02 | Patient registration continues to `/verify-email`. The verification screen is also available from sign-in and uses `POST /auth/verify/email/request` and `POST /auth/verify/email/confirm`. The patient registration form asks for an email to support the existing email-only delivery configuration. Confirmation requires `verified: true` and leads to sign-in. | Isolated tests check request bodies, generic acceptance, rate limiting and positive confirmation. Browser submission and live email delivery remain unverified for the new screen. |
| FE-04 | Existing recovery screens use `POST /auth/password/forgot` and `POST /auth/password/reset` with the email channel. The reset form accepts the registered email, six-digit code and new password. Success requires `passwordReset: true`. | Isolated tests check request and reset payloads, generic acceptance and positive acknowledgment. Browser submission and live recovery remain unverified. |

From `apps/web`, `npm.cmd test` passed 59 tests with zero failures or skips, including three new auth tests. `npm.cmd run typecheck` passed with test sources included. `npm.cmd run build -- --outDir dist/auth-integration-build` passed using a reserved test API URL. `git diff --check` passed. No backend or migration changes were made. Backend tests were outside this frontend change. The next supported integration is refresh and authenticated session reconciliation, followed by patient cancellation and tracking against an isolated PostGIS backend.

## FE-03 web session refresh and current-user reconciliation - 3 December 2026

| Work item | Implementation | Verification |
|---|---|---|
| Restored session | Hold protected content and the shared API bearer until the browser session is reconciled with `GET /auth/me`. If its stored bearer has expired but the refresh token remains usable, rotate first. Require the current user ID to match and the selected role to remain assigned by the backend. | Headless Edge against the local Go auth router and disposable PostgreSQL auth schema logged in as a verified synthetic patient. After the harness moved the stored expiry into the past and reloaded, the browser received 200 from `/auth/refresh` and `/auth/me`, stored a different refresh token, and restored `/patient`. Rejected restoration and removed roles were covered by isolated tests. |
| Active session renewal | Schedule renewal 30 seconds before bearer expiry when the refresh token is usable. Recheck timing when the browser returns to the foreground. Concurrent work for the current tab session shares one refresh request. The API client sends no cached bearer on the refresh call. | Mocked tests verified a single rotation for concurrent calls, the persisted token pair, the updated bearer, and sign-out on an unsuccessful or ambiguous refresh. |
| Logout and failure | Clear locally immediately. A rotated pair arriving after logout is revoked on a best-effort basis without restoring local state. Failed refreshes require a new sign-in because a transport failure can leave the old token already rotated. Business requests are never replayed by refresh handling. | Mocked logout-during-refresh test passed. The local browser received logout 200 and refresh with the signed-out token returned 401. A previously issued access JWT remained valid immediately after logout, consistent with the prior backend checkpoint. |

From `apps/web`, `npm.cmd test` passed 66 tests with zero failures or skips, including seven new FE-03 cases and the updated restoration case. `npm.cmd run typecheck` passed, including test sources. `npm.cmd run build -- --outDir dist/session-refresh-build` passed with a synthetic API URL. `git diff --check` passed. No backend code, migrations, deployed services, or emergency workflows were changed. The browser check covered expired-session startup. Timer behavior in a suspended browser tab and rotation across separately cloned tabs were not verified. Staging session lifecycle verification remains pending.

## Patient cancellation and location tracking - 3 December 2026

| Work item | Implementation | Verification |
|---|---|---|
| SOS-03 patient cancellation | The dashboard posts an optional reason to `POST /emergencies/{id}/cancel` for the selected active case. Duplicate clicks are blocked while the outcome is pending. A matching case ID, `CANCELLED` state, and valid backend timestamp are required to clear the active record. The UI keeps the active case on rejection or uncertain outcome. The latest confirmed cancellation can be restored from the tab cache, and in-memory cancellation history is scoped to the patient. | Isolated tests covered success and reload, another account, known post-boarding rejection, backend state conflict, a stale ID, concurrent cancellation, malformed confirmations and network failure. |
| SOS-04 patient location tracking | The dashboard reads `GET /emergencies/{id}/locations` for the known active case every 15 seconds while the tab is visible. It displays validated positions and backend receipt times, labels last retrieved positions when updates fail, and discards responses if the account or case changed. The journey banner shows the last confirmed emergency state. | Isolated tests covered authenticated empty and populated snapshots, malformed or foreign positions, access rejection and a response arriving after cancellation. A rendered dashboard check verified the tracking panel and cancellation control are present for a confirmed case. |

The existing snapshot contract supplies positions, with no emergency state, assignment, ETA or history fields. Cross-device active-case discovery, authoritative lifecycle and history reads, and GPS publishing remain deferred. A lost cancellation acknowledgment cannot be resolved by the location snapshot. End-to-end verification still needs an isolated PostGIS backend with the full migrations. No actual emergency or deployed API request was sent.

From `apps/web`, `npm.cmd test` passed 74 tests with zero failures or skips, including 17 patient cases. `npm.cmd run typecheck` passed with tests included. `npm.cmd run build -- --outDir dist/patient-tracking-build` passed with a synthetic API URL. `git diff --check` passed. No backend or migration files were changed and backend tests were outside this frontend change.

## Responder application integration - 3 December 2026

The web app now exposes a patient-only `/responder/apply` route from registration and the patient portal. The form posts one or more responder types and an optional service description to `POST /responders/applications`. The three form options match the seeded backend type codes. The UI requires a matching user ID and types, a valid creation timestamp, and backend `pending` verification and `offline` availability before confirming submission. The browser's active role stays patient.

- **Automated verification.** `npm.cmd test` passed 78 tests with zero failures or skips, including four new responder application tests. These cover local role and input checks, authenticated payloads, duplicate conflicts, malformed or unsafe acknowledgments, and form rendering.
- **Local backend verification.** Headless Edge submitted a synthetic application to the local Go router against a disposable PostgreSQL database. Five unchanged auth and responder migrations initialized the schema. The API returned 201, the screen showed pending/offline, and `/auth/me` showed the backend had retained the patient role and added the responder role. The active role stayed patient and direct navigation to the responder operations portal redirected to unauthorized. The test used injected email delivery for synthetic account verification.
- **Build and repository verification.** `npm.cmd run typecheck` passed with test sources included. `npm.cmd run build -- --outDir dist/responder-application-build` passed with a synthetic API URL. `git diff --check` passed. Backend and migration files were unchanged. No deployed services or actual emergency workflows were used.

Responder document submission, review, status retrieval, and availability still need backend contracts before they can be connected. The existing responder operations fixture suite provides no evidence for dispatch integration.

## Responder status and availability - 3 December 2026

- **Status lookup implemented.** Authenticated `GET /responders/me` is scoped to the bearer identity and requires the backend responder role. It returns the profile's verification and availability plus active evidence requirements and their latest document status. It exposes no object keys or document contents.
- **Availability implemented.** `GET/POST /responder/availability` uses the existing API contract. The POST path locks the responder profile, requires backend `verified` status, active responder types and current approved mandatory evidence for ONLINE, and rejects ONLINE during an active journey. OFFLINE updates the status without changing journeys. Update times are server-generated. Future assignment and review writers must coordinate with the availability lock and independently enforce eligibility when dispatching.
- **Web integration.** The application route loads current status before offering actions. The responder portal entry now leads to this screen so the existing fixture dashboard cannot present a local availability change as an operational result.
- **Verification.** `go test -count=1 ./...` passed with `TEST_DATABASE_URL` cleared, so database integration tests skipped. Handler tests cover authenticated ownership, invalid request bodies and the verification and active-journey refusal responses. The browser smoke test against a fresh local Go and PostgreSQL auth/responder schema verified the actual status endpoint, including pending/offline and missing evidence after reload. Full PostGIS-backed availability transition and active-journey checks remain unverified.
- **Web checks.** 80 tests passed with no failures or skips. TypeScript and `npm.cmd run build -- --outDir dist/responder-management-build` passed with a synthetic API URL. `git diff --check` passed. No migrations, live services, deployments or actual emergency requests were involved.
- **Document submission and review pending.** Private object storage and specifically designated verification officers were selected. The storage provider and officer designation mechanism still require confirmation before wiring upload, controlled retrieval and review decisions.

## Private responder evidence submission and review - 3 December 2026

| Contract | Behavior |
|---|---|
| `POST /responders/documents` | Authenticated owner sends multipart fields `responderType`, `requirementCode`, `file`, and an optional RFC3339 `expiresAt` when the requirement permits omission. The server checks scope and expiry, detects PDF/JPEG/PNG bytes, caps file size at 8 MiB, and records a pending requirement after the private object write. The UI requires the matching pending acknowledgment and reloads backend status. |
| `GET /admin/responder-documents` and `GET /admin/responders/{responderId}/evidence` | Designated verification officers can retrieve the oldest 100 pending records or the latest 100 evidence records for a responder. Responses omit object keys and file content. |
| `GET /admin/responder-documents/{documentId}/file` | A designated officer retrieves a private, non-cacheable attachment through the backend. Direct object URLs and browser storage credentials are unnecessary. |
| `POST /admin/responder-documents/{documentId}/review` | A designated officer can approve or reject a pending document. Rejection requires a reason. Expired evidence cannot be approved. The profile lock serializes document decisions with availability changes. The document update and review audit entry commit together. |

Server configuration uses `RESPONDER_EVIDENCE_BUCKET`, `AWS_REGION`, optional `RESPONDER_EVIDENCE_S3_ENDPOINT` for a compatible HTTPS path-style endpoint, and `RESPONDER_VERIFICATION_OFFICER_IDS` for comma-separated backend admin UUIDs. Use the AWS SDK credential chain and grant the application object permissions only under `responder-evidence/`. Configure public-access blocking, encryption at rest and the approved retention policy on the bucket. The deployed app does not enable evidence routes until a bucket is configured. Keep the existing Neon `DATABASE_URL`; this work does not require an AWS database migration.

Known rejected inserts attempt object cleanup. On an ambiguous storage or database error, an unreferenced private object can remain. Reconcile such objects with database metadata through a controlled maintenance process. File type detection is not malware scanning. Designated-officer review is API-only pending an approved officer sign-in and UI contract. Document approval does not mark a responder verified or online.

Verification used only synthetic evidence. `go test -v -count=1 ./...` with `TEST_DATABASE_URL` cleared recorded 84 top-level passes, zero failures, and 59 database skips. The AWS adapter signed PUT, GET and DELETE calls to a loopback TLS test double. `TestEvidenceRepositoryLifecycle` separately passed against a fresh local PostgreSQL database initialized with five unchanged auth and responder migrations, covering pending insertion, duplicate rejection, officer lookup, self-review denial and one committed audit entry. `npm.cmd test` passed 81 tests with no skips or failures. `npm.cmd run typecheck`, `npm.cmd run build -- --outDir dist/responder-evidence-build` with a synthetic API URL, and `git diff --check` passed. Hosted bucket, officer UI and deployed integration remain pending. No live storage or database was contacted.

## Disposable PostGIS SOS verification - 9 December 2026

- **Database setup.** Used a workspace-only copy of PostgreSQL 18.7 with PostGIS 3.7.0 and a dedicated, loopback-only database. Verified the upstream ZIP checksum and the server data directory. Applied all nine unchanged migrations with `goose -dir migrations postgres <local-test-connection> up`, reaching `20261115160700`. Stopped the cluster after verification.
- **Go verification.** `go test -count=1 -json ./...` ran offline with Go 1.27.3 and the disposable database. All 143 top-level tests passed, zero failed or skipped, and three packages had no test files. This includes 21 emergency, nine location, and six responder tests. The initial database name failed the evidence integration guard. The rerun used its required `aidora_*_test_*` naming pattern and the evidence lifecycle test passed.
- **Web-to-backend verification.** An ignored local harness used the real auth, emergency, location and responder router and captured a synthetic verification email in-process. The web auth service logged in and the web patient service successfully created a manual and a GPS SOS, read the patient location snapshot after a local API write, and cancelled both cases. PostgreSQL confirmed both cases were CANCELLED with CREATED, DISPATCHING and CANCELLED history entries. The repository suite covered idempotent retries, cancellation rules and location ownership. The smoke ran at the web service layer. Browser UI and responder availability transitions with active assignments still need dedicated checks.
- **Web checks.** From `apps/web`, `npm.cmd test` passed 81 tests with zero failures or skips after retrying outside the Windows sandbox to resolve the Node account lookup error. `npm.cmd run typecheck` and `npm.cmd run build -- --outDir dist/sos-postgis-check` passed with a synthetic API URL. No deployed services or real emergency requests were used.

## Browser SOS and responder availability verification - 9 December 2026

- **Browser SOS.** Headless Edge signed in to the built web app with a synthetic verified patient and used the loopback Go router and disposable PostgreSQL 18.7/PostGIS 3.7.0 database. The browser submitted one manual SOS and one GPS SOS with injected coordinates, rendered the successful empty location snapshots, and cancelled each case through the confirmation dialog. Browser network assertions observed two HTTP 202 creation responses, at least two HTTP 200 snapshot responses, and two HTTP 200 cancellation responses. A database query confirmed both records had CANCELLED as their current state and the expected CREATED, DISPATCHING and CANCELLED history. Position rendering with a live publisher remains outside this browser run.
- **Responder availability.** `go test -v -count=1 ./tmp/sos-smoke -run '^TestLocalAvailabilityWithAssignment$'` passed one focused repository test in an ignored local harness. Synthetic database fixtures verified that pending profiles and verified profiles with missing or expired mandatory evidence could not go online. A verified responder with current approved evidence went online. An active assignment blocked going online, allowed staying offline, and remained active after the offline request. Going online succeeded after the assignment ended. This run exercised persisted availability and assignment behavior through the repository. Dispatch creation and the responder portal were outside this check.
- **Build and isolation.** `npm.cmd run build -- --outDir dist/sos-browser-check` passed with the loopback API URL, including the build's TypeScript check. Browser automation retries corrected the loopback rule and SOS button selector in the ignored harness. `git diff --check` passed. The cluster stopped after verification. No deployed services, real emergency requests, application source changes or migration changes were involved.

## Responder portal availability verification - 9 December 2026

- **Local browser and API.** An ignored headless Edge smoke harness registered a synthetic account through the Go API, confirmed email through an injected mailbox, submitted a responder application, and signed in through the browser with a responder-only fixture. The guarded responder route opened the availability screen. The pending profile showed offline and offered no online action. The harness staged verification, evidence and assignment state only in the disposable PostgreSQL/PostGIS database.
- **Confirmed operations.** The portal displayed the required-evidence refusal (HTTP 403). After current approved evidence was staged, going online returned HTTP 200 and remained online after reload. Going offline with an active assignment returned HTTP 200 and preserved the assignment. A subsequent online request displayed the active-journey refusal (HTTP 409) and left the database offline. After the fixture assignment ended, going online and then offline both returned HTTP 200. The harness checked the displayed status and persisted availability and ended offline.
- **Checks and scope.** `node ../web/tmp/sos-smoke/responder.mjs` from `apps/backend` passed one browser smoke with six availability requests. From `apps/web`, `npm.cmd test` passed 81 tests with zero failures or skips, `npm.cmd run typecheck` passed, and `npm.cmd run build -- --outDir dist/sos-browser-check` passed with the loopback API URL. `git diff --check` passed. The local API, browser and database were stopped. Application and migration code were untouched. Dispatch offer creation and assignment remain separate milestones.

## Dispatch offer creation - scope and approval checkpoint

- **Repository baseline.** On `feature/patient-sos-integration` at `46801df`, emergency creation persists DISPATCHING with state history, responder availability checks verification and evidence, and the tracking schema has assignment records. The backend has no persisted dispatch offer model or offer creation route. Existing web dispatch fixtures do not exercise the backend.
- **Proposed first milestone.** Add an additive Goose migration for durable responder offers and a backend-only operation that receives a specified emergency and responder from its caller. No production caller is part of this milestone. Recheck the emergency state and the responder's role, verification, availability, current mandatory evidence, and active assignments inside the transaction. Coordinate with the existing emergency and responder profile locks, use a database-backed retry guarantee, and set the 30-second deadline from server time as specified in API Contracts sections 8.3 and 8.10. Verify with disposable PostGIS tests covering successful creation, rollback, competing requests, ineligible responders and cancellation. Record the concurrency contract before wiring an operational caller.
- **Approval needed before implementation.** This milestone requires a migration and a decision on offer concurrency. The narrow proposal is one pending offer per emergency and per responder, with expiry checked by the backend when creating a replacement. Candidate selection, geographic eligibility for production, retry scheduling, escalation, responder notifications, acceptance and assignment are separate milestones. Section 8.10 leaves sequential versus concurrent offers and related dispatch policy open.

## Dispatch offer persistence - implemented and locally verified 9 December 2026

- **Implementation.** The approved additive migration `20261209120000_add_dispatch_offers.sql` stores dispatch offers and enforces one pending offer per emergency and per responder. The internal responder repository checks eligibility under row locks, sets the 30-second database deadline, and uses the caller's stable offer UUID for retries. A successful replacement expires stale offers. Patient cancellation closes the offer in the same transaction as the emergency and its history. The architecture decisions record the approved lock order, retry semantics, and migration-first deployment order. API Contracts sections 2.7 and 8.10 now reflect the approved deadline and concurrency limits.
- **Verification.** PostgreSQL 18.7 with PostGIS 3.7.0 applied all ten migrations on a fresh disposable database using `goose -dir migrations postgres <local-test-connection> up`. `go build ./cmd/... ./internal/...` passed. `go test -count=10 ./internal/responder -run '^TestDispatchOfferRepository$'` passed all ten repetitions, covering eligibility, retries, both pending limits, rollback, expiry and cancellation races. `go test -count=5 ./internal/location -run '^TestPostgres'` passed after the location database fixture stopped generating email identities from the system clock. The final `go test -count=1 -json ./cmd/... ./internal/...` passed 144 top-level tests with zero failures and skips. The first broad run also discovered an ignored local smoke harness with a different database guard. The final command targets application packages. `git diff --check` passed.
- **Operational status.** No public create endpoint or operational dispatch caller is wired. Candidate selection, geographic eligibility, delivery, automatic expiry processing, escalation, offer acceptance and assignment remain pending. The disposable database was stopped. The new migration has been applied locally only.

## Active responder offer retrieval - implemented and locally verified 9 December 2026

- **Implementation.** `GET /api/v1/responder/offers/active` derives the responder ID from the bearer identity. A single read checks the current responder role, verification, online status, mandatory evidence and active assignments. Only an unexpired pending offer for that responder and a dispatching, unassigned emergency is eligible to appear. The response uses the Section 8.4 offers array, with at most one item, and `Cache-Control: no-store`. Only offer metadata and pickup address or coordinates are projected. The read does not mutate offer state. Section 6.4.1 now points to the canonical response rather than documenting a second shape.
- **Verification.** `go build ./cmd/... ./internal/...` passed. `go test -count=3 ./internal/responder -run '^TestDispatchOfferRepository$'` passed all three runs on disposable PostGIS. Database tests covered owner isolation, empty results, manual and GPS pickups, offline and expired-evidence refusals, active-journey refusal, and offer expiration and cancellation. `go test -count=1 -json ./cmd/... ./internal/...` passed 146 top-level tests with zero failures and skips, including HTTP routing and authentication. `git diff --check` passed.
- **Pending.** No schema changes. The local database was stopped. Operational offer generation, responder portal presentation, and offer responses remain separate milestones.

## Responder portal active offers - implemented and locally verified 9 December 2026

- **Implementation.** The verified online responder view polls `GET /api/v1/responder/offers/active` every five seconds while visible and checks again when the tab becomes visible. Requests do not overlap. The portal renders the supplied pickup address or coordinates and derives its informational countdown from the backend's absolute `expiresAt` timestamp. The UI removes the offer at that deadline without waiting for the next poll or writing offer state. Failed refreshes clear the displayed offer, and the panel is removed when the profile goes offline. The view binds the response to the signed-in account and discards results after unmount.
- **Verification.** `npm.cmd test` passed 84 tests with zero failures or skips. `npm.cmd run typecheck`, `npm.cmd run build -- --outDir dist/sos-browser-check` with the loopback API URL, and `git diff --check` passed. An ignored headless Edge smoke ran against the real local Go API and disposable PostGIS. It verified the empty state, polling a synthetic pending offer, pickup text, a countdown bounded by the server deadline, disappearance before the next poll, a later empty API read, and removal of the panel after going offline. The stored synthetic offer remained pending, confirming the countdown did not mutate it. The local services were stopped.
- **Pending.** The browser clock drives the informational display. The backend remains authoritative for eligibility and expiration. Operational offer creation, acceptance, decline and assignment remain separate work.

## Responder offer decline - migration approval checkpoint

- **Contract.** The next response milestone is `POST /api/v1/responder/offers/{offerId}/decline`. Use Section 8.6's response with `offerId`, `emergencyId`, `offerStatus` and `declinedAt`. Section 6.6 shows an older response shape and should link to the canonical section when the endpoint lands.
- **Schema gap.** The approved creation migration stores creation and expiry timestamps and offer status. Decline requires a server-recorded timestamp and optional reason. Add nullable `declined_at` and `decline_reason` columns in a new Goose migration. Preserve existing offer rows and keep the reason optional without enforcing the proposed reason codes as an enum.
- **Implementation proposal.** Authorize the authenticated recipient, use the established emergency-then-responder lock order, and atomically record a decline only while the offer is pending and unexpired. Return the persisted decline on a repeated request from the same owner. Preserve the responder's current availability, emergency state and assignments. Add a portal decline action that removes the offer on backend confirmation. Verify ownership, expiry, retries, cancellation races and portal behavior in the disposable environment.
- **Status.** Awaiting approval for this additive migration. Offer acceptance and assignment remain separate milestones.
