# PhysioBase

**Free, open-source, self-hosted** clinical documentation, knowledge base and practice management for physiotherapy and other therapeutic professions — one static Go binary, one SQLite database, zero cloud dependency.

**[Live Demo](https://physiobase.gpl-nas.de)** (`admin` / `demo1234`) · **[User Manual (EN)](docs/user-guide.md)** · **[Handbuch (DE)](docs/bedienung.md)** · **[Installation](docs/installation.md)** · **[Roadmap](ROADMAP.md)** · **[Feedback](https://feedback.gpl-nas.de/feedback)**

> **Status: Pre-1.0 (alpha).** Evaluate with **fictional patient data only** — not yet recommended as the sole authoritative clinical record. Retention protection, revision-safe assessments, optimistic locking, opt-in per-patient access rights/locum mode, mandatory MFA, audit logging and backup/restore drills are in place; encryption at rest, upload malware scanning, consent management and GKV DTA electronic billing remain open. See [Compliance](docs/compliance.md) and [Clinical content and review status](#clinical-content-and-review-status).

> **Naming:** *PhysioBase* is the working name; the project will be renamed to **euThesa — open source | therapeutic practice** with the beta release ([details](docs/naming-and-philosophy.md)). German is the default. **English and Dutch** are available for sign-in, first setup and selected screens; clinical forms and documents are not automatically translated.

**New in 0.34.1:** Wired 2,046+ EN/NL translations across 48 templates, `apptrows`, quick-create dropdowns and `0.34.0` team/calendar strings; added local-only § 302 SGB V DTA foundation (§ 293 SGB V IK check digit, TA 21/22 switch through `30.04.2027`, unsigned `UNB..UNZ` envelope & `.auf` test downloads, [docs/dta-302.md](docs/dta-302.md)); refined dashboard calendar zoom/height (`calWidth = 1320`, `min(72vh, 44rem)`).

**Previously in 0.34.0:** Interactive 20-minute team working-hours grid with 40-min lunch break presets, automatic overtime & comp-time tracking (*Minusstunden* allowed), prior-year vacation carryover with configurable expiry, A4 printable work schedule with privacy-safe employee ICS calendar QR feed, zero-reload year switcher, full-width dashboard *Tagesplan* with live time bar, optional `Mo–Fr`/`Mo–So` week view, absence/off-hours shading, live patient search, sticky layout + topbar language switcher, commit-scoped asset cache-busting, and 2,139 new EN/NL translations.

**Previously in 0.33.0:** Opt-in GKV tariff update detection (`/admin/tarife`), local-only TA 21 DTA preflight and segment preview (`/rezept/{id}/abrechnung/dta`), CI CycloneDX SBOM & cryptographic inventory (`docs/crypto-inventory.json`, `cmd/check-inventory`), expanded per-record audit logging, and initial [TI/KIM/eVO exploration](docs/telematik.md).

**Previously in 0.32.0:** Start with a private [sample homepage and live preview](docs/user-guide.md#language-and-website-preview), or [host a static site from a folder](docs/hosting.md#static-site-from-a-folder). For a fresh installation, complete [first admin setup](docs/installation.md#first-admin) before exposing the service.

![Assessment with body chart](docs/preview-befund.png)

---

## Features at a glance

| Area | Highlights |
|---|---|
| **Assessments** | Modular ICF-oriented forms (`physiobase-form/1`), body chart (stamps, pain sources, freehand drawing), re-assessments, Neutral-Zero diff comparison, print view and immutable § 630f Abs. 2 BGB revisions |
| **Knowledge & Tests** | FTS5 full-text search (diacritic-tolerant), conditions, protocols, exercises, media attachments, 13 included evidence-based outcome measures and SVG progress charts |
| **Patient Record** | Assessments, treatment log, documents (multi-upload & mobile camera), linked knowledge, one-click handout templates and editable patient summaries (print & opt-in SMTP) |
| **Calendar & Recall** | Full-width day & optional `Mo–Fr`/`Mo–So` week views, drag & drop, quick-create with live patient search, blocked times, notes, off-hours/absence shading & reminders, prescription prefill, privacy-safe iCal/QR feeds (patients & staff), dashboard live *Tagesplan* KPIs and `/recall` |
| **Prescriptions & Billing** | GKV, private and free prescriptions (Physio/Ergo/Logo), Blankoverordnung, versioned tariffs & copayment rules (`/admin/tarife`) and invoice tracking (`/abrechnung`; GKV DTA open) |
| **Team & Website** | Interprofessional team directory (`/admin/team`) with interactive 20-min working-hours grid, overtime/comp-time tracking, printable schedule & ICS QR feed, GKV Anlage 7 certificate matrix & vacation carryover; optional isolated public practice website (`/admin/website`) & live notice quick-push |
| **Security & Operations** | 4 roles (`admin`, `user`, `reception`, `editor`), opt-in per-patient access & locum mode, field-level separation, optimistic locking (`409`), Passkeys & TOTP (`PHYSIOBASE_REQUIRE_MFA`), append-only audit log, 10-year retention guard, GDPR ZIP export and verified SQLite backups with restore drills (`/admin/backup`) |

Full guides: **[Usage & Features (EN)](docs/user-guide.md)** · **[Bedienung & Features (DE)](docs/bedienung.md)** · **[Detailed feature reference](docs/features.md)**

<details>
<summary>Screenshot: Knowledge base</summary>

![Knowledge base](docs/preview-wissen.png)

</details>

---

## Try it & Quick start

- **Public demo:** [physiobase.gpl-nas.de](https://physiobase.gpl-nas.de) — login `admin` / `demo1234` (**fictional data only**; resets on logout, uploads & email disabled).
- **Local container:**
  ```sh
  podman pull forge.gpl-nas.de/physiobase:latest
  ```
  Follow [Installation](docs/installation.md) for initial setup and password hashing, and [Hosting](docs/hosting.md) for HTTPS, reverse proxy and hardening.

---

## Architecture

- **Minimal stack:** Go standard library (`net/http`, `html/template`), pure-Go SQLite ([modernc.org/sqlite](https://modernc.org/sqlite) with FTS5), `goldmark` (raw HTML disabled), `bcrypt`, vendored Pico CSS — no framework, no bundler, no frontend build step.
- **Data-driven forms:** The built-in physiotherapy form ([`internal/befund/schema.go`](internal/befund/schema.go)) and installable `physiobase-form/1` JSON forms drive input, print, comparison and import automatically.
- **Local-first:** One binary and one data directory; no vendor account, no telemetry, no cloud API required at runtime.

---

## Documentation

| Topic | Documents |
|---|---|
| **User Manuals** | [Usage & Features (EN)](docs/user-guide.md) · [Bedienung & Features (DE)](docs/bedienung.md) · [Feature reference](docs/features.md) |
| **Project & Plan** | [Roadmap](ROADMAP.md) · [Motivation](MOTIVATION.md) · [Naming & philosophy](docs/naming-and-philosophy.md) |
| **Operations** | [Installation](docs/installation.md) · [Configuration](docs/configuration.md) · [Hosting](docs/hosting.md) · [Backups & restore](docs/backups.md) |
| **Security** | [Security & deployment](docs/security.md) · [Assurance report](docs/security-assurance-report.md) · [ASVS matrix](docs/asvs-matrix.md) · [Security policy](SECURITY.md) |
| **Compliance** | [Regulatory requirements & gaps](docs/compliance.md) · [Privacy notice template (DE)](docs/datenschutz-patienten.md) · [72 h breach process (DE)](docs/vorfall-prozess.md) |
| **Development** | [Development & tests](docs/development.md) |

---

## Clinical content and review status

PhysioBase supports **evidence-based practice**; it does not diagnose or prescribe. Clinical entries and assessment forms are **drafts** unless their review status is explicitly documented — clinical judgment and the individual patient always come first.

**Inclusion is not validation.** Before clinical use, verify original sources, translated wording, scoring, cut-offs and licensing/training requirements for any included instrument (listed in [features.md](docs/features.md)). Never redistribute licensed forms without permission.

<details>
<summary>Proposed review record per clinical instrument</summary>

| Field | Purpose |
|---|---|
| **Source and version** | Original publication, guideline, DOI or stable URL |
| **Intended population** | Population and setting studied |
| **Measurement properties** | Validity, reliability and responsiveness evidence |
| **Scoring and interpretation** | Verified rules, limitations and applicable cut-offs |
| **Rights** | Reproduction, translation and redistribution conditions |
| **Review** | Reviewer, date, status and open questions |

</details>

## Transparency on AI-assisted development

The Go codebase, tests, documentation and initial clinical content were created with **AI coding assistance** (earlier standalone HTML/JS version: 2+ years in practice, written entirely without AI). The **maintainer** is a state-certified masseur and physiotherapist who defines scope, clinical direction and reviews all content. **No generative AI is used at runtime** or on patient data.

---

## Contributing

Feedback, clinical reviews and code contributions are welcome:

- **Bugs & ideas:** [GitHub Issues](https://github.com/dobo290/physiobase/issues) or [feedback form](https://feedback.gpl-nas.de/feedback) ([FEEDBACK.md](FEEDBACK.md)).
- **No real patient data:** Never post identifiable patient info, credentials or real records in issues, logs or PRs.
- **Security reports:** Privately via [SECURITY.md](SECURITY.md).
- **Code & clinical PRs:** See [development.md](docs/development.md); clinical additions should state sources, review status and licensing.

---

## License

[GNU Affero General Public License v3.0 only](LICENSE.md) (`SPDX-License-Identifier: AGPL-3.0-only`). Copyright (C) 2026 The PhysioBase Authors.

- ✅ Free to use, study, modify and share — including for commercial practice hosting.
- ℹ️ Operators of **modified** network instances must make the corresponding source code available to their users (running the unmodified image is unaffected).
- ❌ Provided without warranty; each practice remains responsible for its data and clinical decisions.
- Third-party assets keep their own licenses ([Pico CSS](https://picocss.com) is MIT-licensed).

<details>
<summary>Why AGPL-3.0-only?</summary>

PhysioBase is built for practices and IT providers operating on their behalf. Unlike permissive licenses (MIT/Apache), AGPL ensures that improvements made to hosted network services remain open to users instead of becoming closed proprietary forks, while commercial hosting stays fully permitted.

</details>
