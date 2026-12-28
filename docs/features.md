# Features

- **Languages:** German default, English and Dutch for login, two-factor
  sign-in, first setup and selected navigation, dashboard and website controls.
  For contributors: add German label keys with English and Dutch values to
  `internal/web/language.go`, call `{{$.Lang.T "Label"}}` in templates and
  verify all three locales. Never translate user-entered clinical content.
- **First start:** browser-based password admin creation with a one-time code
  or unattended environment bootstrap. No database migration is needed.
- **Website editing:** editable sample homepage for new drafts, automatic
  private preview, phone-width toggle and full-tab preview. A separate
  optional Caddy service serves custom files from `public-site/`.

- **Knowledge base**: conditions, tests/assessments, exercises, treatment
  protocols and notes. Markdown content, tags, body regions, images, videos
  and PDFs, source references, and links between entries.
- **Included assessment entries** (see [clinical content and review status](../README.md#clinical-content-and-review-status) for limitations and licensing): Berg Balance Scale,
  Mini-BESTest, Functional Ambulation Categories, Trunk Control Test, Timed Up and
  Go, 10 m walk test, 6-minute walk test, 30-second chair stand, five times sit to
  stand, 4-stage balance test, functional reach, SPPB and the Patient-Specific
  Functional Scale – each with scale, scoring notes, cut-offs
  and reference. Anything that needs a licence, registration or training (DEMMI,
  DGI, FGA, TIS, most PROM questionnaires) is added by the practice itself; original
  forms always stay with the practice. `physiobase seed-assessments` adds the entries
  to an existing database.
- **Search**: full text (SQLite FTS5) with prefix matching and diacritics
  folding: `knie` finds *Kniegelenk*, `ubung` finds *Übung*.
- **Exercise handouts**: pick exercises, set dosage and a personal note,
  reorder, copy as a template, apply any general handout template to a patient
  in one click on the patient page, print or save as PDF (A4 print view).
- **Patients**: assessments, treatment log, documents, linked knowledge
  entries, home programmes and summaries on one page.
- **Patient documents**: scanned PDFs and photos (doctor's letters,
  prescriptions, imaging, progress photos) with title, category and date.
  Several files per upload; phones and tablets can take the photo directly.
  Files are served to logged-in users, are not publicly cached, are protected by
  the ten-year retention guard and opt-in per-patient access control, and are
  deleted together with the patient once retention allows. See [compliance](compliance.md).
- **Assessment forms (Befundbögen)**: the form is data, not code. The built-in
  physiotherapy form is ICF-oriented and covers red/yellow flag screening, NRS and
  pain mechanism, a body chart with symbol stamps, ROM/strength/girth tables,
  special tests, PROMs and performance tests, PSFS, differential diagnoses and the
  plan rationale; specialty sections (orthopaedics, neurology, internal medicine,
  gynaecology/obstetrics, urology, paediatrics) open only when they contain data.
  The admin area installs further forms from the two JSON files of a form or from
  the folder URL of the community repository, sets one form as the practice default
  and removes forms that no assessment uses. Next to “+ Erstbefund” a searchable
  picker starts any other installed form; every assessment records the form it was
  written with. The demo ships the occupational and speech therapy examples.
- **Re-assessment and comparison**: “Re-Befund” on any row of the assessment list
  copies that assessment into a new one (same form, same values). Compare any two assessments; table rows are matched (for example
  joint and movement) and numeric changes are shown as Δ, including
  Neutral-Null notation (`0-5-100` → `0-0-125` gives `-5 / +25`).
- **Print view**: only filled fields, body chart with legend, optional
  treatment log, signature lines.
- **Summaries for patients**: an overall summary (complaint, findings, goals,
  plan, home exercises, progress, when to get in touch) and one per treatment
  session. Both start as a draft built from the recorded data and are edited
  in plain language before they go out. Lines starting with `✎` are notes for
  the therapist and never appear in print or email.
- **Email**: send a summary to the patient over SMTP (text and HTML).
  Requires an address and recorded consent in the patient record; every
  attempt is logged with time, recipient and result.
- **Appointments & calendar**: day and week views with drag-and-drop,
  conflict detection, therapist/location filters, per-patient calendar
  subscriptions (secret link and QR code) and printable day/patient schedules.
  Planning appointments from a prescription prefills treatment type, duration,
  therapist, payer, house-visit location and measures; each selected measure can
  carry its own unit quantity. Therapists can jump directly from the calendar to
  the patient record, latest assessment or linked prescription (clinical links
  stay hidden for reception). Several appointments can be entered in one go.
- **Quick create from anywhere**: “+ Neu” in the sidebar (and “+ Termin” in the
  calendar header, a right click or a long press on free space in the day plan)
  opens a small dialog for an appointment, a blocked time or a note – pre-filled
  with the clicked date, time and therapist. Works on every page; without
  JavaScript the same entries link to the forms on the appointments page.
- **All-day and multi-day entries**: appointments and blocked times can be
  marked as all-day with an inclusive date range – holidays, training or a
  multi-day course. They appear as a band above the day plan, as cards in the
  week view and on the printout, and a timed appointment inside one is flagged
  as a conflict. **Calendar notes** hold reminders that belong to no patient
  and block nothing (“order the prescription”), optionally bound to a therapist.
- **Users, roles and security**: four roles – `admin`, therapist (`user`),
  `reception` and `editor` (Redaktion / Praxis-Organisation), plus opt-in
  **per-patient access rights and locum mode** (`PHYSIOBASE_PATIENT_ACCESS=assigned`
  or `/admin/einstellungen`, direct/time-limited patient assignments on
  `/patient/{id}#zugriff`, team-wide substitutions on `/admin/benutzer#vertretungen`)
  and server-side **field-level separation** hiding and protecting clinical notes
  and counts from `reception` and `editor`. Sign in with a password (minimum 10
  characters with common-password blocklist) or a passkey (fingerprint, face or
  device PIN, no username needed). `reception` works with appointments, blocked
  times, notes and patient master data; `editor` maintains the knowledge base,
  accesses the full patient directory under `/admin/patienten` for master
  data/archiving (without clinical export), and pushes live website
  announcements (such as practice holidays or changed opening hours) under
  `/admin/website/aktuelles`, while clinical records, billing, calendar and the
  rest of `/admin` answer 404. New users get a one-time setup link (24 hours)
  and create their own passkey or password on their own device. Deactivating a
  user, changing a password or logging out ends that user's sessions on every
  device. The last active admin cannot be removed. Each user can add a
  **second factor**: time-based one-time codes (TOTP, RFC 6238) from any
  authenticator app – set up with a QR code in the account page, with eight
  single-use recovery codes and an admin reset when a device is lost. Set
  `PHYSIOBASE_REQUIRE_MFA=1` to require TOTP or a passkey for **all** user
  accounts (enrollment gate on `/konto`), `PHYSIOBASE_ADMIN_STRONG_AUTH=1` to
  require Admin accounts to confirm with TOTP/recovery code or passkey before
  using the application, and `PHYSIOBASE_IDLE_TIMEOUT` (e.g. `30m`) for a
  sliding idle session timeout. Authenticated HTML and JSON responses always
  carry `Cache-Control: private, no-store`, and **optimistic locking** (`version`
  counters + HTTP `409 Conflict`) prevents silent lost updates on patients,
  assessments, prescriptions and summaries.
- **Administration under `/admin`** (full access for admins; `editor` sees only
  the cards for the patient directory and website live notices; all other users
  get 404): all patients (including archive & admin-only ZIP export), audit log,
  database backups & integrity check (`/admin/backup`), user management including
  other users' passkeys, team & qualifications, settings, practice website &
  live notice quick-push, notifications & RSS feeds, assessment forms, tariffs &
  prices, and body-chart symbols.
- **Team, vacations & qualifications** (`/admin/team`): interprofessional list
  of all team members with individual profile pages (structured base profession
  – Physiotherapist, Masseur & med. Bademeister, Occupational Therapist, Speech
  Therapist or further health professions –, optional academic title such as
  B.Sc., B.A., M.Sc., M.A. or Dr., master data, weekly hours, annual vacation
  entitlement), yearly vacation/absence overview (with optional automatic
  all-day calendar blocks), uploaded qualification certificates (PDF/image,
  stored privately and served admin-only), a GKV Anlage 7 (§ 125 Abs. 1 SGB V)
  certificate matrix (MT, MLD/KPE, KG-Gerät, and separately KG-ZNS Bobath
  adults/children, Vojta adults/children and PNF adults, filtered by each
  employee's base profession – e.g. MLD/KPE only for Masseur & med. Bademeister
  – while GKV base-training services for physiotherapy, massage, occupational
  therapy and speech therapy remain certificate-free), editable treatment types
  and per-payer licence rules (GKV/BG/Bundeswehr vs. private/self-payer/Beihilfe)
  used to filter or annotate therapists during appointment booking.
- **Settings page** (`/admin/einstellungen`): practice name, address, contact and logo (SVG, PNG,
  WebP or JPG) replace "PhysioBase" in the header, on printouts, in emails and
  in the patients' calendar. Every text patients see – notes on printouts,
  email greeting and closing, summary building blocks, appointment types and
  defaults, document categories – can be changed there, with placeholders
  such as `{praxis}` and `{name}`. An empty field falls back to the built-in
  text. Uploaded SVGs are rejected if they contain scripts.
- **Import**: JSON exports of the previous standalone assessment page
  (`Befund_*.json`) and of PhysioBase itself.
- **Backups & restore drills**: consistent SQLite snapshots (`VACUUM INTO`) at
  start and every 24 hours, with a configurable number of kept copies. Under
  `/admin/backup`, admins can list snapshots, trigger an on-demand backup
  verified with `PRAGMA integrity_check`, run an isolated per-snapshot **restore
  drill ("Restore testen")** with `PRAGMA foreign_key_check`, schema/row counts
  and SHA-256, and download snapshots (audit-logged, `private, no-store`;
  disabled in demo mode). CLI subcommands `physiobase restore-check` and
  `physiobase restore` plus `tests/run-restore-drill.sh` support operational
  drills and offline recovery.
- **Dashboard KPIs & Recall list (`/recall`)**: the home dashboard shows a compact
  KPI strip (appointments today, open prescriptions, open billing total, due
  recalls). `/recall` lists due follow-up assessments (configurable day threshold),
  open prescriptions with expiring/overdue start deadlines or ≤ 2 remaining units,
  and – for admins – expired or soon-expiring therapist certificates.
- **Revision-safe assessments**: every save keeps the previous content with author,
  timestamp and an optional reason; the list is shown on the assessment page and
  each revision opens read-only (§ 630f Abs. 2 BGB). Revisions cannot be altered.
- **Retention guard**: patients, assessments, treatment-log entries, prescriptions
  and documents cannot be deleted before the retention period ends – ten years
  after the last documented treatment by default
  (`PHYSIOBASE_RETENTION_YEARS`, § 630f Abs. 3 BGB). An admin can override with a
  mandatory reason (Art. 17 Abs. 3 DSGVO).
- **Audit log** (`/admin/protokoll`): append-only record of changes, deletions and
  record access with user, timestamp and a short description. Database triggers
  reject `UPDATE` and `DELETE`, so entries cannot be rewritten.
- **Patient export** (`/admin/patient/{id}/export`, linked from the admin patient
  list): pick the parts – master data, assessments with their revisions, treatment
  log, appointments, prescriptions, tests, summaries, documents with the original
  files, audit log – and download one ZIP with a README (Art. 15/20 DSGVO).
- **Prescriptions, tariffs & billing**: GKV, private and free prescriptions per
  patient across enabled professions (Physio, Ergo, Logo), Blankoverordnung with
  billable diagnostic measures, tariff snapshots, linked appointments with
  per-measure unit quantities and early closure with a reason. Built-in GKV
  catalogues ship for physiotherapy (01.01.2026), occupational therapy and
  speech therapy (01.07.2026). Under `/admin/tarife`, admins explicitly import
  or maintain newer GKV tariff versions, supplementary positions (house visits,
  reports), private rate lists and separately versioned copayment rules (fixed
  GKV prescription fee applied by the date of the first delivered treatment;
  service prices selected by each session's delivery date without rewriting
  historical snapshots). `/abrechnung` provides an overview of open, billed and
  paid prescriptions with invoice references, payment status and printable
  billing summaries. GKV DTA electronic billing and automated PDF invoice
  generation remain open.
- **Public practice website**: optional separate listener (`PHYSIOBASE_SITE_PORT`, off by default) with its own router and templates. Admins edit nine pages (Start, Team, Leistungen, Praxis, Aktuelles, FAQ, Kontakt, Impressum, Datenschutz) with Markdown drafts, private preview, explicit publish and withdraw, 16 content modules and legal templates that block publication while placeholders remain or review is unconfirmed. Under `/admin/website/aktuelles`, admins and `editor` users can push a live announcement banner (e.g. practice holidays or changed opening hours, with optional validity dates and optional one-click copy to the *Aktuelles* page) and update live opening hours shown on the Start and Contact pages. Per-page hero images including full-bleed banner mode, a website image library, design controls (colours, typography, layout, safe custom CSS) and saved draft/published themes allow an individual look without external fonts, CDNs or analytics. Optional SMTP contact form (honeypot, rate limit, no database storage); optional consent-based statistics with SVG admin page, daily visitor hash, 30-day retention and demo seed; per-page descriptions, canonical/Open Graph tags, `robots.txt` and `sitemap.xml`. See [hosting](hosting.md) and [compliance](compliance.md).
- **Notification centre**: a bell in the top bar with an unread counter and a
  dropdown, plus a sidebar tab **Neuigkeiten** that lists the notices grouped by
  date with a filter by source, for every signed-in user (including reception).
  Notices are practice announcements or collected RSS/Atom items; selecting one
  opens the linked page and never performs an action. The read state is per user.
  Admins publish notices and subscribe feeds under `/admin/hinweise`; a background
  job refreshes them every six hours. Feeds are public https addresses only.
- **Browser end-to-end tests** (`tests/e2e`, Playwright): login and navigation,
  the JavaScript test search inside an assessment, and Ctrl+S saving. Run against
  a throw-away instance, never against live: `tests/run-e2e.sh`.
- **Security scans & restore drills** (`tests/run-zap.sh`, `tests/run-restore-drill.sh`):
  OWASP ZAP unauthenticated (`baseline`) and authenticated (`auth`) scans plus
  operational backup/restore drills against the local test instance. Permanent
  HTML/JSON and SHA-256-checksummed `*.meta.json` evidence reports land in
  `$REPORT_DIR` (`~/physiobase-security-reports/{zap,restore}`).

![Assessment with body chart](preview-befund.png)
