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

PhysioBase uses **Go**, **SQLite**, server-rendered pages and minimal JavaScript.
Data is kept in a local database and associated media and document files. Core
functionality does **not** require a vendor account, proprietary backend or
permanent internet connection. Optional external services, such as SMTP, have their
own requirements. The current user interface is in German.

![Assessment with body chart](docs/preview-befund.png)

## Development status

**Pre-1.0 (alpha) — under active development.**

> ⚠️ PhysioBase has not undergone extensive clinical field testing. Retention,
> deletion protection, revision-safe assessments, an audit log and a complete
> patient export are implemented, but **per-case access rights, a tested
> restore procedure and the billing workflow are still open**. **Evaluate with
> fictional patient data**; the current version is **not recommended** as the sole
> authoritative clinical record for real patients.

Consult [compliance](docs/compliance.md), [hosting](docs/hosting.md) and
[clinical content](docs/clinical-content.md) for the current limitations.

## Try PhysioBase

- **[Public demo](https://physiobase.gpl-nas.de)** — username `admin`, password
  `demo1234`. Use **fictional information only**. Demo data is reset on logout
  or via “Demo zurücksetzen”; uploads and email are disabled.
- **[Feedback and suggestions](https://feedback.gpl-nas.de/feedback)** — no
  account required; feedback appears in [FEEDBACK.md](FEEDBACK.md).
- **[Local installation](docs/installation.md)** — published container image or
  build from source.

![Pulls](https://feedback.gpl-nas.de/pulls.svg)

![Knowledge base](docs/preview-wissen.png)

## Current functionality

- **Clinical knowledge base** — searchable collection of conditions, tests,
  exercises and treatment protocols, with references and attachments.
- **ICF-oriented assessments** — patient records, body charts, treatment logs,
  reassessments and comparisons.
- **Outcome measures** — assessment entries and test results, subject to
  clinical and licensing review.
- **Exercise handouts & summaries** — print views, editable patient summaries
  and optional SMTP delivery.
- **Appointment management** — calendar, subscriptions and practice overview.
- **GKV and private prescriptions** — initial prescription management with
  tariff snapshots and linked appointments (full billing not yet implemented).
- **User accounts** — passkeys, optional TOTP, practice settings, imports and
  database snapshots.

See the [detailed feature reference](docs/features.md) for the full list.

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

## Documentation

| Topic | Document |
| --- | --- |
| Current features | [Feature reference](docs/features.md) |
| Project plans and priorities | [Roadmap](ROADMAP.md) |
| Personal motivation | [MOTIVATION.md](MOTIVATION.md) |
| Philosophical background and naming | [docs/naming-and-philosophy.md](docs/naming-and-philosophy.md) |
| Installation | [Installation and commands](docs/installation.md) |
| Environment variables | [Configuration](docs/configuration.md) |
| Technical architecture | [Architecture](docs/architecture.md) |
| Hosting and operation | [Hosting](docs/hosting.md) |
| Security safeguards | [Security and deployment](docs/security.md) |
| Security assurance | [Assurance report](docs/security-assurance-report.md) · [ASVS matrix](docs/asvs-matrix.md) |
| Data and recovery | [Data and backups](docs/backups.md) |
| Regulatory requirements and gaps | [Compliance](docs/compliance.md) |
| Clinical sources and review | [Clinical content](docs/clinical-content.md) |
| AI-assisted development | [Transparency on AI use](#transparency-on-ai-assisted-development) |
| Development and tests | [Development](docs/development.md) |
| Contributing | [Contribution guidelines](CONTRIBUTING.md) |
| Reporting vulnerabilities | [Security policy](SECURITY.md) |

## Quick start

For a local evaluation with **fictional data**, pull the published image:

```sh
podman pull forge.gpl-nas.de/physiobase:latest
```

See [installation](docs/installation.md) for initialization, password setup and
startup commands. For hosting and network security, follow [hosting](docs/hosting.md).

## Transparency on AI-assisted development

This project was written with **AI coding assistance**: Claude by Anthropic, a
large language model, working through the pi coding agent. The model wrote most
of the code, the tests and this README, and drafted the initial clinical content.

The **maintainer** is a state-certified masseur and physiotherapist trained in
Germany. They chose the features, set the clinical direction (for example an
ICF-oriented evidence-based assessment with red/yellow-flag screening and outcome
measures) and are responsible for the clinical content.

Before this Go rewrite the maintainer built and used the same tool for **more than
two years** as a plain HTML/JavaScript application, written **entirely without AI
assistance**. The conversion into this Go project — data model, server-rendered
pages, migrations, tests and documentation — was done with AI support.

> **AI-generated code and clinical content require review and validation.**
> The application does **not** currently use generative AI for clinical
> decision-making or normal patient data processing.

See [clinical content](docs/clinical-content.md) and [compliance](docs/compliance.md)
for the current limitations, review status and regulatory requirements.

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
