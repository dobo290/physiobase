# Security assurance report

**Version:** 0.26.4 · **Date:** 04.12.2026 · **Commit:** see the release tag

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
less than one that names the 14 requirements which are not met.

## Result at a glance

| Status | Count | Share of 260 |
|---|---:|---:|
| Verified | 17 | 7 % |
| Implemented | 86 | 33 % |
| Partial | 49 | 19 % |
| Not met | 14 | 5 % |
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
  `nosniff`, referrer policy, `Secure`/`HttpOnly`/`SameSite` cookies, no CORS
  surface, no server version banner. Confirmed by an OWASP ZAP baseline scan of the
  running instance; the report is stored with the scanned version and commit.
- **Injection resistance** – `html/template` for all output, markdown rendered
  without raw HTML, parameterised SQL throughout, no `eval`, no shell execution.
- **Authentication** – bcrypt cost 12, minimum password length 10, constant-time
  behaviour on unknown users, passkeys, optional TOTP with hashed single-use
  recovery codes, hashed 24-hour setup links.
- **Sessions** – HMAC-SHA256 signed self-contained cookie with session version;
  logout, password change and deactivation end sessions everywhere.
- **Audit and retention** – append-only `audit_log` whose `UPDATE` and `DELETE` are
  rejected by database triggers; deletion blocked until the § 630f Abs. 3 BGB
  retention period ends; revision-safe assessments per § 630f Abs. 2 BGB.
- **File handling** – extension allowlist, size limits, generated storage names,
  path checks, SVG script rejection.

## The gaps that matter most

Ordered by effect on a level 2 claim, not by effort:

1. **No per-case authorization (V8.2.2).** Every signed-in user can open every
   patient record. For a practice with several therapists this is the largest
   remaining gap for health data.
2. **No inactivity timeout (V7.1.1, V7.3.1).** Sessions live 30 days absolute.
3. **Patient pages carry no anti-caching headers (V14.2.2, V14.3.2).** Documents and
   the admin step-up do; ordinary record pages do not.
4. **Uploads are not scanned for malware (V5.4.3).**
5. **No password blocklist or breach check (V6.1.2, V6.2.11, V6.2.12).**
6. **MFA is opt-in, not mandatory (V6.3.3).**
7. **No documented cryptographic policy or inventory (V11.1.1, V11.1.2).**
8. **No SBOM (V15.1.2).**
9. **No optimistic locking (V2.3.4).** Concurrent edits overwrite silently.
10. **Early deletion needs one admin, not two (V2.3.5).**

## Threats this assessment does not cover

- **No penetration test.** ZAP baseline is passive; it attacks nothing.
- **No dynamic test of authorization.** The role matrix was reviewed by reading
  code, not by attempting access with each role.
- **No restore drill.** Backup and recovery are documented, not exercised.
- **No review of the host.** TLS termination, container runtime and disk encryption
  are operating responsibilities described in [`hosting.md`](hosting.md).
- **No legal assessment.** `docs/compliance.md` lists requirements; it is not legal
  advice.

## Evidence and reproduction

| Evidence | Location |
|---|---|
| Per-requirement assessment | [`asvs-matrix.md`](asvs-matrix.md) |
| ASVS 5.0.0 catalogue + checksum | [`asvs/`](asvs/) |
| ZAP baseline report (HTML, JSON, meta) | `/root/security-reports/zap/`, named with version and commit |
| Browser end-to-end tests | `tests/e2e/`, runner `tests/run-e2e.sh` |
| Static checks | `make check` (gofumpt, vet, golangci-lint, govulncheck, race tests) |
| CI scans | Forge pipeline: tests, fuzzing, Trivy image scan; GitHub: CodeQL |

```sh
cd /nvme/container/physio-test && podman-compose up -d   # throw-away instance
cd /nas/Code/physiobase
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
