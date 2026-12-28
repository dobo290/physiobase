# Security assurance report

**Version:** 0.32.0 · **Date:** 28.12.2026 (see the release tag `v0.32.0`)

This report summarises the security posture of PhysioBase as of the stated version.
It is derived from the per-requirement assessment in
[`asvs-matrix.md`](asvs-matrix.md), which in turn rests on the vendored
[OWASP ASVS 5.0.0 catalogue](asvs/). It is an engineering self-assessment, not a
certification, and it replaces no external audit.

## Changes in 0.32.0

First-admin creation is gated by a single-use token or explicit bootstrap
settings. The private website preview alone allows same-origin framing;
the public site still denies framing. See `internal/web/first_start_test.go`
and `tests/e2e/specs/05-website.spec.ts`. Previous ZAP and restore results
below remain evidence for the versions named, not fresh scans of 0.32.0.

## What this report is and is not

**It is** a reproducible statement: every claim points at code, an automated test or
a scan report that can be re-run. The commands are at the end of this document.

**It is not** a green badge. Over half of the requirements are *not* proven by a
test – they are implemented, partial or still open. The status column exists to make
that visible instead of averaging it away. A report that says "mostly fine" is worth
less than one that names the 8 requirements which are not met.

## Result at a glance

| Status | Count | Share of 260 |
|---|---:|---:|
| Verified | 31 | 12 % |
| Implemented | 85 | 33 % |
| Partial | 43 | 17 % |
| Not met | 8 | 3 % |
| Not tested | 20 | 8 % |
| Not applicable | 73 | 28 % |

Scope: all 253 ASVS level 1 and 2 requirements plus 7 selected level 3
requirements relevant to health data.

"Verified" is deliberately strict: it requires a repeatable check. So it covers
only what ZAP measures (headers, cookies, TLS exposure) and what the automated suite
asserts (mail header injection, redirect validation, append-only audit log, retention
guard, optimistic locking, mandatory MFA, per-patient & field-level access rights,
denied-access audit logging). Everything a code review can see but no test
exercises stays *Implemented*. *Not tested* means exactly that – not examined yet,
no claim either way.

## What is demonstrably in place

- **Transport and browser controls** – HSTS, CSP with `frame-ancestors 'none'`,
  `nosniff`, referrer policy, `Secure`/`HttpOnly`/`SameSite` cookies,
  `Cache-Control: private, no-store` and `Pragma: no-cache` on all authenticated
  HTML/JSON responses (verified by `TestCacheControlGuard`), no CORS surface, no
  server version banner. Confirmed by an **authenticated OWASP ZAP baseline scan**
  of the running `0.31.1` test instance (`tests/run-zap.sh auth`: 223 URLs spidered,
  61 PASS, 0 FAIL, 0 High, 0 genuine findings; session verified active after scan).
- **Injection, SSRF & upload hardening** – `html/template` for all output,
  markdown rendered without raw HTML, parameterised SQL throughout, no `eval`,
  no shell execution, log-injection sanitization (`logsafe.Value`), 0 open GitHub
  CodeQL alerts; SSRF-safe dialer and redirect validation on RSS/Atom feeds and
  form URL imports (`SafeDialContext`, `SafeHTTPClient`, `formHTTPClient`),
  XML allowlist validation for SVG logos (`TestCheckSVGAllowlist`), magic-byte
  validation on file uploads (`TestUploadMagicBytesValidation`), and
  `http.CrossOriginProtection` + trusted-proxy `X-Forwarded-For` + bounded
  contact rate limiter on the public practice website (`internal/site`).
- **Authentication** – bcrypt cost 12, minimum password length 10, local
  context-specific weak-password blocklist (`TestPasswordBlocklist`),
  constant-time behaviour on unknown users, passkeys, TOTP with hashed single-use
  recovery codes, hashed 24-hour setup links, opt-in Admin step-up
  (`PHYSIOBASE_ADMIN_STRONG_AUTH`), and **mandatory MFA for all accounts**
  (`PHYSIOBASE_REQUIRE_MFA=1`, cryptographically bound `mfa=1` session claim,
  verified by `TestMandatoryMFAEnforcement`).
- **Sessions, roles & per-patient access** – HMAC-SHA256 signed self-contained
  cookie with session version; optional sliding inactivity timeout
  (`PHYSIOBASE_IDLE_TIMEOUT`, `TestIdleSessionTimeout`); logout, password change
  and deactivation end sessions everywhere; four roles (`admin`, `user`,
  `reception`, `editor`) enforced server-side (`roles_test.go`,
  `routes_matrix_test.go`); **opt-in per-patient access rights and locum mode**
  (`PHYSIOBASE_PATIENT_ACCESS=assigned` / `/admin/einstellungen`,
  `TestPerPatientAccessRightsAndLocumMode`) plus **field-level separation** for
  reception and editor (`TestFieldLevelAuthorizationReceptionAndEditor`).
- **Data integrity, audit & retention** – **optimistic locking** (`version`
  counters on `patients`, `befunde`, `prescriptions`, `summaries` returning HTTP
  `409 Conflict` on stale writes, `TestOptimisticLockingPatientsBefundePrescriptionsSummaries`);
  append-only `audit_log` whose `UPDATE` and `DELETE` are rejected by database
  triggers (recording reads, changes, deletions, access grants/revokes, **denied
  per-patient access** and backup restore drills); deletion blocked until the
  § 630f Abs. 3 BGB retention period ends; revision-safe assessments per
  § 630f Abs. 2 BGB.
- **Backup & restore drills** – consistent `VACUUM INTO` snapshots in `/admin/backup`
  with per-snapshot **in-UI restore drill** (`POST /admin/backup/{file}/pruefen`),
  CLI `physiobase restore-check` / `physiobase restore`, and operational drill script
  `tests/run-restore-drill.sh` (rehearsed on both a real Live DB snapshot copy and
  the `0.31.1` test instance: `integrity_ok=true`, `foreign_keys_ok=true`, schema 32,
  SHA-256 recorded in permanent `*.meta.json` evidence).
- **File handling** – extension allowlist, size limits, generated storage names,
  path checks, SVG script rejection.

## Prioritised next steps

Order agreed with the maintainer. P0 and all P1 items are closed as of `0.31.1`;
P2 items are deliberate follow-ups rather than prerequisites.

| Prio | Measure | Area | ASVS |
|---|---|---|---|
| ~~P0~~ | ~~Complete retention protection for clinical data~~ – done in 0.26.8 | Data integrity | V14.2.7 |
| ~~P1~~ | ~~Per-patient access rights~~ – done in 0.31.0 (`PHYSIOBASE_PATIENT_ACCESS=assigned`, locum mode, field-level separation, `TestPerPatientAccessRightsAndLocumMode`, `TestFieldLevelAuthorizationReceptionAndEditor`) | Data protection | V8.2.2, V8.2.3 |
| ~~P1~~ | ~~Cache protection for patient records~~ – done in 0.30.0 (`TestCacheControlGuard`) | Data protection | V14.2.2, V14.3.2 |
| ~~P1~~ | ~~Inactivity timeout~~ – opt-in `PHYSIOBASE_IDLE_TIMEOUT` done in 0.30.0 (`TestIdleSessionTimeout`) | Session security | V7.1.1, V7.3.1 |
| ~~P1~~ | ~~Mandatory MFA for production installations~~ – opt-in `PHYSIOBASE_REQUIRE_MFA=1` done in 0.31.0 (`TestMandatoryMFAEnforcement`) | Authentication | V6.3.3 |
| ~~P1~~ | ~~Authenticated ZAP scans~~ – done in 0.31.0–0.31.1 (`tests/run-zap.sh auth`, 223 authenticated URLs scanned on 0.31.1, 0 genuine findings) | Security testing | V15.1.1 |
| ~~P1~~ | ~~Optimistic locking~~ – done in 0.31.0 (`version` counters + HTTP 409 on `patients`, `befunde`, `prescriptions`, `summaries`; `TestOptimisticLockingPatientsBefundePrescriptionsSummaries`) | Data integrity | V2.3.4 |
| ~~P1~~ | ~~Practical backup and restore drill~~ – done in 0.31.0–0.31.1 (`/admin/backup` in-UI restore drill, `physiobase restore-check`/`restore`, `tests/run-restore-drill.sh` rehearsed on Live copy & Test) | Operational safety | — |
| ~~P1~~ | ~~Reliable mapping of evidence to the release~~ – done in 0.31.0–0.31.1 (`version.Commit`, `GET /api/version`, `physiobase version --json`, SHA-256 checksummed `*.meta.json`, logging inventory in `docs/security.md`; note: Forge `build_image` currently leaves `Commit=unknown` until build-arg support is added, while `version`, `schema_version` and CLI/source drills carry exact commit) | Transparency | V16.1.1 |
| **P2** | SBOM | Supply chain | V15.1.2 |
| **P2** | Cryptographic inventory | Documentation | V11.1.1, V11.1.2 |
| ~~P2~~ | ~~Local context-specific password blocklist~~ – done in 0.30.0 (`TestPasswordBlocklist`; full breach-corpus check V6.2.12 open) | Authentication | V6.1.2, V6.2.11, V6.2.12 |

## Threats this assessment does not cover

- **No penetration test.** Authenticated ZAP baseline is passive; it attacks nothing.
- **Opt-in enforcement defaults.** For backward compatibility on upgrade, `PHYSIOBASE_REQUIRE_MFA`, `PHYSIOBASE_IDLE_TIMEOUT` and `PHYSIOBASE_PATIENT_ACCESS=assigned` are opt-in and must be enabled in production `.env` / `/admin/einstellungen`.
- **No upload malware scanning or encryption at rest.** Uploaded files rely on extension allowlists, and SQLite/backups are unencrypted on disk (relying on host disk encryption and encrypted off-site backups).
- **No review of the host.** TLS termination, container runtime and disk encryption are operating responsibilities described in [`hosting.md`](hosting.md).
- **No legal assessment.** `docs/compliance.md` lists requirements; it is not legal advice.

## Evidence and reproduction

| Evidence | Location |
|---|---|
| Per-requirement assessment | [`asvs-matrix.md`](asvs-matrix.md) |
| ASVS 5.0.0 catalogue + checksum | [`asvs/`](asvs/) |
| Authenticated ZAP report (HTML, JSON, meta + SHA-256) | `$REPORT_DIR` of `tests/run-zap.sh auth` (`~/physiobase-security-reports/zap/`) |
| Operational restore drill report (meta + SHA-256) | `$REPORT_DIR` of `tests/run-restore-drill.sh` (`~/physiobase-security-reports/restore/`) |
| Browser end-to-end tests | `tests/e2e/`, runner `tests/run-e2e.sh` |
| Static checks & race tests | `make check` (gofumpt, vet, golangci-lint, govulncheck, `-race -shuffle=on`) |
| CI scans | Forge pipeline: tests, fuzzing, Trivy image scan; GitHub: CodeQL (0 open alerts) |

```sh
# Throw-away instance (tmpfs, no real data, loopback only)
cd tests/instance && cp .env.example .env    # set PHYSIOBASE_PASSWORD_HASH
podman-compose up -d

# From the repository root
make check
tests/run-e2e.sh
tests/run-zap.sh auth
tests/run-restore-drill.sh
```

## Raising a status

A status may only be raised when the corresponding check passes **for the version
at the top of this report**. Practical order:

1. Turn remaining P2 gaps (SBOM, cryptographic inventory, breach-corpus password check) into code or explicit decisions.
2. Add tests that prove them, then move those rows from *Implemented* to *Verified*.
3. Only then consider an external review – it will ask for exactly this evidence.
