# Local frontend ownership and integration

## Source provenance and deployed comparison

The source was cloned from https://github.com/router-for-me/Cli-Proxy-API-Management-Center and checked out at tag **v1.22.2**, commit **f60c8ca683b118be5750ff102187cc6d8ad4605b**. Remote HEAD and release refs were inspected; the deployed System page embeds v1.22.2, so newer upstream HEAD was deliberately not used. The matching GitHub release HTML was retrieved into ignored `upstream-management.html` for comparison.

The existing `../static/management.html` was not modified. Its SHA-256 before and after work is:

`3c9e5afe1323aec92ba68adef3b1ccac3923be7912c0f07f3ef304740e25518f`

The upstream and deployed main compiled stylesheet are **byte-for-byte identical** (337,303 decoded characters; SHA-256 `998735e47db6f0dfb95fd6089fc2c0b531c49fafabfed055dd068ce2fa90938e`). This confirms the matching React/Vite source styling, rather than approximating the deployed theme.

The deployed main JavaScript has four additive changes versus the release:

- CommandCode and OpenCode badge colors.
- Provider aliases for `command-code`, `openai-compatible-commandcode`, `opencode`, and `openai-compatible-opencode-free`.
- CommandCode/OpenCode OAuth provider presets.
- Auth-file icons pointing at `/assets/provider-logo/*.svg`.

Those changes are restored in source constants and locally imported SVG assets. The SVGs were copied read-only from the existing static logos. The compiled scripts differ by 461 characters; deployed script SHA-256 is `adf5e03b687396f819c1b45f366dfd246e373b0e952fb3605452c18628ad4a45`, upstream is `870c37511bf69dc08ed10af3efef334e9285a1c393bd42df5094a8887592c792`.

The deployed HTML also appends an Authentik gate/bootstrap and a provider-branding DOM observer. The Authentik bootstrap is isolated in `src/services/legacyPanel.ts` and mounted **only when local mode is not positively detected**. Its existing handoff/storage/logout behavior is preserved as legacy compatibility, not used for local authentication. The provider DOM observer is not carried forward: source-level auth-file branding replaces its avatar hacks. Its provider-card logo insertion and custom “Refresh models” controls are now React-owned on matching OpenAI-compatible resource rows. Matching retains the deployed CommandCode/OpenCode name expressions and rejects ambiguous names. Refresh posts the same canonical `{ name: 'commandcode' | 'opencode-free' }` payload to `/v0/management/openai-compatibility/refresh-models`, shows loading/success/retry states, and restores the label after 1.6 seconds. It uses the shared management client so local mode sends cookies and CSRF without bearer credentials. No auth-file refresh controls or global DOM observer are introduced. Original React styles, themes, language controls, administrator navigation, and page transitions remain intact. New pages use shared Card/Input/Button components and a small responsive SCSS module.

## Local API contract

Local mode is selected exclusively by `GET /auth/status` returning `{ "enabled": true, "mode": "local" }`. Disabled, unavailable, or older-backend responses retain legacy behavior. App initialization waits for detection before restoring sessions or mounting routes.

Local requests are same-origin, with `credentials: include`, no bearer/management-key headers, and no persisted session token. Management Axios requests use cookies too; every mutation gets `X-CSRF-Token` from `GET /auth/csrf` (`csrf_token`, or `token`). Session restoration uses `GET /auth/me` with `{ user: { id, email, name, role, must_change_password } }`. Old management credentials are cleared when entering local mode.

- `POST /auth/login`: `{ email, password }`.
- `POST /auth/logout`: CSRF protected; clear frontend state only after success.
- `PATCH /auth/profile`: `{ display_name, email }`.
- `POST /auth/password`: `{ current_password, new_password }`; successful response logs the frontend out because the current backend revokes sessions.
- `GET /auth/sessions`: `{ sessions: [{ id, current, ...optional timestamps/user_agent }] }`.
- `DELETE /auth/sessions/:id`: revoke selected/current session.
- `POST /auth/sessions/revoke-others`: confirmed revocation of other sessions followed by list refresh; preserves the current frontend session.
- `GET /v0/management/users?query=&offset=&limit=20`: `{ users: [...], total }`; server-side email/name search and 20-user pages. Accepts backend `display_name` and frontend `name`; stale list responses are ignored.
- `POST /v0/management/users`: `{ email, display_name, role, password }`; backend generates its internal username.
- `PATCH /v0/management/users/:id`: `{ role, disabled, email, name }`; email and display name remain editable.
- `POST /v0/management/users/:id/password`: `{ temporary_password }`.
- `DELETE /v0/management/users/:id/sessions`: revoke all account sessions.

Regular users and users with `must_change_password` can access only `/account`; direct original/admin routes redirect there. Background config/auth-file/plugin fetches are also suppressed. Administrators retain original routes and get `/account` and `/users`. Backend authorization must enforce these rules independently. Admin editing supports identity updates, roles, disabling, password resets, and session revocation. It offers explicit disabling rather than destructive account deletion.

## Backend coordination

An initial concurrent backend snapshot used username-only login and rejected email-shaped usernames. A later read of `../src/internal/api/handlers/management/local_accounts.go` and `../src/internal/systemaccounts/service.go` confirmed this was resolved: login now accepts `{ email, password }`, account creation accepts email and generates an internal username, and sessions have real listing/revocation. The frontend creation payload omits username accordingly. No backend files were edited by this frontend work.

Profile, password, session listing/revocation, roles, disabling, password reset, and user-session revocation are aligned to the backend source visible at final handoff. Admin identity edits and query/offset/limit pagination use the approved HTTP contract; the HTTP owner is implementing the paginated response. The UI intentionally offers explicit disabling, not destructive deletion. The actual live database/session behavior has not been exercised.

## Development and verification

Node was not executable from PATH and `/www/server/nodejs` contained only vhost directories. An architecture-correct Node 22.22.0 runtime and Bun were installed under ignored `.tools/` only. Dependencies are local to `node_modules`; npm reproducibility uses `package-lock.json`. The original upstream `bun.lock` remains a historical baseline, not the lockfile for newly added browser tooling.

From this folder:

- `PATH="$PWD/.tools/bin:$PATH" npm ci`
- `PATH="$PWD/.tools/bin:$PATH" npm run build`
- `PATH="$PWD/.tools/bin:$PATH" npm run lint`
- `.tools/bun-linux-aarch64/bun test tests/*.test.ts`
- `PATH="$PWD/.tools/bin:$PATH" PLAYWRIGHT_BROWSERS_PATH="$PWD/.tools/playwright" LD_LIBRARY_PATH="$PWD/.tools/libs/usr/lib/aarch64-linux-gnu" npx playwright test`

The build generates **`dist/index.html`** and copies it byte-for-byte to **`dist/management.html`** for the backend serving convention; neither is the deployed static file. No deployment, proxy, server configuration, or service restart is included.

Verification after approved follow-up: TypeScript and production build passed; all 423 unit tests passed (62 files, 1,364 assertions), including deployed branding matching; full ESLint passed. All five Chromium mocked browser tests passed (46.2 seconds): local user/admin login, route isolation, no bearer headers, CSRF, user creation, disabled-mode Authentik gate, editable user identity, server query/pagination, provider logos, and refresh-model failure/retry/success payloads. An initial run hit cold-start contention and a newly ambiguous submit selector; the selector was scoped to Save and the complete rerun passed. Browser binaries and extracted missing shared libraries are kept in `.tools/`; no system packages were installed. Screenshots are saved in ignored `test-results/user.png`, `test-results/admin.png`, and `test-results/provider-branding.png`. These use mocked endpoints and do not prove live backend compatibility. Final findings follow-up added login password visibility with accessible pressed state, confirmed revoke-other-sessions, responsive header name/email/role, and bottom-aligned search controls. Full lint/build and 423 unit tests passed again; all five mocked Chromium tests passed in 32.8 seconds, including show/hide password, confirmation cancellation/acceptance, CSRF-protected revoke-others, retained header identity, and search-button height. The first cold-start browser run timed out waiting for the login input; a 60-second test allowance and full rerun passed. `dist/index.html` and `dist/management.html` were compared byte-for-byte and share SHA-256 `f573804a7cc7b7f136fbd41135927c0887dc59f45c280e1c3fe9c9802be31330`. These final controls have mocked frontend coverage; live endpoint acceptance is owned by the parent integration run.

Dependency audit reports four high-severity findings in the retrieved baseline dependency chain: axios, braces, micromatch, and vite-plugin-singlefile. These were not force-upgraded across upstream constraints; review/fix them before production promotion. Vite emits an existing future native-config warning for `__dirname`.

## Remaining acceptance work

1. Reconfirm the final backend contract after the concurrent backend agent completes its work; source-level email contract now matches.
2. Test real cookies, CSRF/origin checks, failed login/rate limiting, forced password change, final-admin protections, password reset, session expiry/revocation, and legacy Authentik flows against a non-production backend.
3. Validate the HTTP owner's paginated users response and the existing refresh-model endpoint with real integration; mocked tests cannot establish upstream model-provider behavior.
4. Review upstream dependency audit findings and choose/pin approved dependency versions.
5. Promote the separately built artifact only with explicit deployment approval; existing static panel remains untouched.
