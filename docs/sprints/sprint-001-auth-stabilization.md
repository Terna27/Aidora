# Sprint 001 — Authentication stabilization

## Objective
Complete frontend authentication correction and establish trustworthy isolated tests without expanding into unimplemented operational portals.

## Tasks
1. Inspect branch, status, diffs, existing docs, package scripts/configs, auth types/service/mapper/context/guards, API client, patient service, backend router/handlers and affected tests. Preserve user changes. Record baseline.
2. Validate role mapping, explicit role selection, unsupported role rejection, session restoration and API token synchronization. Add focused regression tests including malformed/expired stored sessions, login response validation, logout cleanup, unauthorized target and network failures. Review orphan session risk and report or fix within existing contract.
3. Make npm test reproducibly isolated without manual environment setup or production URL fallback. Mock HTTP with strict request/response expectations and reset state. No real network. Inspect and reconcile 19 legacy failures: replace outdated expectations with current contract tests where justified; preserve unmet requirements in tracker with explicit deferred status and rationale. Do not implement unrelated portals or pretend deferred tests pass.
4. Validate patient service authentication and SOS request/error contract against backend source with synthetic fixtures and mocked HTTP only. Preserve cancellation and journey safety; do not fabricate success.
5. Run npm test, npm run typecheck, npm run build, git diff --check; ensure test files themselves are type checked. Run relevant backend tests only if backend touched and isolated DB available; report skips. Check no secrets or accidental changes. Update tracker and sprint with exact results.

## Acceptance
15 role mapper tests remain passing; current-scope service tests pass; no unexplained failures; deferred coverage explicitly enumerated; no network calls to deployed backend; typecheck and build pass; session restoration/authorization covered by automated tests where feasible. Manual browser login/reload/logout and denied routes remain separate acceptance checks unless actually executed safely. No real SOS, no push/commit/deploy. Report diff, exact commands/counts, remaining blockers and recommended next step. Stop for approval.

## Execution record - 3 December 2026

Started on `feature/patient-sos-integration` at `cda1173`. The checkout already had changes to the API client, auth service and auth types, alongside untracked mapping tests, documentation and local artifacts. The network-denying baseline ran 55 tests with 36 passes and 19 failures. The failures came from missing HTTP fixtures, session assumptions that predated backend auth, and expected simulated behavior in portal registration, patient profiles, cancellation and journey progression.

Hardened login and local logout, checked rejected-session revocation against the authenticated logout contract, and tested the existing role mapper and route guard. Patient SOS tests now use authenticated synthetic sessions and authoritative response fixtures. The patient service associates confirmed records with their originating account and blocks concurrent submissions while awaiting a response.

| Validation | Evidence |
|---|---|
| `npm.cmd test` from `apps/web` | 56 executed, 56 passed, zero failed, zero cancelled, zero skipped. Includes 15 role-mapper, 13 auth-file, nine patient, nine dispatcher, three facility and seven responder tests. |
| `npm.cmd run typecheck` and `npm.cmd run typecheck -- --listFilesOnly` | Passed. All six test files and the HTTP fixture appeared in the compiler file list. |
| `npm.cmd run build` from `apps/web` | Passed with `VITE_API_BASE_URL=https://aidora.test.invalid/api/v1`. Vite 6.4.6 transformed 1,639 modules. The local build uses the synthetic endpoint. |
| `git diff --check`, `git diff --stat`, `git status --short` from repository root | Whitespace check passed. Diff and status reviewed. The diff stat covers tracked files. Status also includes the untracked sprint documents, fixtures and pre-existing artifacts. |

PowerShell required `npm.cmd` because execution policy blocked the `npm.ps1` wrapper. Tests and build needed approved local execution outside the Windows sandbox because tsx could not query account metadata and esbuild could not resolve the Vite config. The test preload remained active on the approved runs.

Mocked service contracts and the rendered guard check cover the sprint's automated acceptance. Manual browser login, reload, denied-route redirects and logout, real backend session lifecycle, and controlled SOS remain separate checks. Unmet legacy coverage is listed in the development tracker. Backend tests were skipped because the sprint changed no backend code and used no disposable database. There were no commits, pushes, deployments, or live emergency requests.

## Local follow-up - 3 December 2026

Headless Edge verified login, reload, denied-route redirects and sign-out using a disposable auth database and the real Go auth router with injected email delivery. Current-user lookup matched the signed-in patient, and logout revoked the refresh token. The previously issued access JWT remained valid immediately after logout. See the development tracker's local browser and backend authentication checkpoint for HTTP status evidence and remaining verification.
