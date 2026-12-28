# Security and deployment considerations

- Provision an empty database from a trusted network. Protect the one-time
  setup token and logs. Only the first admin can be inserted via `POST /setup`;
  a database guard prevents parallel creation. Setup is rate limited, uncached
  and closed once an account exists. See [installation](installation.md).
- Website preview is admin-only and sandboxed. Unsaved content is sent to
  the application for rendering, not stored as a draft or published. Never
  put patient information in website content. Host custom HTML on a separate
  origin; see [static hosting](hosting.md#static-site-from-a-folder).

- Sessions are signed cookies (user, session version, expiry, HMAC), checked
  against the database on every request. Logging out, changing the password or
  deactivating a user increments `session_version` and ends that user's sessions
  everywhere. Set `PHYSIOBASE_IDLE_TIMEOUT` (for example `30m` or `2h`) to enable
  a sliding inactivity timeout instead of the default 30-day session lifetime.
- Passwords require at least 10 characters (`minPasswordLen = 10`) and are
  checked against a context-specific weak-password blocklist plus a
  repeated-character guard (`checkPassword`).
- Four roles (`admin`, therapist `user`, `reception`, `editor`) are enforced
  server-side via route guards returning `404` on forbidden paths; verified by
  `roles_test.go` and `routes_matrix_test.go`.
- Per-patient access rights and locum mode (ASVS V8.2.2, § 203 StGB): switchable
  in `/admin/einstellungen` or pinned via `PHYSIOBASE_PATIENT_ACCESS=assigned`.
  When enabled, therapists only access assigned patients or patients covered by
  an active time-limited locum assignment (`/patient/{id}#zugriff`) or team
  substitution (`/admin/benutzer#vertretungen`). Denied access returns `404` and
  writes a `denied` entry to the append-only `audit_log`.
- Field-level separation (ASVS V8.2.3): `reception` and `editor` roles never
  receive clinical notes, clinical sections or clinical counts on `/patient/{id}`
  or `/api/patienten` and cannot overwrite clinical notes via POST.
- Optimistic locking (ASVS V2.3.4): `version` counters on `patients`, `befunde`,
  `prescriptions` and `summaries` prevent silent lost updates; stale saves
  return HTTP `409 Conflict`.
- Passkeys use WebAuthn via go-webauthn with discoverable credentials. Setup
  links are random, stored only as a hash, valid 24 hours and usable once.
- The second factor is TOTP (HMAC-SHA1, 6 digits, 30 s, ±30 s tolerance) with
  recovery codes stored only as SHA-256 hashes, each usable once. A passkey
  counts as the second factor on its own. Set `PHYSIOBASE_REQUIRE_MFA=1`
  (recommended for production, ASVS V6.3.3) to require TOTP or a passkey for
  **all** user accounts; accounts without a factor are restricted to `/konto`
  until enrollment and cannot disable their last active factor. Set
  `PHYSIOBASE_ADMIN_STRONG_AUTH=1` to additionally require a fresh 15-minute
  TOTP/passkey step-up confirmation for Admin accounts.
- Logins are rate limited: at most four bcrypt checks run at once (the
  concurrency slot is released before the 1-second failure delay so automated
  failed attempts cannot lock out legitimate logins). Open WebAuthn passkey
  ceremonies are capped separately for unauthenticated logins and authenticated
  accounts.
- Outbound HTTP requests (RSS/Atom notification feeds and assessment form URL
  imports) use a custom SSRF-safe dialer and redirect validator that resolves
  DNS directly, rejects loopback/private/link-local/CGNAT/multicast/reserved
  IPs (preventing DNS rebinding and redirect bypasses) and enforces HTTPS. Feed
  item links are restricted to `http(s)` URLs.
- Strict Content Security Policy: no inline scripts or styles, and
  `script-src 'self'`.
- Cross-site POSTs are rejected through Go's `http.CrossOriginProtection` in both
  the main application and the public practice website (`internal/site`).
  The public site evaluates `X-Forwarded-For` only from trusted local/private
  reverse proxies (right-to-left), caps its in-memory contact rate limiter, and
  validates `Host` headers when `PHYSIOBASE_SITE_URL` is unset.
- Supply chain: Dependabot alerts and security updates, CodeQL code scanning and
  secret scanning run on GitHub; every release pipeline also scans the container
  image with Trivy (HIGH/CRITICAL reported). Security reports go through the
  private advisory channel, see [SECURITY.md](../SECURITY.md).
- Tests: unit and HTTP-level tests against the real router and a real SQLite file,
  a migration test that walks every intermediate schema version, a backup/restore
  round trip, a route/permission matrix, an SMTP test against a local fake server
  and fuzz targets for everything that comes from outside (assessment JSON,
  questionnaire schemas, legacy imports, TOTP codes). The pipeline runs them with
  `-race -shuffle=on`, publishes a coverage report as an artifact and treats
  `govulncheck` as blocking. Base images are pinned by digest and the binary is
  reproducible, so the same sources give the same binary.
- Uploaded files are verified against magic-byte file signatures matching their
  allowed extensions (and SVG logos are checked with an XML element/attribute
  allowlist), and are only served if they belong to an entry in the database.
- Email goes only to the single address stored for the patient, only with
  recorded consent, and addresses are validated against header injection.
  Sending health information by email needs the patient's explicit consent
  (Art. 9 GDPR); keep the signed consent, for example as a patient document.

**Health data:** this pre-1.0 software has unresolved compliance gaps. Evaluate with fictional data. HTTPS, restricted network access, encrypted volumes and a tested recovery process are necessary safeguards, not proof of readiness for clinical use. See [compliance](compliance.md) and [hosting](hosting.md).

## Response headers

Every response carries:

| Header | Value | Why |
|---|---|---|
| `Content-Security-Policy` | `default-src 'self'; …; frame-ancestors 'none'; base-uri 'none'` | No inline scripts; only the private website preview permits same-origin framing |
| `X-Content-Type-Options` | `nosniff` | No MIME sniffing |
| `Referrer-Policy` | `same-origin` | No referrer to other origins |
| `Permissions-Policy` | `camera=(), microphone=(), geolocation=(), payment=(), usb=(), interest-cohort=()` | The app needs none of them |
| `Cross-Origin-Opener-Policy` | `same-origin` | No foreign access to the window object |
| `Cross-Origin-Resource-Policy` | `same-origin` | Responses cannot be embedded elsewhere |
| `Cross-Origin-Embedder-Policy` | `require-corp` | Enables cross-origin isolation |
| `Cache-Control` / `Pragma` | `private, no-store` / `no-cache` | Set on all authenticated HTML/JSON responses, documents, certificates and backups so sensitive data is not cached by browsers or intermediaries |
| `Strict-Transport-Security` | `max-age=31536000` | Only when `PHYSIOBASE_BASE_URL` is `https://` |

## CSRF protection has no tokens – on purpose

Cross-site request forgery is blocked by Go's `http.CrossOriginProtection`, which
rejects state-changing requests whose `Sec-Fetch-Site`/`Origin` does not match. This
is a header-based defence, not a token in each form.

**An automated scan will still report "Absence of Anti-CSRF Tokens".** ZAP (and
similar tools) only recognise the synchroniser-token pattern. The finding is a
false positive here; adding tokens on top would duplicate an existing protection
without adding security.

## Running the security scan and restore drill

```sh
# Throw-away instance, see tests/instance/
cd tests/instance && cp .env.example .env && podman-compose up -d
cd ../..
tests/run-zap.sh               # passive unauthenticated baseline
tests/run-zap.sh auth          # passive authenticated baseline (P1)
tests/run-restore-drill.sh     # operational backup & restore drill (P1)
```

The test instance listens on loopback only. Never point an active scan at
a production instance or at a public demo. Both scripts refuse to target live
(`:9914`) or demo (`:9916`) ports and store permanent SHA-256-checksummed
`*.meta.json` evidence reports linked to the running instance's version, commit
and schema version (`/api/version`, `physiobase version --json`).

## Logging and evidence inventory (ASVS V16.1.1)

| Layer | Sink / Location | Format | Events recorded | Sensitivity / retention |
|---|---|---|---|---|
| Reverse proxy (Caddy) | Host log (`/var/log/caddy/http-access.log`) | JSON (rotated) | HTTP method, host, path, status, latency, client IP | Operational; rotated by size/age |
| Application operational log | `stderr` / systemd journal (`log/slog`) | `text` or `json` (`PHYSIOBASE_LOG_FORMAT`) | Startup/shutdown, auth success/failure, denied patient access, backup/restore, unexpected errors | Sanitized via `logsafe.Value` (no CR/LF/control chars); no passwords, secrets or clinical text |
| Application audit log | SQLite `audit_log` table (`/admin/protokoll`) | Append-only rows (`UPDATE`/`DELETE` blocked by DB triggers) | Patient reads, assessment saves/revisions, prescription create/update/close, invoices, deletions & retention overrides, patient exports, access grants/revokes, denied patient access, backup create/download/restore-drill | Shares clinical record retention (§ 630f Abs. 3 BGB) |
| Mail delivery log | SQLite `mail_log` table | Structured rows | Recipient address, subject, timestamp, delivery OK/error | Clinical correspondence trace; no message body stored |
| Security & DR evidence | `$REPORT_DIR` (`~/physiobase-security-reports/{zap,restore}`) | HTML/JSON + `*.meta.json` with SHA-256 | Authenticated/unauthenticated ZAP scans, operational restore drills, version/commit/schema mapping | Permanent operator evidence (`0700` dir, `0600` metadata) |
