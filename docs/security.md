# Security and deployment considerations

- Sessions are signed cookies (user, session version, expiry, HMAC), checked
  against the database on every request. Logging out, changing the password or
  deactivating a user ends that user's sessions everywhere.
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
