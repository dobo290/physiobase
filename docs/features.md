# Features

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
  reorder, copy as a template, print or save as PDF (A4 print view).
- **Patients**: assessments, treatment log, documents, linked knowledge
  entries, home programmes and summaries on one page.
- **Patient documents**: scanned PDFs and photos (doctor's letters,
  prescriptions, imaging, progress photos) with title, category and date.
  Several files per upload; phones and tablets can take the photo directly.
  Files are served to logged-in users, are not publicly cached, and are deleted
  together with the patient. Retention safeguards and finer access control remain open; see [compliance](compliance.md).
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
- **Appointments**: per patient with therapist, duration, place and a note
  for the patient. Several appointments are entered in one go: each new row
  copies the previous one, one week later. Calendar subscription per patient
  (secret link and QR code), printable appointment list, practice overview.
- **GKV and private prescriptions**: multiple prescriptions per patient, historical tariff snapshots, linked appointments with multiple measures, planned/completed unit tracking and early closure with a reason. Released in 0.24.0; billing, automated invoices, blank prescriptions and BG prescriptions are not part of this initial implementation. See [roadmap](../ROADMAP.md).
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
- **Users and passkeys**: several users with the roles admin, therapist and reception. Sign in
  with a password or a passkey (fingerprint, face or device PIN, no username
  needed). Roles are admin, therapist (`user`) and reception: reception works
  with appointments, blocked times, notes and patient master data, while clinical
  content and the admin area answer 404. New users get a one-time setup link
  (24 hours) and create their own passkey or password on their own device.
  Deactivating a user, changing a password or logging out ends that user's
  sessions on every device. The last
  active admin cannot be removed. Optionally each user adds a **second factor**:
  time-based one-time codes (TOTP, RFC 6238) from any authenticator app – set up
  with a QR code in the account page, with eight single-use recovery codes and an
  admin reset when a device is lost. Set `PHYSIOBASE_ADMIN_STRONG_AUTH=1` to
  require Admin accounts to confirm with TOTP/recovery code or passkey before using
  the application; `/konto` remains available to configure a factor. The setting is
  off by default.
- **Administration under `/admin`** (linked in the sidebar for admins only;
  everyone else gets 404): user management including other users'
  passkeys, and the settings below.
- **Settings page** (`/admin/einstellungen`): practice name, address, contact and logo (SVG, PNG,
  WebP or JPG) replace "PhysioBase" in the header, on printouts, in emails and
  in the patients' calendar. Every text patients see – notes on printouts,
  email greeting and closing, summary building blocks, appointment types and
  defaults, document categories – can be changed there, with placeholders
  such as `{praxis}` and `{name}`. An empty field falls back to the built-in
  text. Uploaded SVGs are rejected if they contain scripts.
- **Import**: JSON exports of the previous standalone assessment page
  (`Befund_*.json`) and of PhysioBase itself.
- **Backups**: consistent SQLite snapshots (`VACUUM INTO`) at start and every
  24 hours, with a configurable number of kept copies.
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
- **Prescriptions**: GKV and private prescriptions per patient, Blankoverordnung
  with billable diagnostic measures, tariff snapshots and linked appointments.
  One button per profession is offered in the patient page (Physio, Ergo, Logo …),
  and the admin chooses which professions a practice shows. GKV catalogues with
  positions, prices and copay are built in for physiotherapy (valid from
  01.01.2026), occupational therapy and speech therapy (valid from 01.07.2026);
  choosing a position pulls name, price, copay and source into the form. A **free
  prescription** is always available and records measures as text without fixed
  prices, prescription fee or GKV deadlines; its units may stay open through the
  blanko checkbox. Invoicing is not implemented.
- **Public practice website**: optional separate listener (`PHYSIOBASE_SITE_PORT`, off by default) with its own router and templates. Admins edit nine pages (Start, Team, Leistungen, Praxis, Aktuelles, FAQ, Kontakt, Impressum, Datenschutz) with Markdown drafts, private preview, explicit publish and withdraw, 16 content modules and legal templates that block publication while placeholders remain or review is unconfirmed. Per-page hero images including full-bleed banner mode, a website image library, design controls (colours, typography, layout, safe custom CSS) and saved draft/published themes allow an individual look without external fonts, CDNs or analytics. Optional SMTP contact form (honeypot, rate limit, no database storage); optional consent-based statistics with SVG admin page, daily visitor hash, 30-day retention and demo seed; per-page descriptions, canonical/Open Graph tags, `robots.txt` and `sitemap.xml`. See [hosting](hosting.md) and [compliance](compliance.md).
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
- **Security scan** (`tests/run-zap.sh`): OWASP ZAP baseline against the local test
  instance. Passive only, reports land in `/tmp/zap-reports`.

![Assessment with body chart](preview-befund.png)
