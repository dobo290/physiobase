# Data protection and medical requirements – current state and open points

**As of:** 20.12.2026 · Version 0.31.2

This document collects which data protection and medical requirements apply to a
physiotherapy practice, **what PhysioBase covers technically**, and **what is still
missing**. It is a technical checklist for the practice, its IT and an auditor –
**not legal advice**. The legal assessment (legal basis, record of processing,
DPIA, incident process) stays with the practice.

Under the GDPR the **practice** is the controller, not the project. PhysioBase is
software the practice operates: the application vendor has no access to the data,
and the software has no telemetry or vendor cloud service. If the practice chooses
an external hosting provider, that provider may have technical access to the host
and must be assessed separately (including an Art. 28 agreement where applicable).

---

## 1. Legal framework

| Law | Requirement | Affects the software |
|---|---|---|
| **Art. 5 GDPR** | Principles: purpose limitation, data minimisation, accuracy, storage limitation, integrity | Data model, deletion concept, export |
| **Art. 6, 9 GDPR** with § 22 BDSG | Legal basis, health data as a special category | Documenting the legal basis (practice), no disclosure by the software |
| **Art. 12–22 GDPR** | Data subject rights: access, rectification, erasure, restriction, portability | Access/export, correction, deletion guard |
| **Art. 25 GDPR** | Data protection by design | self-managed architecture, no vendor backend or telemetry; hosting must still be assessed per deployment |
| **Art. 28 GDPR** | Processor agreements | only relevant with external hosting/backup |
| **Art. 30 GDPR** | Record of processing activities | template in section 5 |
| **Art. 32 GDPR** | State of the art: confidentiality, integrity, availability, resilience | access control, backups, encryption |
| **Art. 33/34 GDPR** | Reporting a breach within 72 hours | logs, documented process |
| **Art. 35 GDPR** | Data protection impact assessment for high risk | documented screening |
| **§ 630f BGB** | Documentation duty, **retention for 10 years** | retention period, deletion guard |
| **§ 630g BGB** | Patient's right to inspect the record | printouts, access/export |
| **§ 630h BGB** | Burden of proof when documentation is missing | completeness, immutability |
| **§ 203 StGB** | Professional secrecy | access restriction, roles |
| **SGB V, Heilmittel-Richtlinie, § 125 SGB V** | Prescription, service description, billing | prescriptions, catalogues, billing |
| **MDR (EU 2017/745)** | Medical device classification | scope in section 6 |
| **EU AI Act** | Obligations for AI features | no AI features today |

---

## 2. What is covered today

| Area | Implementation in PhysioBase |
|---|---|
| **Access control** | sign-in with password (minimum 10 characters with common-password blocklist) or passkey, TOTP with single-use recovery codes, signed session cookies verified against the database, optional sliding idle session timeout (`PHYSIOBASE_IDLE_TIMEOUT`); `PHYSIOBASE_REQUIRE_MFA=1` enforces TOTP or passkey for **all** user accounts (off by default, `/konto` remains reachable for enrollment); `PHYSIOBASE_ADMIN_STRONG_AUTH=1` additionally requires a 15-minute step-up confirmation for Admin accounts |
| **Roles & per-patient access** | `admin`, `user` (therapist), `reception` (scheduling & patient master data) and `editor` (knowledge base, patient master-data directory and website live notices); field-level separation hides and protects clinical notes/counts from `reception`/`editor`; opt-in **per-patient access rights and locum mode** (`PHYSIOBASE_PATIENT_ACCESS=assigned` or `/admin/einstellungen`) restricts therapists to assigned patients and active time-limited substitutions, returning 404 and logging denied access to `audit_log` |
| **Brute-force protection** | limited concurrent bcrypt checks, delay after a failed attempt |
| **Transport & caching** | runs behind an HTTPS proxy (Caddy), `Secure` cookies and HSTS when the base URL is `https://`, strict content security policy without inline scripts, `Cache-Control: private, no-store` and `Pragma: no-cache` on authenticated HTML/JSON responses |
| **Data location** | one SQLite file plus media/documents in the configured data directory; no vendor backend, telemetry or cloud API. With provider hosting, the host operator's access and contract are a separate practice responsibility |
| **File access** | media and documents are only served to signed-in users and never cached publicly |
| **Integrity** | foreign keys with cascades, versioned migrations (32), optimistic locking (`version` counters + HTTP 409 on `patients`, `befunde`, `prescriptions`, `summaries`), tests including migration and backup/restore tests |
| **Availability** | consistent SQLite snapshots (`VACUUM INTO`) at startup, every 24 hours and on demand via `/admin/backup` (verified with `PRAGMA integrity_check`, in-UI isolated restore drill `"Restore testen"` with `PRAGMA foreign_key_check` & SHA-256, CLI `physiobase restore-check`/`restore`, admin-only download, audit-logged), with configurable rotation; database in WAL mode. Rehearsed on real backup copy via `tests/run-restore-drill.sh` |
| **Demo** | separate instance without real data, reset on logout; visitor statistics only with consent |
| **Build and supply chain** | Forge CI runs format, vet, lint, `govulncheck`, race/shuffle tests, fuzzing, reproducible build and Trivy image scan; GitHub runs CodeQL, Dependabot and secret scanning |
| **Deletion** | explicit delete action with confirmation; the cascade also removes assessments, sessions and documents; otherwise archiving (`archived`) keeps the data |

---

## 3. Compliance roadmap

This document **is** the compliance roadmap: open items come first, followed by
everything already covered under **Already done**, each with status, priority
and the roadmap marker used in `ROADMAP.md`. Nothing is deleted automatically –
the law sets a minimum retention, not an expiry date.

### Open items

- [ ] **Consent management** *(mid term)* – consents with purpose, date, scope and
      withdrawal (e-mail, photos, messengers, recordings). **Today:** only the
      e-mail consent flag in the patient record. Art. 6, 7, 9.
- [ ] **Backup and restore in the UI** *(mid term; on-demand backup, integrity check, download and in-UI restore drill delivered in 0.30.0–0.31.1; live in-UI overwrite restore & off-site sync remain open)* – `/admin/backup` lists existing SQLite snapshots, triggers an on-demand `VACUUM INTO` snapshot, runs an isolated restore drill (`PRAGMA integrity_check` + `PRAGMA foreign_key_check` + counts + SHA-256, audit-logged), and downloads snapshots admin-only (`private, no-store`). Offline restore is guided via `physiobase restore-check` / `physiobase restore` (automatic pre-restore safety copy) and rehearsed via `tests/run-restore-drill.sh`. **Still open:** off-site copies remain a host responsibility (tracked in `docs/hosting.md`). Art. 32(1)(b), (c).
- [ ] **Opt-in encryption** *(long term)* – encrypted database and media
      (passphrase at start), encrypted backups, optional field-level encryption.
      **Today:** no encryption at rest, backups unencrypted. Art. 32(1)(a).
- [ ] **Smart home controls** *(mid term, with the interoperability roadmap)* – no
      personal data involved: PhysioBase reads device states and sends switch commands,
      the smart home system sees only the entity. Credentials (long-lived tokens) are
      stored server-side and belong in the credential inventory, rotated when staff
      changes. The entity allow-list keeps it to what the practice deliberately
      released.
- [ ] **Mobile clients** *(long term, with the mobile roadmap item)* – a phone is a
      second processing location: tokens in Keychain/Keystore, encrypted offline
      cache excluded from cloud backups, remote logout through the session version,
      no analytics or crash SDKs, a "clear local data" action, and a documented
      procedure for a lost device (Art. 32, Art. 33 if data was accessible).
- [ ] **Retention and deletion concept per data type** *(long term)* – rules for
      assessments, documents, e-mails and logs, not only for patients.
      Art. 5(1)(e).

### Already done

- [x] ~~**Per-patient access rights, locum mode & field-level separation** *(delivered in 0.31.0)* – opt-in per-patient scoping (`PHYSIOBASE_PATIENT_ACCESS=assigned` or `/admin/einstellungen`), direct/time-limited patient assignments (`/patient/{id}#zugriff`), team-wide time-limited substitutions (`/admin/benutzer#vertretungen`), automatic assignment for newly created patients, IDOR protection across all patient-owned child resources with `404` + append-only `denied` audit log entry, and server-side field-level separation protecting clinical notes and counts from `reception` and `editor`. Art. 32, § 203 StGB.~~
- [x] ~~**Optimistic locking & mandatory MFA** *(delivered in 0.31.0–0.31.1)* – version counters on `patients`, `befunde`, `prescriptions` and `summaries` prevent silent lost updates (HTTP `409 Conflict`); `PHYSIOBASE_REQUIRE_MFA=1` enforces TOTP or passkey for all accounts with an enrollment gate on `/konto`. Art. 32 GDPR, ASVS V2.3.4 & V6.3.3.~~
- [x] ~~**Privacy notice and incident process** *(delivered in 0.30.0)* – German templates in the repository ready to be customised by the practice: patient privacy notice under Art. 13 GDPR ([docs/datenschutz-patienten.md](datenschutz-patienten.md)) and 72-hour data-breach response process and incident log template under Art. 33/34 GDPR ([docs/vorfall-prozess.md](vorfall-prozess.md)). The website privacy page is also generated directly from the website settings.~~
- [x] ~~**Public website duties** *(implemented in 0.29.0–0.29.1)* – Impressum
      (§ 5 DDG, § 18(2) MStV), a privacy page for the website itself, no external
      fonts/CDNs, and a processing agreement with the provider that publishes the
      site. Visitor statistics are allowed only with **prior consent** (§ 25 TDDDG,
      Art. 6(1)(a) GDPR): first-party cookie, banner with an equally easy reject,
      counting starts after acceptance, daily-rotating hash instead of an IP,
      30-day retention. The privacy page is generated from the same settings so the
      text cannot diverge from what the software actually does. The contact form
      carries a note that medical details do not belong there; messages are sent by
      e-mail and not stored in the database.~~
- [x] ~~**Ten-year retention for medical records** – implemented. Every patient
      shows the retention date; deleting before it is blocked. An admin can
      override with a mandatory reason, which is logged. § 630f Abs. 3 BGB.~~

      **How the date is computed:** the retention period starts with the **last
      documented treatment** – the latest date found across all eight clinical
      sources: assessments (`befunde`), treatment log (`sessions`), appointments,
      prescriptions, documents, summaries, test results (`test_runs`) and
      patient-bound handouts.
      `PHYSIOBASE_RETENTION_YEARS` sets the period (default `10`, `0` disables the
      guard). § 630f Abs. 3 BGB: "Der Behandelnde hat die Patientenakte für die
      Dauer von zehn Jahren nach Abschluss der Behandlung aufzubewahren, soweit
      nicht nach anderen Vorschriften eine andere Aufbewahrungsfrist bestimmt
      ist."

      **Why the guard overrides an erasure request:** Art. 17 Abs. 3 lit. b DSGVO
      excludes erasure when processing is necessary for compliance with a legal
      obligation; lit. e excludes it for the establishment, exercise or defence of
      legal claims. The documented admin override exists for the case where the
      practice has established that no retention duty applies (for example a
      record created in error, or a patient who was never treated).

      **Limits of this implementation:** the guard covers **deletion**;
      alterations to assessments are tracked separately by revision-safe
      assessment storage below (§ 630f Abs. 2 BGB). Longer periods from other
      rules – for example § 199 Abs. 2 BGB (30 years for claims based on injury
      to body or health) or professional codes of the Länder – are not modelled
      and must be assessed by the practice.
- [x] ~~**Deletion log** – implemented. Append-only `audit_log` table (migration
      19) with database triggers that reject `UPDATE` and `DELETE`, so entries
      cannot be altered afterwards. Deletions of patients, prescriptions,
      appointments, assessments and documents are recorded with user, timestamp and
      a short description; readable at `/admin/protokoll`. An early deletion under
      the retention override carries its mandatory reason into the log entry.~~

      **Retention of the log itself:** entries document changes to a patient
      record and therefore share that record's retention period. They are **not**
      deleted automatically. Once a period has expired, purging requires a
      documented administrative step outside the application – the triggers
      deliberately block `DELETE` so that no routine code path can erase history.
      This is a conservative choice; a shorter, explicitly justified period for
      purely operational entries is not implemented.
- [x] ~~**Audit log** – implemented for changes and reads. Recorded: prescription
      create/update/close, assessment saves, patient record opens (one entry per
      opened record, not per sub-page), and all deletions listed above.
      Art. 5(2), 32.~~

      **Still open:** the remaining entity types (knowledge base, handouts,
      settings), and read logging for assessments and documents individually.
- [x] ~~**Revision-safe assessment storage** – implemented. § 630f Abs. 2 BGB:
      "Berichtigungen und Änderungen von Eintragungen in der Patientenakte sind nur
      zulässig, wenn neben dem ursprünglichen Inhalt erkennbar bleibt, wann sie
      vorgenommen worden sind. Dies ist auch für elektronisch geführte
      Patientenakten sicherzustellen." Each save writes the previous content to
      `befund_revisions` (migration 20) with author, timestamp and an optional
      reason; revisions are listed on the assessment page and readable one by one.
      A database trigger rejects `UPDATE` on revisions. No revision is written when
      nothing changed.~~

      **Still open:** prescriptions are not yet revision-tracked (relevant once
      formal GKV electronic billing starts). Assessment revisions are included in
      the patient data export below.
- [x] ~~**Patient data export** – implemented. `/admin/patient/{id}/export` lets an
      admin choose the parts (master data, assessments incl. earlier revisions,
      treatment log, appointments, prescriptions, tests, summaries, documents with
      the original files, audit log) and downloads them as one ZIP with a README.
      Every export is written to the audit log. Art. 15, 20 DSGVO.~~

      **Still open:** the ZIP contains raw JSON, not a human-readable PDF summary;
      and there is no self-service export for the patient without an admin.

- [x] ~~**Deletion guard covers all retention-relevant clinical data** – patients,
      assessments, treatment-log entries, prescriptions and documents are all
      checked against the retention date before deletion.~~ The guard is deliberate:
      appointment, note and block deletion stay possible, because those are
      scheduling data rather than treatment documentation, and completed
      appointments cannot be deleted at all.

- [x] ~~**Deletion and audit entry are transactional** – `DeletePatientAudited`,
      `DeleteBefundAudited`, `DeleteSessionAudited`, `DeletePrescriptionAudited`,
      `DeleteDocAudited` and `DeleteSummaryAudited` write the deletion and its audit
      row in one transaction. A crash between them can no longer leave an
      unrecorded deletion.~~

- [x] ~~**Early deletion is admin-only on the server** – the override is checked
      against the session role, not just hidden in the template.~~

- [x] ~~**Compliance documentation in the repository** – `docs/compliance.md`
      lists the legal framework, what the software covers, the gaps below, the
      practice's own duties, a record-of-processing template, the MDR scope and an
      audit checklist~~
- [x] ~~**Demo without real data** – separate instance, reset on logout, visitor
      statistics only with consent~~
- [x] ~~**No telemetry, no cloud** – all data stays on the practice's server, no
      external calls in normal operation (Art. 25)~~

#### Migration 18 incident (found 03.12.2026)

Migration 18 rebuilt the `prescriptions` table to relax a `CHECK` constraint. SQLite
performs an implicit `DELETE` on `DROP TABLE`, which fired the `ON DELETE CASCADE`
on `prescription_measures` and the `ON DELETE SET NULL` on
`appointments.prescription_id`. On the live database this **deleted one prescription
measure**; it was restored from the 07:35 backup.

Fixed by running such migrations with `PRAGMA foreign_keys=OFF` around the rebuild,
as SQLite documents, plus a `foreign_key_check` before commit. A regression test
(`TestMigration18KeepsDependentData`) creates a prescription with a measure and an
appointment link, runs all migrations, and asserts that both survive.

Lesson for future migrations: any table rebuild must be registered in
`fkOffMigrations` in `internal/database/database.go`.

## 4. Tasks of the practice (not of the software)

The software cannot replace these:

1. **Record the legal basis** for each processing operation (treatment, billing, legal duties).
2. **Keep a record of processing activities** (section 5) up to date.
3. **Document the DPIA screening**; run a full DPIA when the risk is high.
4. **Sign processor agreements** with everyone who can see data (hosting, backup, IT maintenance, tax advisor with data access).
5. **Manage access**: who has an account, who may administer, who gets deactivated.
6. **Device and network security**: disk encryption, screen lock, no access from outside without VPN, router and Wi-Fi maintenance.
7. **Incident process** for data breaches including the 72-hour deadline and who is reachable.
8. **Train staff** (confidentiality, passwords, handling printouts).
9. **Manage credentials**: password manager for everyone (recommended: Vaultwarden,
   self-hosted), second factor on every account with access to health data, and a
   written list of who holds which account. `PHYSIOBASE_ADMIN_STRONG_AUTH=1` covers
   Admin accounts only; it does not enforce a second factor for every `user` account.
   On staff changes: deactivate the account and rotate what the person could reach.
10. **Organise retention**: what still exists after ten years, and where (paper,
    e-mails, calendar)?
11. **Appoint a data protection officer** once the legal thresholds are met.

---

## 5. Template: record of processing activities

| Field | Example (adjust to your practice) |
|---|---|
| Processing activity | Patient treatment and documentation |
| Controller | Practice name, address, contact |
| Purposes | Treatment, documentation, billing, proof of information given |
| Data categories | Master data, health data (assessments, measurements, photos), prescriptions, invoice data |
| Data subjects | Patients, and relatives where relevant |
| Legal basis | Art. 9(2)(h) GDPR with § 22 BDSG; § 630f BGB; SGB V |
| Recipients | Payers, prescribing physicians, billing service if used |
| Third-country transfer | none (no cloud service) |
| Retention | ten years after the last treatment, then deletion |
| Technical measures | see section 2 of this document |

---

## 6. Medical device scope (MDR)

PhysioBase **documents** and **bills**; it does not diagnose, does not propose
treatment and does not raise alarms. Following the EU Commission's demarcation
(MDCG 2019-11), pure documentation software is therefore **not a medical device**.

That assessment has to be repeated as soon as features arrive that

- interpret assessments automatically or suggest treatments,
- monitor measurements against limits and notify,
- contain AI-based analysis or decision support.

The roadmap has no such feature planned; should one come, an MDR and AI Act review
belongs to it.

---

## 7. Checklist for an audit

- [ ] Record of processing activities exists and matches the practice
- [ ] Legal bases documented (treatment, billing, legal duty)
- [ ] Privacy notice is handed to patients
- [ ] Consents (e-mail, photos) are documented per patient and can be withdrawn
- [ ] Retention periods are known; deletion only happens after a check and is logged
- [ ] Access accounts complete, old accounts deactivated, admin access restricted
- [ ] Second factor active for every account with access to health data
- [ ] HTTPS in use, remote access only through a VPN
- [ ] Backups run daily, a restore has been **rehearsed once**
- [ ] Incident process for data breaches known and reachable
- [ ] Processing agreements exist with every service provider that can see data
- [ ] DPIA screening documented (result and reasoning)

---

## 8. Relation to the roadmap

This document is the **compliance roadmap**; `ROADMAP.md` only points here for the
data protection and medical part. Priorities (`next`, `mid term`, `long term`) use
the same scale as the main roadmap, so both stay readable side by side.

Items that are already covered are listed under "Already done" in section 3. New
legal requirements are added here first, then implemented as part of a release.
