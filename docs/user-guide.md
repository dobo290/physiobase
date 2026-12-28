# Usage & Features – Practice User Manual

**As of:** 28.12.2026 · **Version:** 0.34.0 · *Deutsch: [Bedienung & Features](bedienung.md) / [Wiki (DE)](Bedienung-und-Features)*

This manual explains the day-to-day usage of **PhysioBase** – organized by
workflow as a quick reference for therapists, reception staff, editors and
administrators. German labels are quoted where translations are still incomplete.

## Language and website preview

Select Deutsch, English or Nederlands at sign-in or in the footer. The choice
is stored in this browser, not in patient records. On a new installation use
the one-time code to create the first admin before opening access.

As an admin, open **Practice website** (`/admin/website`). The editable German
sample appears only when there is no homepage draft. Edit title, description,
cover or Markdown; after half a second the private preview updates without
saving. Use **Phone width** or **Open in new tab**. On narrow screens jump
between the editor and preview. Without JavaScript use **Refresh preview**.
Save a draft before switching pages or uploading images. Publish explicitly
after checking the text and legal pages. The public listener is optional.

---

## Contents

1. [Quick start, interface & shortcuts](#1-quick-start-interface--shortcuts)
2. [Roles & access rights – who can do what?](#2-roles--access-rights--who-can-do-what)
3. [Patients & patient record](#3-patients--patient-record)
4. [Assessments, body chart, tests & comparison](#4-assessments-body-chart-tests--comparison)
5. [Prescriptions, tariffs & billing](#5-prescriptions-tariffs--billing)
6. [Calendar, appointments, blocked times & notes](#6-calendar-appointments-blocked-times--notes)
7. [Home exercise handouts & patient summaries](#7-home-exercise-handouts--patient-summaries)
8. [Knowledge base, recall & notifications](#8-knowledge-base-recall--notifications)
9. [Account, passkeys & two-factor authentication](#9-account-passkeys--two-factor-authentication)
10. [Administration (`/admin`) at a glance](#10-administration-admin-at-a-glance)
11. [Quick FAQ: "How do I …?"](#11-quick-faq-how-do-i-)

---

## 1. Quick start, interface & shortcuts

### Top bar
- **Practice name / logo (left):** returns to the home page (`/`).
- **Knowledge search (center):** instant full-text search across the knowledge base (hidden for `reception`).
- **Bell icon (Notifications):** shows unread practice announcements and RSS items; click to open the dropdown, *Alle anzeigen* opens `/hinweise`.
- **Sun / Moon icon:** toggles light or dark mode per device.
- **Menu icon (`≡`):** collapses or expands the left sidebar (saved per device).

### Sidebar (left) & `+ Neu` quick dialog
Depending on your role, only permitted sections are shown (*Übersicht*, *Patienten*, *Befundsuche*, *Wissen*, *Tests*, *Termine*, *Handouts*, *Abrechnung*, *Recall*, *Neuigkeiten*, *Konto*, *Verwaltung*).
- **`+ Neu` (bottom of sidebar):** opens a compact modal from any page to create an **appointment** (*Termin*), a **blocked time** (*Sperrzeit*) or a **calendar note** (*Notiz*) without leaving your current screen.

### Home dashboard (`/`)
For therapists and admins, the home dashboard shows:
- **KPI strip:** *Termine heute* (appointments today), *Offene Verordnungen* (open prescriptions), *Offene Abrechnung* (open billing total) and *Fällige Recalls* (due recalls).
- **Day schedule**, **recently seen patients**, **due follow-up assessments** and **recently edited knowledge entries**.
- `reception` lands directly on the **Calendar** (`/kalender`), `editor` lands on the **Knowledge base** (`/wissen`).

### Keyboard shortcuts & quick gestures
| Screen | Shortcut / gesture | Action |
|---|---|---|
| Assessment editor (`/befund/{id}`) | **`Ctrl + S`** / **`Cmd + S`** | Save assessment immediately |
| Day view in calendar (`/kalender`) | **Right-click** or **long-press** on free space | Opens `+ Neu` dialog pre-filled with the clicked time, date and therapist |
| Day view in calendar (`/kalender`) | **Drag & drop** a block | Moves an appointment, blocked time or note to a new time / therapist column |
| Open menus / mobile sidebar | **`Esc`** | Closes context menu or mobile navigation drawer |
| Any page | **`+ Neu`** in sidebar | Create an appointment, blocked time or note directly |

---

## 2. Roles & access rights – who can do what?

PhysioBase enforces **four server-side roles**. Forbidden routes are not merely
hidden – they return `404`.

| Area / capability | `admin` | `user` (Therapist) | `reception` | `editor` (Editorial / Ops) |
|---|:---:|:---:|:---:|:---:|
| Dashboard KPIs (`/`) | ✓ | ✓ | — (→ Calendar) | — (→ Knowledge) |
| Patients – master data & archive | ✓ | ✓\* | ✓ | ✓ (via `/admin/patienten`) |
| Patients – clinical record (assessments, treatment log, prescriptions, documents, notes, summaries) | ✓ | ✓\* | **no** | **no** |
| Assessment search (`/befunde`), Recall (`/recall`), Billing (`/abrechnung`) | ✓ | ✓\* | **no** | **no** |
| Calendar, appointments, blocked times, notes | ✓ | ✓\* | ✓ | **no** |
| Knowledge base (`/wissen`) & handouts | ✓ | ✓ | **no** | ✓ (Knowledge base) |
| Website quick-push notices (holidays / opening hours) | ✓ | **no** | **no** | ✓ |
| Full administration (`/admin/*`, users, backups, exports, audit log) | ✓ | **no** | **no** | **no** |

*\*When **per-patient access rights** are enabled (see below), `user` accounts only see their assigned patients and active locum delegations.*

### Per-patient access rights & locum mode
Since version `0.31.0`, admins can enable strict per-patient scoping under `/admin/einstellungen#zugriffsrechte` or pin it via `PHYSIOBASE_PATIENT_ACCESS=assigned` (§ 203 StGB, ASVS V8.2.2):
- **Automatic ownership:** When a therapist creates a new patient record, they are automatically assigned to that patient.
- **Per-patient assignment / time-limited locum:** Admins manage direct assignments (*Zuständig*) and time-limited locum access (*Befristete Vertretung* with *Gültig bis*) right on the patient page (`/patient/{id}#zugriff`).
- **Team-wide substitution (vacation / sick leave):** Under `/admin/benutzer#vertretungen`, an admin can set a date range (*Von–Bis*) during which person A covers all directly assigned patient records of person B. Access expires automatically once the end date passes.
- **Field-level separation (ASVS V8.2.3):** `reception` and `editor` never receive clinical case notes (*Notizen*) or clinical counters and cannot overwrite them via POST.
- **Audit trail:** Every denied access attempt is recorded in the append-only audit log (`/admin/protokoll`).

---

## 3. Patients & patient record

### Patient list (`/patienten`)
- **Live search** by name or date of birth, ordered by most recently updated (8 entries per page with Previous/Next).
- Toggle between **active** and **archived** patients (completed treatments).
- **Import:** *Befunde importieren* imports `Befund_*.json` exports (from PhysioBase or the earlier standalone assessment page).

### Patient page (`/patient/{id}`)
All information for a patient lives on one structured page:
- **Assessments (*Befunde*)** – including a *Verlauf der Kernwerte* trend table once 2+ assessments exist (NRS, PSFS, pain sources).
- **Prescriptions (*Verordnungen*)** – open/closed status, remaining units, estimated gross value, direct *Termine planen* link.
- **Appointments (*Termine*)** – upcoming & past appointments, batch creation, patient calendar subscription with QR code.
- **Tests & questionnaires (*Tests*)** – latest results, trend sparklines & history.
- **Treatment log (*Behandlungsverlauf*)** – date, goal/interventions, notes/re-test; one-click *📝 Für Patient* summary creation per session.
- **Patient summaries (*Zusammenfassungen*)** – overall or per-session summaries for printing or email.
- **Documents (*Dokumente*)** – PDFs, scans and photos (multi-file upload; phones/tablets can capture photos directly).
- **Linked knowledge (*Wissen zum Fall*)** & **Home programmes (*Heimprogramme*)**.
- **Access rights & locums (*Zugriffsrechte & Vertretung*)** – visible to admins / when per-patient scoping is active.
- **Master data (*Stammdaten bearbeiten*)** – name, flexible DOB/age input (e.g. `1975` or `03.04.1975`), address, occupation, insurer, physicians, payer flags, email & explicit GDPR Art. 9 email consent checkbox, clinical notes.

### Concurrent edits (Optimistic locking)
If two users open and save the same patient, assessment, prescription or summary at the same time, PhysioBase prevents silent overwrites:
- The first save succeeds and increments the record version.
- The second save receives HTTP `409 Conflict` with a clear *Bearbeitungskonflikt* banner displaying the current state so changes can be reviewed and re-applied safely.

### 10-year retention guard & deletion (§ 630f Abs. 3 BGB)
- Clinical data (patients, assessments, treatment log, prescriptions, documents, summaries, test runs and patient-bound handouts) is protected against deletion for **10 years after the last documented treatment** by default (`PHYSIOBASE_RETENTION_YEARS`).
- The computed retention date is displayed inside the deletion panel. Use **Archive (*Archivieren*)** when treatment finishes.
- Only admins can perform an early override in justified cases (e.g. accidental duplicate) by entering a **mandatory reason**, which is recorded permanently in the audit log.

---

## 4. Assessments, body chart, tests & comparison

### Starting an assessment
- **`+ Erstbefund`:** creates a blank assessment using the practice's default form.
- **`+ Anderer Bogen`:** searchable picker for any installed form (e.g. physiotherapy ICF, occupational therapy, speech therapy).
- **`Re-Befund` / `+ Wiederbefund`:** duplicates an existing assessment so you only update what changed.

### Inside the assessment editor (`/befund/{id}`)
- **Top table of contents:** jumps to any section; filled sections are highlighted.
- **Specialty sections** (orthopaedics, neurology, internal medicine, gynaecology, urology, paediatrics) stay collapsed unless they hold data.
- **Body chart (*Körperschema*):**
  - Three modes: **Stamp (*Stempel*)** (customizable symbols via `/admin/symbole`), **Pain source (*Schmerzquelle*)** (auto-numbered `P1`, `P2`…), and **Freehand draw (*✏️ Zeichnen*)**.
  - Color picker, stamp size and **Undo / Redo** sit right above the body views.
- **Linking tests:** use *Test suchen und verknüpfen* to attach questionnaire/performance tests; totals and completeness are calculated automatically, and previous scores appear inline.
- **Saving:** click *Speichern* or press **`Ctrl + S` / `Cmd + S`**. Optionally enter a short *Änderungsgrund* (reason for change).

### Revision history (§ 630f Abs. 2 BGB), comparison, print & export
- **Immutable revisions:** Every content change writes the previous version to `befund_revisions` (author, timestamp, optional reason). Earlier revisions open read-only.
- **Comparison (`/patient/{id}/vergleich`):** compares any two assessments (default: earliest vs. latest). Matching table rows show numeric deltas (`Δ`), including **Neutral-Zero notation** (`0-5-100` → `0-0-125` displays `-5 / +25`).
- **Print view:** outputs only filled fields, body chart with symbol legend, optional treatment log and signature lines.
- **JSON export:** downloads `Befund_<Name>_<Date>.json`, which can be re-imported later.

### Standalone tests & history
- Under **Tests** on the patient page, attach tests, run them standalone (`/patient/{id}/test/{eid}`) and view SVG **progress charts** (`/patient/{id}/test/{eid}/verlauf`) with trend and clinical-relevance indicators once 2+ measurements exist.

---

## 5. Prescriptions, tariffs & billing

### Managing prescriptions (`/rezept/{id}`)
From the patient page under **Verordnungen**, create prescriptions for any enabled profession (Physiotherapy, Occupational Therapy, Speech Therapy) or as a **Free prescription (*Freie Verordnung*)**:
- **Kinds:** `GKV` (statutory), `Privatverordnung` (private) or `frei` (free, no copay/start deadline).
- **Blankoverordnung** (physiotherapy): leave units open and record billable diagnostic measures separately.
- **GKV start deadlines:** computed automatically from issue date + urgency (**28 days** standard, **14 days** urgent).
- **Measures & tariff snapshots:** selected from the active GKV or private rate list; prices are snapshotted per prescription so later tariff updates never alter historical records.
- **Schedule from prescription:** clicking *Termine planen* pre-fills treatment type, inferred duration, payer, house-visit location, measures and last therapist on the patient page.
- **Units & closure:** completed appointments count automatically against prescribed units. Closing early requires a closure reason and explicit confirmation if planned appointments remain.

### Billing overview (`/abrechnung`)
- Filterable overview of all prescriptions by status (**all**, **open**, **billed**, **paid**) with gross totals.
- Record invoice references per prescription (invoice number, date, payer, gross, copay, status), mark invoices as **paid (*bezahlt*)** or **cancel (*stornieren*)**.
- **Printable billing summary (`/rezept/{id}/abrechnung/druck`):** clean printout of delivered sessions and totals.

---

## 6. Calendar, appointments, blocked times & notes

### Views (`/kalender` & `/termine`)
- **Day view:** one column per therapist, 20-minute time grid, hover highlights the time span. Direct links open the patient record, latest assessment (hidden for `reception`) and linked prescription.
- **Week view:** 7-day grid including all-day cards.
- **Filters:** filter by therapist (*Nur meine Spalte* when your user account is linked to a team profile in `/admin/benutzer`) and by location.
- **Print view (`/kalender/druck`):** clean daily/weekly schedule printout.

### Creating, moving & completing appointments
- **Quick create:** via `+ Neu`, `+ Termin` or **right-click / long-press** on free space in the day view.
- **Batch & series entry:** create multiple appointments at once (e.g. `6×` every `7` days for a prescription) on the patient page or `/termine`.
- **Per-measure units:** when linked to a prescription, each selected measure can carry its own unit count (e.g. `2× KG + 1× Wärme`).
- **Qualification & conflict checks:** for licence-requiring payers (GKV/BG/Bundeswehr), booking filters to qualified therapists (or warns clearly when none holds a valid certificate). Overlaps with other appointments or blocked times are flagged before saving.
- **Status:** cancel/uncancel appointments, or mark past appointments as **completed (*durchgeführt*)**. Completed appointments are billing-relevant and cannot be deleted.

### All-day entries, blocked times & notes
- **Blocked times (*Sperrzeiten*):** single- or multi-day all-day ranges (holidays, training, meetings) appear as a banner above the day plan and trigger overlap warnings.
- **Calendar notes (*Notizen*):** non-blocking reminders without a patient (e.g. *"order prescription"*), optionally linked to a therapist.

### Patient calendar subscription (`.ics` & QR code)
- On the patient page under **Termine**, each patient has a secret subscription link (`webcal://` / `.ics`) plus a scannable **QR code**.
- New appointments, changes and cancellations sync automatically to the patient's phone calendar.
- **Privacy:** the feed contains only times, treatment type, therapist, location and appointment note – **no diagnoses and no patient name**. *Link erneuern* immediately revokes the old link.

---

## 7. Home exercise handouts & patient summaries

### Home programmes / handouts (`/handouts` & `/handout/{id}`)
- Pick exercises from the knowledge base, add **dosage** and personal notes, reorder items and print/save as **A4 PDF**.
- **One-click templates:** handouts without a patient binding automatically serve as reusable **templates**. On any patient page under *Heimprogramme*, choose a template in *Aus Vorlage übernehmen …* to copy all exercises and dosages in one click.

### Patient summaries (`/zusammenfassung/{id}`)
- Two kinds: **Overall summary (*Gesamtzusammenfassung*)** on the patient page and **Session summary (*📝 Für Patient*)** from any treatment-log row.
- Both start as an editable **Markdown draft** assembled from assessment data, goals, exercises, progress and next appointment.
- **Internal notes with `✎`:** any line starting with `✎` is a reminder for the therapist and is **never printed or emailed** (empty sections are stripped too).
- **Email delivery:** available when SMTP is configured, a valid patient email address is stored and **email consent** is ticked in master data. Every send attempt is logged with timestamp, recipient and status.

---

## 8. Knowledge base, recall & notifications

### Knowledge base (`/wissen`)
- Five entry types: **Condition (*Krankheitsbild*)**, **Test / Assessment**, **Exercise (*Übung*)**, **Treatment protocol (*Behandlungsprotokoll*)** and **Note (*Notiz*)**.
- **Full-text search (FTS5):** supports prefix matching and diacritic folding (`knie` matches *Kniegelenk*, `ubung` matches *Übung*), filterable by type and body region.
- Supports Markdown, media uploads (images, videos, PDFs), references, cross-links between entries and structured questionnaire definitions for tests.
- **Built-in assessments:** 13 free evidence-based instruments (incl. Berg Balance Scale, Mini-BESTest, TUG, 10 m walk test, 6-minute walk test, 30-second chair stand, 5×STS, SPPB, PSFS) with instructions, cut-offs and citations.

### Assessment search (`/befunde`)
- Full-text search across assessments of active (and accessible) patients covering diagnoses, free-text fields, titles and names.

### Recall list (`/recall`)
- Collects on one page:
  1. **Due follow-up measurements** (configurable day threshold, excluding patients with an upcoming appointment),
  2. **Prescriptions needing action** (approaching/overdue start deadline or ≤ 2 remaining units),
  3. **Expiring team certificates** (admins only, 60-day window).

### Notifications (`/hinweise`)
- Groups practice notices and subscribed RSS/Atom feed items by date and source.
- Read state is tracked per user (*Alle als gelesen markieren* or individually on click).

---

## 9. Account, passkeys & two-factor authentication

Under **Account (`/konto`)**, every user manages their own credentials:
- **Passkeys:** passwordless sign-in via fingerprint, Face ID or device PIN (requires HTTPS via `PHYSIOBASE_BASE_URL`). A passkey counts as strong multi-factor auth on its own.
- **Two-factor authentication (TOTP):** QR-code setup for any RFC 6238 authenticator app (Aegis, Bitwarden/Vaultwarden, 1Password, Google Authenticator …). Activation displays **8 single-use recovery codes** once – store them safely! Admins can reset lost 2FA under `/admin/benutzer/{id}`.
- **Mandatory MFA:** if the practice enables `PHYSIOBASE_REQUIRE_MFA=1`, accounts without a second factor are restricted to `/konto` until TOTP or a passkey is enrolled, and cannot disable their last active factor.
- **Password change:** minimum 10 characters; common/trivial passwords are rejected. Changing your password or clicking **Log out (*Abmelden*)** immediately invalidates sessions on **all** devices.

---

## 10. Administration (`/admin`) at a glance

| Area | Path | Purpose |
|---|---|---|
| **All patients** | `/admin/patienten` | Complete directory including archived records (also for `editor`). Admins only: **GDPR ZIP export** (`/admin/patient/{id}/export`, Art. 15/20 GDPR). |
| **Audit log** | `/admin/protokoll` | Immutable append-only log of reads, changes, deletions/overrides, exports, access grants/revokes, denied patient access and backup/restore drills. |
| **Users & passkeys** | `/admin/benutzer` | Create users (recommended: leave password empty for a **24 h single-use setup link**), assign roles & therapist profiles, review 2FA/passkeys, end sessions, manage **Team substitutions (Locum)**. |
| **Team & qualifications** | `/admin/team` | Team profiles (base profession, academic title, weekly hours, vacation entitlement), vacation/absence tracker (with optional calendar blocks), certificate uploads, **GKV Anlage 7 matrix**, treatment types & payer licence rules. |
| **Settings** | `/admin/einstellungen` | Practice name, logo (SVG/PNG/WebP/JPG), enabled prescription professions, **per-patient access mode**, all patient-facing print/email/appointment texts with placeholders (`{praxis}`, `{name}`, `{datum}`, `{adresse}`). |
| **Practice website** | `/admin/website` | Optional public website (`PHYSIOBASE_SITE_PORT`): 9 pages, 16 modules, draft/preview/publish, image library, hero images, design/CSS, contact form, opt-in consent statistics. |
| **Website quick-push** | `/admin/website/aktuelles` | Publish live holiday banners, notices or updated opening hours in one step (for `admin` & `editor`). |
| **Notifications** | `/admin/hinweise` | Publish practice announcements and subscribe external HTTPS RSS/Atom feeds (refreshed every 6 hours). |
| **Assessment forms** | `/admin/formulare` | Choose the default assessment form, install additional JSON forms (file upload or HTTPS URL), remove unused forms. |
| **Tariffs & prices** | `/admin/tarife` | Maintain versioned GKV tariff updates, supplementary items, private price lists and separately versioned copayment rules. |
| **Backups** | `/admin/backup` | On-demand verified `VACUUM INTO` backups, per-snapshot **"Restore testen"** isolated restore drill (`PRAGMA integrity_check` + `foreign_key_check` + SHA-256), download and offline restore instructions (`physiobase restore`). |
| **Body-chart symbols** | `/admin/symbole` | Customize built-in body-chart symbols and add custom stamp symbols. |

---

## 11. Quick FAQ: "How do I …?"

- **How do I onboard a new team member securely?**
  Go to `/admin/benutzer`, enter username and role, and **leave the password field empty**. Send the generated **24-hour single-use setup link** – the person sets their own passkey or password on their own device. Optionally create a team profile in `/admin/team` and link it on the user page (enables *Nur meine Spalte*).
- **How do I apply an exercise handout template to a patient?**
  Create a general handout under `/handouts` (no patient selected). On the patient page under *Heimprogramme*, pick it in **Aus Vorlage übernehmen …** and click *Übernehmen*.
- **Why can't I delete a patient or an assessment?**
  The 10-year statutory retention period (§ 630f Abs. 3 BGB) automatically blocks premature deletion. Use **Archive (*Archivieren*)** when treatment ends. For genuine entry errors, an admin can use the documented override with a mandatory reason.
- **Why did saving show "Bearbeitungskonflikt" (409 Conflict)?**
  Someone else (or another open browser tab) saved the same record in the meantime. Review the refreshed record shown on screen and re-save your changes.
- **How do I cover a colleague when per-patient access rights are enabled?**
  An admin adds a team substitution under `/admin/benutzer#vertretungen` for the date range (*Von–Bis*), or grants time-limited access to an individual patient on `/patient/{id}#zugriff`.
- **How do I verify my backups actually restore cleanly?**
  Under `/admin/backup`, click **Restore testen** next to any snapshot. PhysioBase restores the file into an isolated temporary folder and checks integrity, foreign keys, schema version and record counts without touching the live database.
- **Why don't my `✎` lines appear on the printed summary?**
  By design: lines starting with `✎` are private reminders for the therapist and are automatically stripped from printouts and patient emails.
