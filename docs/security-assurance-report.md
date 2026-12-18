# Security assurance report

**Version:** 0.30.1 · **Date:** 18.12.2026 · **Commit:** see the release tag

This report summarises the security posture of PhysioBase as of the stated version.
It is derived from the per-requirement assessment in
[`asvs-matrix.md`](asvs-matrix.md), which in turn rests on the vendored
[OWASP ASVS 5.0.0 catalogue](asvs/). It is an engineering self-assessment, not a
certification, and it replaces no external audit.

## What this report is and is not

**It is** a reproducible statement: every claim points at code, an automated test or
a scan report that can be re-run. The commands are at the end of this document.

**It is not** a green badge. Two thirds of the requirements are *not* proven by a
test – they are implemented, partial or still open. The status column exists to make
that visible instead of averaging it away. A report that says "mostly fine" is worth
less than one that names the 10 requirements which are not met.

## Result at a glance

| Status | Count | Share of 260 |
|---|---:|---:|
| Verified | 23 | 9 % |
| Implemented | 84 | 32 % |
| Partial | 49 | 19 % |
| Not met | 10 | 4 % |
| Not tested | 20 | 8 % |
| Not applicable | 74 | 28 % |

Scope: all 253 ASVS level 1 and 2 requirements plus 7 selected level 3
requirements relevant to health data.

"Verified" is deliberately strict: it requires a repeatable check. So it covers
only what ZAP measures (headers, cookies, TLS exposure) and what the automated suite
asserts (mail header injection, redirect validation, append-only audit log, retention
guard). Everything a code review can see but no test exercises stays *Implemented*.
*Not tested* means exactly that – not examined yet, no claim either way.

## What is demonstrably in place

- **Transport and browser controls** – HSTS, CSP with `frame-ancestors 'none'`,
  `nosniff`, referrer policy, `Secure`/`HttpOnly`/`SameSite` cookies,
  `Cache-Control: private, no-store` and `Pragma: no-cache` on all authenticated
  HTML/JSON responses (verified by `TestCacheControlGuard`), no CORS surface, no
  server version banner. Confirmed by an OWASP ZAP baseline scan of the running
  instance; the report is stored with the scanned version and commit.
- **Injection resistance** – `html/template` for all output, markdown rendered
  without raw HTML, parameterised SQL throughout, no `eval`, no shell execution.
- **Authentication** – bcrypt cost 12, minimum password length 10, local
  context-specific weak-password blocklist (`TestPasswordBlocklist`),
  constant-time behaviour on unknown users, passkeys, optional TOTP with hashed
  single-use recovery codes, hashed 24-hour setup links, opt-in Admin step-up
  (`PHYSIOBASE_ADMIN_STRONG_AUTH`).
- **Sessions & roles** – HMAC-SHA256 signed self-contained cookie with session
  version; optional sliding inactivity timeout (`PHYSIOBASE_IDLE_TIMEOUT`,
  `TestIdleSessionTimeout`); logout, password change and deactivation end
  sessions everywhere; four roles (`admin`, `user`, `reception`, `editor`)
  enforced server-side and tested dynamically (`roles_test.go`,
  `routes_matrix_test.go`).
- **Audit and retention** – append-only `audit_log` whose `UPDATE` and `DELETE` are
  rejected by database triggers; deletion blocked until the § 630f Abs. 3 BGB
  retention period ends; revision-safe assessments per § 630f Abs. 2 BGB.
- **File handling** – extension allowlist, size limits, generated storage names,
  path checks, SVG script rejection.

## Prioritised next steps

Order agreed with the maintainer. P0 first, then P1; P2 items are deliberate
follow-ups rather than prerequisites.

| Prio | Measure | Area | ASVS |
|---|---|---|---|
| ~~P0~~ | ~~Complete retention protection for clinical data~~ – done in 0.26.8 | Data integrity | V14.2.7 |
| **P1** | Per-patient access rights | Data protection | V8.2.2, V8.2.3 |
| ~~P1~~ | ~~Cache protection for patient records~~ – done in 0.30.0 (`TestCacheControlGuard`) | Data protection | V14.2.2, V14.3.2 |
| ~~P1~~ | ~~Inactivity timeout~~ – opt-in `PHYSIOBASE_IDLE_TIMEOUT` done in 0.30.0 (`TestIdleSessionTimeout`) | Session security | V7.1.1, V7.3.1 |
| **P1** | Mandatory MFA for production installations | Authentication | V6.3.3 |
| **P1** | Authenticated ZAP scans | Security testing | V15.1.1 |
| **P1** | Optimistic locking | Data integrity | V2.3.4 |
| **P1** | Practical backup and restore drill (on-demand backup & integrity check UI added in 0.30.0) | Operational safety | — |
| **P1** | Reliable mapping of evidence to the release | Transparency | V16.1.1 |
| **P2** | SBOM | Supply chain | V15.1.2 |
| **P2** | Cryptographic inventory | Documentation | V11.1.1, V11.1.2 |
| ~~P2~~ | ~~Local context-specific password blocklist~~ – done in 0.30.0 (`TestPasswordBlocklist`; full breach-corpus check V6.2.12 open) | Authentication | V6.1.2, V6.2.11, V6.2.12 |

**Status: closed in 0.26.8, after a review found the first attempt incomplete.**

0.26.6 added the deletion check for test results and patient-bound handouts. A
subsequent review showed two defects that made the guard ineffective in practice:

1. **The period calculation ignored four record types.** `RetentionUntil` derived the
   deadline from assessments, treatment log, appointments and prescriptions only. A
   record holding nothing but test results therefore had **no** deadline and stayed
   deletable – the new check had nothing to compare against.
2. **The owner lookup swallowed errors.** `sessionOwner`, `docOwner` and
   `summaryOwner` returned `0` on failure, and `0` meant "no patient, skip the
   check".

0.26.8 fixes both: the deadline now includes documents, summaries, test runs and
handouts, owner errors abort the request, and the check runs **inside the deletion
transaction** so no gap remains between check and delete. Each record type has its
own isolated test that creates nothing else.

Deletion of appointments, calendar notes, blocked times, knowledge entries and media
stays deliberately unguarded: those are scheduling data or knowledge-base content,
not treatment documentation. Completed appointments cannot be deleted at all, only
cancelled. That distinction is intentional and documented, not an oversight.

## Threats this assessment does not cover

- **No penetration test.** ZAP baseline is passive; it attacks nothing.
- **Role-level, not per-case authorization tests.** The four-role route matrix (`admin`, `user`, `reception`, `editor`) is exercised dynamically in `roles_test.go` and `routes_matrix_test.go`, but per-patient/per-case authorization does not exist yet.
- **No restore drill.** On-demand backup creation and `PRAGMA integrity_check` exist in `/admin/backup`, and backup/restore is unit-tested, but a full operational restore drill on the host is not rehearsed yet.
- **No review of the host.** TLS termination, container runtime and disk encryption
  are operating responsibilities described in [`hosting.md`](hosting.md).
- **No legal assessment.** `docs/compliance.md` lists requirements; it is not legal
  advice.

## Evidence and reproduction

| Evidence | Location |
|---|---|
| Per-requirement assessment | [`asvs-matrix.md`](asvs-matrix.md) |
| ASVS 5.0.0 catalogue + checksum | [`asvs/`](asvs/) |
| ZAP baseline report (HTML, JSON, meta) | `$REPORT_DIR` of `tests/run-zap.sh`, named with version and commit |
| Browser end-to-end tests | `tests/e2e/`, runner `tests/run-e2e.sh` |
| Static checks | `make check` (gofumpt, vet, golangci-lint, govulncheck, race tests) |
| CI scans | Forge pipeline: tests, fuzzing, Trivy image scan; GitHub: CodeQL |

```sh
# Throw-away instance (tmpfs, no real data, loopback only)
cd tests/instance && cp .env.example .env    # set PHYSIOBASE_PASSWORD_HASH
podman-compose up -d

# From the repository root
make check
tests/run-e2e.sh
tests/run-zap.sh
```

## Raising a status

A status may only be raised when the corresponding check passes **for the version
at the top of this report**. Practical order:

1. Turn the ten gaps above into code or explicit decisions.
2. Add tests that prove them, then move those rows from *Implemented* to *Verified*.
3. Only then consider an external review – it will ask for exactly this evidence.
