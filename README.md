# PhysioBase

**PhysioBase** is a **free, open-source and self-hosted** application for clinical
documentation, clinical knowledge management and practice workflows, licensed under
[GNU AGPL-3.0 only](LICENSE.md).

The project originated from a personal effort to improve physiotherapeutic assessments
and support **evidence-based practice** in everyday clinical work. While its current
implementation focuses on physiotherapy, the long-term intention is to provide an
adaptable foundation for **different medical and therapeutic professions**.

The project prioritizes **clinical quality**, individual patient needs, efficient
workflows, **independence from mandatory external services**, and transparent
development. It is **not** intended to replace professional judgment.

> **The name.** PhysioBase is the working name. The project will be released as
> **euThesa — open source | therapeutic practice**, and the rename happens with the
> beta release. Until then this documentation, the repositories, binaries,
> container images and environment variables keep the name PhysioBase.

PhysioBase uses **Go**, **SQLite**, server-rendered pages and minimal JavaScript.
Data is kept in a local database and associated media and document files. Core
functionality does **not** require a vendor account, proprietary backend or
permanent internet connection. Optional external services, such as SMTP, have their
own requirements. The current user interface is in German.

![Assessment with body chart](docs/preview-befund.png)

## Development status

**Pre-1.0 (alpha) — under active development.**

> ⚠️ PhysioBase has not undergone extensive clinical field testing. Retention and
> deletion protection are implemented **for the covered clinical records**;
> revision-safe assessments, optimistic locking, opt-in per-patient access
> rights with locum mode, mandatory MFA (`PHYSIOBASE_REQUIRE_MFA`), an
> append-only audit log, a rehearsed backup/restore drill and a **patient data
> export with documented limitations** exist as well. **Encryption at rest,
> upload malware scanning, consent management and GKV DTA electronic billing are
> still open.** **Evaluate with fictional patient data**; the current version is
> **not recommended** as the sole authoritative clinical record for real patients.

Consult [compliance](docs/compliance.md), [hosting](docs/hosting.md) and
[clinical content and review status](#clinical-content-and-review-status) for the current limitations.

## Transparency on AI-assisted development

The Go implementation, tests, documentation and the initial clinical content were
written with **AI coding assistance** (Claude by Anthropic, through the pi coding
agent). The earlier HTML/JavaScript application was written **entirely without AI**
and used in practice for over two years.

The **maintainer** is a state-certified masseur and physiotherapist. They chose the
features, set the clinical direction and are responsible for the content.

> **AI-generated code and clinical content need review.** The application uses no
> generative AI at runtime, for clinical decisions or for patient data.

## Try PhysioBase

- **[Public demo](https://physiobase.gpl-nas.de)** — username `admin`, password
  `demo1234`. Use **fictional information only**. Demo data is reset on logout
  or via “Demo zurücksetzen”; uploads and email are disabled.
- **[Feedback and suggestions](https://feedback.gpl-nas.de/feedback)** — no
  account required; feedback appears in [FEEDBACK.md](FEEDBACK.md).
- **[Local installation](docs/installation.md)** — published container image or
  build from source.

## Quick start

For a local evaluation with **fictional data**, pull the published image:

```sh
podman pull forge.gpl-nas.de/physiobase:latest
```

See [installation](docs/installation.md) for initialization, password setup and
startup commands. For hosting and network security, follow [hosting](docs/hosting.md).

![Knowledge base](docs/preview-wissen.png)

## Architecture

**Go** standard library throughout — `net/http` router, `html/template`, no web
framework. **SQLite** via [modernc.org/sqlite](https://modernc.org/sqlite) (pure Go,
no cgo) with FTS5 for search. **goldmark** renders Markdown with raw HTML disabled.
**bcrypt** from `golang.org/x/crypto` for passwords. **Pico CSS** is vendored; there
is no frontend build step and no bundler.

The built-in physiotherapy assessment form is defined **once, as data**, in
[`internal/befund/schema.go`](internal/befund/schema.go), and additional
modular forms in the `physiobase-form/1` JSON format can be installed from the
admin area (upload or https folder URL). Input form, print view, comparison and
import are all generated from the form schema.

Still planned for the modular form engine are a visual authoring mode in the
admin area, automatic repository-index refresh, per-patient form defaults and
versioned schema storage; see the [roadmap](ROADMAP.md).

## Current functionality

- **Clinical knowledge base** — searchable collection of conditions, tests,
  exercises and treatment protocols, with references and attachments.
- **Modular ICF-oriented assessments** — built-in physiotherapy form plus
  installable `physiobase-form/1` forms (e.g. occupational and speech therapy),
  body charts, treatment logs, reassessments, comparisons and immutable
  revisions.
- **Outcome measures** — assessment entries and test results with SVG trend
  charts, subject to clinical and licensing review.
- **Exercise handouts & summaries** — reusable handout templates (one-click
  apply on the patient page), print views, editable patient summaries and
  optional SMTP delivery.
- **Appointment calendar & recall** — day/week views, drag-and-drop, blocked
  times, free notes, quick-create dialog, prescription prefill, direct
  patient/assessment links, patient iCal subscriptions, dashboard KPIs and a
  dedicated `/recall` overview (due follow-ups, expiring prescription deadlines,
  expiring certificates).
- **Prescriptions, tariffs & billing overview** — GKV, private and free
  prescriptions across professions (Physio, Ergo, Logo), Blankoverordnung,
  per-measure appointment unit quantities, admin-managed tariff versions,
  supplementary/private rate lists, separately versioned copayment rules and an
  invoice/billing overview (`/abrechnung`; GKV DTA electronic billing remains
  open).
- **Team, vacations & qualifications** — interprofessional admin team directory
  with structured base professions (Physiotherapy, Masseur & med. Bademeister,
  Occupational Therapy, Speech Therapy, extensible), optional academic titles
  (B.Sc., B.A., M.Sc., M.A., Dr., etc.), master data, yearly vacation tracking
  (with optional calendar blocks), private certificate uploads, GKV Anlage 7
  certificate matrix (MT, MLD/KPE, KG-Gerät, separate Bobath/Vojta
  adults/children and PNF) and payer-based licence checks during booking.
- **User accounts, roles & operations** — `admin`, therapist (`user`),
  `reception` and `editor` roles, opt-in per-patient access rights and locum
  mode (`PHYSIOBASE_PATIENT_ACCESS=assigned`), field-level separation,
  optimistic locking (HTTP `409`), passkeys, TOTP, opt-in mandatory MFA
  (`PHYSIOBASE_REQUIRE_MFA=1`), admin strong auth, sliding idle timeout
  (`PHYSIOBASE_IDLE_TIMEOUT`), password blocklist, `private, no-store` cache
  guard, notification centre with RSS/Atom feeds, optional isolated public
  practice website with live notice/opening-hours quick-push, append-only audit
  log, retention guard and verified SQLite snapshots with in-UI/CLI restore
  drills (`/admin/backup`).

See the [English user manual (Usage & Features)](docs/user-guide.md), the
[German user manual (Bedienung & Features)](docs/bedienung.md) and the
[detailed feature reference](docs/features.md) for the full list.

## Long-term direction

The planned **modular assessment system** will make clinical documentation
adaptable across professions. Users should be able to create their own assessment
forms without programming knowledge, share or install community-maintained
templates, and preserve historical records through versioned schemas. A standalone
offline assessment mode is also planned.

Further development includes **statutory health insurance billing** in Germany and
**Telematics Infrastructure (TI) integration**. These are goals, not currently
completed capabilities. See the [roadmap](ROADMAP.md) for progress and outstanding
requirements.

## Clinical content and review status

PhysioBase supports **evidence-based practice**; it does not determine diagnoses or
treatments. Clinical content and assessment forms are **drafts** unless their review
status is documented. Clinical expertise, scientific evidence and the individual
patient's preferences and circumstances remain essential.

The initial clinical content was drafted with **AI assistance** from general
physiotherapy knowledge, not systematically derived from a specific guideline or
textbook (see [AI-assisted development](#transparency-on-ai-assisted-development)).

**Inclusion is not validation.** The [feature reference](docs/features.md) lists the
included instruments. Whether the specific implementation, translated wording,
scoring, cut-offs or distribution rights have been verified is a **separate
question** – check the original publication, current evidence, intended population
and any licensing or training requirement before use. Instruments that need
permission or registration must be cleared independently; do not redistribute
protected forms.

For each instrument, this record should be filled in as it is reviewed:

| Field | Purpose |
| --- | --- |
| **Source and version** | Original publication, guideline, DOI or stable URL |
| **Intended population** | Population and setting in which it was studied |
| **Measurement properties** | Validity, reliability and responsiveness evidence |
| **Scoring and interpretation** | Verified rules, limitations, applicable cut-offs |
| **Rights** | Reproduction, translation and redistribution conditions |
| **Review** | Reviewer, date, status, open questions |

This is a **proposed process, not a completed inventory**. Community templates should
separate validated instruments from locally authored forms and carry their sources
and versions. See the [roadmap](ROADMAP.md).

## Further documentation

Everything beyond this page, grouped by purpose:

| Purpose | Documents |
| --- | --- |
| **Project** | [Feature reference](docs/features.md) · [Roadmap](ROADMAP.md) · [Motivation](MOTIVATION.md) · [Naming and philosophy](docs/naming-and-philosophy.md) |
| **Operation** | [Installation](docs/installation.md) · [Configuration](docs/configuration.md) · [Hosting](docs/hosting.md) · [Data and backups](docs/backups.md) |
| **Security** | [Security and deployment](docs/security.md) · [Assurance report](docs/security-assurance-report.md) · [ASVS matrix](docs/asvs-matrix.md) · [Security policy](SECURITY.md) |
| **Compliance** | [Regulatory requirements and gaps](docs/compliance.md) · [Patient privacy notice template (DE)](docs/datenschutz-patienten.md) · [72-hour breach process template (DE)](docs/vorfall-prozess.md) |
| **Development** | [Development and tests](docs/development.md) |

## Contributing

Contributions and **constructive criticism are welcome** — from healthcare
professionals, developers and anyone interested. You do **not** need to share the
maintainer's personal philosophical interests to take part.

- **Ideas and usability problems** → [GitHub issues](https://github.com/dobo290/physiobase/issues)
  or the [public feedback form](https://feedback.gpl-nas.de/feedback).
- **Never submit identifiable patient data**, credentials or other sensitive material
  in issues, screenshots, logs or pull requests. Use fictional data.
- **Security vulnerabilities** → privately, as described in [SECURITY.md](SECURITY.md).
- **Code changes** → read [development](docs/development.md), run the tests, explain
  the change and its limitations.
- **Clinical content** → supply sources, review status and redistribution rights, and
  keep evidence separate from personal experience or AI-generated drafts (see
  [clinical content and review status](#clinical-content-and-review-status)).
- **Licence** → contributions are published under [AGPL-3.0-only](LICENSE.md), subject
  to the licences of any third-party material.

The maintainer reviews contributions against **clinical quality, accessibility,
simplicity, privacy and maintainability**.

## License

[GNU Affero General Public License, version 3](LICENSE.md), **no later versions**
(`SPDX-License-Identifier: AGPL-3.0-only`). Copyright (C) 2026 The PhysioBase Authors.

**In short:**

- ✅ You **may** use PhysioBase in your practice, study it, modify it and pass it
  on.
- ℹ️ If you run a **modified version** as a network service, the people using
  that service are entitled to the corresponding source code. Running the
  **unmodified** image is not affected by that clause.
- ❌ There is **no warranty**; a practice keeps responsibility for its data and
  for the clinical content (see [development status](#development-status) and
  [compliance](docs/compliance.md)).
- 📝 Contributions to this repository are published under the same license.

**Why AGPL and not a permissive license (MIT, Apache-2.0)?** PhysioBase is meant
to be run by practices or by an IT provider on their behalf. A permissive license
would allow a provider to take the code, improve it and offer it as a **closed
service** without giving anything back. The AGPL requires operators of modified
versions to offer corresponding source code to users interacting with those
versions over a network, under the conditions of the license. Commercial hosting
remains permitted.

Bundled third-party files keep their own licenses:
[Pico CSS](https://picocss.com) (`web/static/pico.min.css`) is MIT-licensed.
