# Security and deployment considerations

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
- Passkeys use WebAuthn via go-webauthn with discoverable credentials. Setup
  links are random, stored only as a hash, valid 24 hours and usable once.
- The optional second factor is TOTP (HMAC-SHA1, 6 digits, 30 s, ±30 s tolerance)
  with the secret stored per user and recovery codes stored only as SHA-256
  hashes, each usable once. Turning it off asks for the password again; admins
  can reset it for a user who lost their device. A passkey counts as the second
  factor on its own, so passkey sign-in skips the code. Set
  `PHYSIOBASE_ADMIN_STRONG_AUTH=1` to require recent TOTP or passkey
  confirmation for an Admin account before application access; `/konto` remains
  available to set up a factor. The signed, HttpOnly step-up cookie expires after
  15 minutes.
- Logins are rate limited: at most two bcrypt checks run at once, and each
  failed attempt waits a second.
- Strict Content Security Policy: no inline scripts or styles, and
  `script-src 'self'`.
- Cross-site POSTs are rejected through Go's `http.CrossOriginProtection`.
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
- Uploaded files are only served if they belong to an entry in the database.
- Email goes only to the single address stored for the patient, only with
  recorded consent, and addresses are validated against header injection.
  Sending health information by email needs the patient's explicit consent
  (Art. 9 GDPR); keep the signed consent, for example as a patient document.

**Health data:** this pre-1.0 software has unresolved compliance gaps. Evaluate with fictional data. HTTPS, restricted network access, encrypted volumes and a tested recovery process are necessary safeguards, not proof of readiness for clinical use. See [compliance](compliance.md) and [hosting](hosting.md).

## Response headers

Every response carries:

| Header | Value | Why |
|---|---|---|
| `Content-Security-Policy` | `default-src 'self'; …; frame-ancestors 'none'; base-uri 'none'` | No inline scripts, no framing |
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

## Running the security scan

```sh
# Throw-away instance, see tests/instance/
cd tests/instance && cp .env.example .env && podman-compose up -d
cd ../.. && tests/run-zap.sh                   # passive baseline
```

The test instance listens on loopback only. Never point an active scan at
a production instance or at a public demo.
