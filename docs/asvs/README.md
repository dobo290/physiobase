# OWASP ASVS 5.0.0 – vendored requirement catalogue

This directory holds the official OWASP Application Security Verification Standard,
version 5.0.0, as a CSV file. It is the input for
[`../asvs-matrix.md`](../asvs-matrix.md), the per-requirement assessment of
PhysioBase.

## Why it is checked in

The catalogue is the yardstick of the assessment. Vendoring it makes the matrix
reproducible: in two years it is still provable which wording a status referred
to. The file is small (~150 kB) and the project works offline by design.

## Source

| | |
|---|---|
| Project | OWASP Application Security Verification Standard |
| Version | 5.0.0 |
| File | `OWASP_Application_Security_Verification_Standard_5.0.0_en.csv` |
| URL | https://raw.githubusercontent.com/OWASP/ASVS/master/5.0/docs_en/OWASP_Application_Security_Verification_Standard_5.0.0_en.csv |
| Retrieved | 04.12.2026 |
| SHA-256 | see `ASVS-5.0.0-en.csv.sha256` |
| Licence | OWASP material, Creative Commons Attribution-ShareAlike 4.0 (CC BY-SA 4.0) |

Verify the file after checkout:

```sh
cd docs/asvs && sha256sum -c ASVS-5.0.0-en.csv.sha256
```

## Columns

`chapter_id, chapter_name, section_id, section_name, req_id, req_description, L`

`L` is the verification level (`1`, `2` or `3`). 345 requirements in 17 chapters:
70 at level 1, 183 at level 2, 92 at level 3.

## Scope used by the matrix

The matrix covers **all level 1 and level 2 requirements (253)** plus a selected set
of level 3 requirements that matter for health data. Level 3 items outside that set
are not listed; their absence is not a statement about compliance.

## Updating

A newer ASVS version is a new file, never an edit in place: keep
`ASVS-5.0.0-en.csv` next to the successor, update the checksum, and record in the
matrix which version a status was assessed against.
