# Roadmap

**Last updated:** 28.12.2026

**Legend:** `[x]` done · `[ ]` planned · 🚧 currently in progress ·
*(next)* = coming in the next releases · *(mid term)* · *(long term)*

The sections group the work by kind: clinical documentation, prescriptions and
billing, reference data, practice workflow, security and operations, platform.

Guiding principles for every decision:

- One static Go binary, one SQLite file, no cloud dependency.
- Pages rendered on the server; JavaScript only where it adds real value.
- Data stays where it belongs: on your own server. Official reference data
  (ICD-10-GM, ICF, remedy catalogue, prices) is imported from official sources and
  kept locally, so no feature needs an internet connection at runtime.
- German by default; expanded English and Dutch UI translations since 0.34.0.

## 🚧 In progress — Clinical Data Integrity & Compliance

- [ ] **Tarifaktualisierung und GKV-Abrechnung** *(P2)* – manual admin tariff
      updates, supplementary/private price lists, versioned copayment rules,
      the `/abrechnung` invoice overview, opt-in daily/manual GKV tariff update
      detection (`internal/web/tariff_watch.go`, admin-only notifications), and
      a local-only DTA preflight & unsigned test-file generator
      (`/rezept/{id}/abrechnung/dta`, TA 21/22 switch, § 293 SGB V IK check-digit
      validation, `UNB`..`UNZ` EDIFACT envelope, `.auf` preview & download, see
      [docs/dta-302.md](docs/dta-302.md)) are implemented; still open (external
      prerequisites): ITSG X.509 certificates, PKCS#7/CMS signing & encryption,
      official Kostenträgerdatei routing imports, live submission and GKV
      acceptance testing.
- [x] **SBOM & cryptographic inventory** *(P2)* – automated CycloneDX SBOM
      generation in CI (`.hearthforge-ci.toml`, Trivy 0.77.0, ASVS V15.1.2) and
      formal cryptographic inventory (`docs/crypto-inventory.json`, validated by
      `cmd/check-inventory`, V11.1.1, V11.1.2).
- [x] **Telematikinfrastruktur (Bestandsaufnahme)** *(parallel)* – early
      exploration of TI, KIM and electronic prescription requirements documented
      in [docs/telematik.md](docs/telematik.md); production integration remains
      a long-term item.

## Prescriptions, billing and invoices

- [ ] **GKV tariff updates in the admin area** *(core delivered in 0.30.0; optional update detection open)* -
      - **Implemented:** `/admin/tarife` lists built-in GKV catalogues and
        admin-managed tariff versions (GKV updates, supplementary positions such
        as house visits/reports, private price lists, BG/Bundeswehr), with
        explicit manual import/activation, `valid_from`, source URL and SHA-256
        checksum. Existing prescriptions, appointments and historical snapshots
        are never rewritten; completed GKV sessions select the active tariff in
        force on the **service delivery date**. Copayment rules (`copay_rules`)
        are versioned separately from price lists and use the **date of the
        first delivered treatment** for the fixed GKV prescription fee.
      - **Still open:** optional scheduled check that notifies the admin via the
        notification centre when an official source publishes a newer version,
        and further professions beyond Physio/Ergo/Logo.
- [ ] **Prescription and tariff follow-ups** *(supplementary/private rates & per-measure units delivered in 0.30.0; Blanko billing rules open)* -
      supplementary GKV positions, private rates and per-measure appointment
      unit quantities are implemented. **Still open:** Blankoverordnung billing
      rules and contract conformity, and automatic invoice generation. BG
      prescriptions remain out of scope for now.
- [ ] **Invoices and billing** *(tracking & overview delivered in 0.30.0; PDF generation / external export open)* -
      `/abrechnung` lists open, billed and paid prescriptions with KPI totals,
      per-prescription invoice references (invoice number, date, payer, gross,
      copay, status, paid date, external note) and a printable billing summary
      (`/rezept/{id}/abrechnung/druck`). **Still open:** whether final invoices
      are generated as numbered PDFs in PhysioBase or handed to an external tool
      such as Firefly III *(mid term)*.
- [ ] **Remedy positions and prices per payer** - the position and price lists are
      not the same for every payer, so each gets its own:
      | Payer | Positions | Prices |
      |---|---|---|
      | GKV | Heilmittelkatalog positions (KG, MT, MLD, KG-ZNS, groups …) | Vergütung per Land (regional differs per Landesverband) |
      | BG / gesetzliche UV | UV positions 8101–8107 ff. (own catalogue) | UV-Gebührenverzeichnis |
      | Bundeswehr | GKV positions (Heilfürsorge) | bundeseinheitliche Vergütungssätze |
      | Private / self-payers | GKV positions as a starting point | own prices (GOÄ/§ 6 or practice rate) |
      Payment status and open invoices stay with the prescription. *(mid term)*
- [ ] **Contract documents and annexes, always current** *(mid term)*
      - The rules behind the catalogue are kept in the app, not just linked: the
        annexes of the § 125 SGB V contract (Anlage 1 Leistungsbeschreibung,
        Anlage 2 Vergütung, Anlage 3 notwendige Angaben auf der Verordnung,
        Anlage 4 Fortbildung, Anlage 5 Zulassungsvoraussetzung, Anlage 7 technische
        Voraussetzungen), the G-BA Heilmittel-Richtlinie with the Heilmittelkatalog,
        and the equivalents for BG/UV and Bundeswehr.
      - Each document is stored with **version, valid-from date, source URL and a
        checksum**, so the app can say what it is quoting and when it was fetched.
      - The Leistungsbeschreibung of a position is shown where the position is
        chosen (prescription, appointment, billing), together with the links to the
        official PDF.
      - **Kept current:** a scheduled check asks the official sources (gkv-heilmittel.de,
        gkv-spitzenverband.de, vdek, DGUV, Bundeswehr) whether a newer version exists
        and reports it on the admin page; the admin confirms the update, nothing is
        replaced silently. A status badge shows "current as of TT.MM.JJJJ" and turns
        red when a check has not run for longer than a month.
      - The official PDF stays the authoritative document; the app keeps the
        version reference and its own short description, no re-publication of
        protected full texts.
      - **Price lists and copayment rules** are handled by *GKV tariff updates in the
        admin area*; this entry covers the documents around them.

## Clinical documentation

- [ ] **Remaining parts of the modular templates** *(mid term)*
      - **Done in 0.27.0:** forms are data. `internal/form` loads and validates the
        format `physiobase-form/1`; the admin area installs a form by uploading its
        `manifest.json` and `schema.json` or from the folder URL of the community
        repository, sets one form as the practice default and removes forms that no
        assessment uses. Next to “+ Erstbefund” a searchable picker starts another
        form, “Re-Befund” copies an assessment from the row above, and every
        assessment records its form (`befunde.form_id`). The built-in form is seeded
        from the binary; the demo also ships the occupational and speech therapy
        examples. Deliberately **no version freezing** in the alpha: an update
        replaces the stored JSON, and stored findings keep their keys.
      - **Open:** an authoring mode in the admin area (arrange sections and fields,
        preview, export) so a form can be built without Markdown; automatic refresh
        from the repository index instead of one URL per form; a form per patient for
        cases that need a different document; and version history if it ever turns
        out to be needed.
      - **Why it matters:** forms carry profession and language, so occupational
        therapy, speech therapy, podiatry, nursing or a medical practice can use the
        same engine with their own document. Licences are declared per form (CC BY-SA
        4.0 in the community repository) because clinical content is shared, not
        sold.
- [ ] **Report export** - medical report / summary as a clean PDF with practice
      logo and header *(next)*
- [ ] **Attachments for tests and assessments** - e.g. photo of the test setup or
      a measurement report as PDF *(mid term)*
- [ ] **Questionnaire by link** - the patient fills in a test in the browser
      before the visit (one-time link, no account) *(mid term)*

## Reference data and standards

- [ ] **Official code lists via official APIs** - import the ICD-10-GM (WHO, BfArM),
      ICF, OPS, ATC, the German remedy catalogue (Heilmittelkatalog) and remedy
      prices from the official interfaces (WHO APIs, BundesAPI and the German
      health-data endpoints) as versioned lists: searchable pickers in assessment,
      diagnosis, prescription and billing forms, with the catalogue version stored
      on every record so old assessments keep their codes.
      The lists are fetched on demand and stored locally - the practice keeps
      working offline and never depends on a cloud service at runtime. ICD-10-GM
      and OPS start a new catalogue year on 1 January: the admin gets a reminder,
      the new catalogue is imported alongside the old one, and records keep the
      version they were coded with. *(mid term)*
- [ ] **ICD-10 / ICF codes** - structured diagnosis and functioning codes on the
      assessment, searchable and usable for statistics. The diagnosis field of a
      prescription is prepared for this. *(mid term)*

## Practice workflow

- [ ] **Merge duplicate patients** *(mid term)*
      - Imports and typos create duplicates; merging today means moving assessments,
        sessions, documents, tests and appointments by hand.
      - A merge that moves all child records to the keeper, keeps a note about the
        merged name, and is logged; tested with a patient that has assessments,
        sessions and documents.
- [ ] **Undo for deletions** *(mid term)*
      - Deleting an assessment, test or document is final today. A trash with a
        short retention (for example 30 days) and a restore action makes mistakes
        reversible without weakening the ten-year retention rules.
- [ ] **Public website for patients** *(mid term; core delivered in 0.29.0–0.30.0, remaining items below)*
      - **Delivered in 0.29.0–0.30.0:** separate public listener with its own router/templates and no application middleware; nine pages with draft/preview/publish/withdraw; 16 Markdown content modules; Imprint and Privacy templates with placeholder and review guards; website image library with per-page hero images and banner layout; design editor with colour, typography, layout controls and safe custom CSS; live announcement quick-push banner (e.g. practice holidays, optional publish to *Aktuelles*) and live opening hours under `/admin/website/aktuelles` (accessible to `admin` and `editor`); SMTP contact form with honeypot and rate limit; opt-in statistics with admin SVG page, 30-day purge and demo seed; per-page descriptions, canonical/OG tags, `robots.txt` and `sitemap.xml`; generated privacy text.
      - One extra listener in the same binary and container
        (`PHYSIOBASE_SITE_PORT`, empty = off) serving a small, read-only site.
        In the compose file it is its own port, published through the reverse proxy
        under the practice's own domain; the application port stays LAN-only.
      - **Content is edited in the admin area**, no HTML and no file editing:
        pages (slug, title, markdown body, position in the menu, published yes/no),
        plus the practice data that already exists (name, address, phone, e-mail,
        logo) and opening hours.
      - **Legal pages are part of it, not an afterthought.** An "Impressum" page with
        the fields required by § 5 DDG (name, address, contact, professional title,
        the authority that granted it, supervisory body, chamber where applicable,
        VAT ID where applicable) and § 18(2) MStV (person responsible for content),
        plus a privacy page for the website itself: what the server logs, which
        cookies exist (the consent cookie and, only after consent, the statistics
        cookie), and that no external fonts, CDNs or analytics services are used. Templates with the required fields are pre-filled so a practice
        only has to complete them.
      - **Visitor statistics for the practice, with consent.** Reuse the pattern the
        demo already uses: one first-party cookie, a small banner that explains it,
        and counting only after the visitor accepts. Nothing is measured before
        that, reject is as easy as accept, and the choice is remembered.
      - What is measured stays coarse and local: page views per day, the most
        visited pages, the referring domain (not the full URL), 404s and the share
        of visitors who accepted. No third-party service, no cross-site ID, no
        profile building; the visitor is counted through a hash that rotates daily,
        so nobody is recognisable across days. Retention 30 days by default, purge
        automated, and the figures are only visible in the admin area.
      - The privacy page is generated from the same settings and spells out exactly
        what is measured - it cannot drift away from the implementation.
      - **No external requests at all**: self-hosted CSS, fonts and images, no CDN,
        no analytics service. The only cookie is the consent one and the optional
        statistics cookie.
      - For practices that do not want a banner, the statistics can be switched off
        completely (`PHYSIOBASE_SITE_STATS=off`, the default); the site then sets no
        cookies at all.
      - **Decided scope:** own domain published through the reverse proxy (separate
        port, the application port stays LAN-only); pages Start, Team, Services,
        Contact, Imprint and Privacy, with logo and team photos uploaded in the
        admin area; a contact form that sends by SMTP (honeypot + rate limit, no
        storage in the database, and a clear note that medical details do not belong
        in the form).
      - **Statistics have their own admin page** (`/admin/website/statistics`):
        visitors and page views per day as small charts, top pages, referring
        domains, share of visitors who accepted the cookie, and the addresses that
        ended in a 404. Charts are server-rendered SVG - no JavaScript and no chart
        library, matching the rest of the application.
      - The demo instance runs the website as well and shows the statistics page with
        seeded demo figures; the demo reset clears them together with the pages.
      - Basic search engine hygiene: `<html lang>`, title and description per page,
        canonical URL, `robots.txt`, `sitemap.xml`, Open Graph tags, server-rendered
        HTML without JavaScript.
      - **Separate from the application**: its own router, its own templates and its
        own layout; no session cookie, no admin routes, no patient data on that port
        - enforced by a test that walks both routers and asserts the public one only
        reaches public handlers.
      - 404 for unpublished pages, soft-delete for pages, "preview" in the admin
        while a page is still a draft.
      - **Still open:** custom page slugs and menu ordering, soft-delete/trash for pages, and the later links to the appointment request ("Patient self-booking") and the questionnaire instead of building them into the site.
- [ ] **Consents and signatures** - capture forms digitally and store them in the
      prescription *(mid term)*
- [ ] **Appointment reminders** - e-mail reminder before the appointment, only
      with documented consent *(mid term)*
- [ ] **Patient self-booking** - public calendar link for appointment requests,
      confirmed by the practice *(mid term)*
- [ ] **Dashboard** - the full-width day plan with live current-time marker and
      absence reminder pill, KPI strip (appointments today, open prescriptions,
      open billing total, due recalls), due follow-ups and recently seen patients
      are there; still open are utilisation charts and no-show rate *(mid term)*

## Interoperability

- [ ] **Practice management coexistence** *(mid term)*
      - Import patients and prescriptions from a practice management system
        (CSV/JSON first, then GDT/BDT), export assessments and sessions, and keep the
        calendar in sync (ICS export exists, CalDAV import follows).
      - Aim: data exchange in both directions, so a practice can document in
        PhysioBase whatever else it runs - and leave again without losing anything.
      - Calendar and messaging: CalDAV import, iCal export (exists), later e-mail and
        patient messaging. Every interface is documented in the repo and covered by a
        test with a real exchange file.

- [ ] **Smart home controls inside PhysioBase** *(mid term)*
      - Direction is **one way into PhysioBase**: it reads device states and sends
        control commands. **No practice or patient data leaves PhysioBase** - the
        smart home system only ever sees the entity that is being switched.
      - **Provider-neutral core, not one vendor**: an internal model for switchable
        things (on/off, dimmable, thermostat, read-only sensor) with adapters behind
        it. The practice view renders controls from the model, so a new provider does
        not touch the UI.
      - **Adapters, in this order**:
        `Home Assistant` (REST + long-lived token; covers most systems the practice
        already has), `Homey` (local Web API with a personal access token), and
        **generic MQTT** (topics configured per entity - works with Homey, openHAB,
        ioBroker, Node-RED, Tasmota, Shelly and anything else that speaks MQTT).
        openHAB and ioBroker REST adapters only when somebody actually asks.
      - **Admin**: provider URL/credentials plus a **whitelist/allow-list of entities**
        (light, switch, thermostat, sensor) with a display name and a room. Anything
        not on the list cannot be reached from PhysioBase; a provider can be switched
        off entirely.
      - **Practice view** (dashboard panel or its own page): plain controls - on/off,
        brightness, target temperature - and read-only readings such as room or cellar
        temperature. Server-rendered, small refresh for readings; credentials and all
        HTTP calls stay on the server.
      - **Failure stays local**: provider unreachable means the panel says so; the rest
        of the practice software keeps working untouched.
      - Out of scope on purpose: no events or data going to the smart home system, no
        appointment or patient data, no automatic device control from practice events.
        Whoever wants that later needs a separate decision.
      - **Tests**: fake servers per adapter (state read, command, unreachable host,
        bad token), the allow-list enforced server-side, and one adapter-independent
        test that the UI renders from the model.

## Security, data protection and operations

The software-security and privacy backlog is in [docs/compliance.md](docs/compliance.md);
host hardening, backups and recovery are in [docs/hosting.md](docs/hosting.md).
`SECURITY.md` is the vulnerability-reporting policy, not a feature backlog. Keep these
as linked sources of truth rather than duplicating tasks here.

- [x] **Löschprotokoll und Audit-Log** - the append-only `audit_log` table
      (migration 19) records who changed or deleted what and when, protected by
      database triggers rejecting `UPDATE` and `DELETE`. Now includes
      per-record clinical read/export/mutation logging via route templates and
      internal IDs (`internal/web/audit_routes.go`), creation events for
      patients, assessments, appointments, summaries, handouts, users, entries,
      blocks and notes, patient filtering and retention-date display at
      `/admin/protokoll`.
- [ ] **Compliance roadmap** *(next/mid/long, see the document)* - the data
      protection and medical items (ten-year retention, deletion and audit log,
      patient data export, privacy notice, incident process, consent management,
      backup/restore, per-patient access rights, encryption, retention concept)
      are tracked in [docs/compliance.md](docs/compliance.md). That document is the
      compliance roadmap: status, priority and legal basis per item.

## Platform and engineering

Engineering, scaling and operations (database limits, data volume and archiving,
disaster recovery, the PostgreSQL option, upgrade guards, backup integrity, hosting
and sizing) are tracked in [docs/hosting.md](docs/hosting.md). What stays here are the
product and code-quality items.

- [ ] **More browser tests** *(long term)*
      - The body chart, the test search and keyboard handling are only tested at HTTP
        level. A small Playwright (or chrome-devtools) suite for those three flows
        catches JavaScript regressions before a practice does.
- [ ] **Guided first start** *(partially delivered in 0.32.0; next)*
      - **Available:** language selection, token-protected first password admin via
        `/login` and `POST /setup`, or unattended bootstrap. The remaining
        wizard steps, passkey-first setup and settings precedence below are planned.
      - A setup wizard on the very first start instead of `.env` editing: language,
        admin account (password or passkey), practice data and logo, time zone,
        backup count, appointment defaults; e-mail settings stay in the admin area
        so nothing half-configured is left behind. Every step except language and
        admin can be skipped, and the whole thing is reachable again from the admin
        area afterwards.
      - **Two layers, clear precedence:** the environment (compose/.env) provides
        defaults, the database holds the live configuration. A value set in the
        wizard or the admin area wins over `env`; a restart is not needed to change
        it. The environment is never rewritten by the app - instead the admin page
        shows where a value comes from ("env" or "database"), offers "reset to the
        env value", and can export the current settings as an `.env` snippet for
        documentation or a redeploy.
      - Replaces the `hash-password` step in the installation docs; the
        `PHYSIOBASE_USERNAME`/`PASSWORD_HASH` bootstrap keeps working for automated
        deployments and skips the wizard.
      - **Security:** the setup route is only reachable while no user exists and
        closes with a hard 404 afterwards; protected by a one-time token printed to
        the log, or by `PHYSIOBASE_SETUP_TOKEN` from the compose file; POST-only,
        `no-store`, rate limited; the token is deleted on completion. The README
        tells people to run the first start before exposing the instance.
      - The language step is the first page (German/English/Dutch buttons, preselected
        from `Accept-Language`), so a new installation never needs an env variable
        just to be readable.
- [ ] **JSON API for companion clients** *(mid term)*
      - Prerequisite for any mobile client: documentation and knowledge base over a
        versioned JSON API instead of scraping the rendered pages.
      - Per-device tokens (named, revocable, scoped to documentation and knowledge
        base), issued in the account page, hashed at rest, listed with last use and
        revocable individually; the existing session version invalidates them too.
      - Endpoints needed by the first client: search knowledge base, read entries,
        list patients, read and write assessments and sessions, upload a document
        photo, list tests and record a test run. Everything else stays web-only.
      - Contract first: OpenAPI file in the repo, generated server bindings checked
        against it, and a test that fails when an endpoint changes behaviour without
        the contract being updated. Rate limits and audit logging apply as on the web.
- [ ] **Mobile client for therapists (Android/iOS)** *(long term)*
      - Scope is deliberately small: **documentation and knowledge base**. No admin
        area, no billing, no user management, no website editing.
      - **First step is the PWA** (see "Offline-capable UI"), not an app store
        release: installable, works offline, one codebase, no review process. It
        already covers "look up a test, write the session, photograph the referral"
        on a phone or tablet.
      - **Native shell only where it earns its keep**: camera for documents,
        biometric unlock, local encrypted cache, later push for reminders. Then
        Kotlin Multiplatform or Flutter over the same JSON API - one codebase for
        both stores, AGPL-3.0 like the server (the network clause is unaffected, the
        app ships source).
      - **Data protection on the device** is part of the feature, not a footnote:
        tokens in Keychain/Keystore instead of local storage, the offline cache
        encrypted and excluded from iCloud/Google backups, remote logout through the
        existing session version bump, no analytics or crash SDKs, and a "clear local
        data" action. A lost phone is a data protection incident, so the app must
        support wiping without the practice's server.
      - **Conflicts**: the same optimistic locking as the web (version counters);
        offline edits are queued and conflicts are shown, never silently overwritten.
      - Costs to accept: Apple Developer Program (yearly fee, App Store review) and
        Google Play (one-time fee); both stores require a privacy declaration and a
        data-safety form - the compliance document gains a section for the mobile
        client.
- [ ] **Internationalisation** *(partial in 0.32.0)* – DE/EN/NL for first start,
      sign-in, 2FA and core navigation; partial dashboard and website editor.
      Still to do: make the rest of the project translatable into other
      languages: externalise all UI strings and document templates (German as the
      default, complete English and Dutch coverage next - the KNGF guidelines are published in
      Dutch), per-patient output language for questionnaires, and a documented
      translation workflow so the community can contribute languages *(long term)*
- [ ] **Other therapy professions** - occupational therapy and speech therapy are
      usable since 0.27.x through modular assessment forms and their own GKV
      catalogues; the demo installs both. Still open: podiatry, nursing and medical
      practices (own form, test collection and handouts per profession). *(long term)*
- [ ] **Multi-tenancy** - several practitioners with separate data sets in one
      instance *(long term)*
- [ ] **Offline-capable UI (PWA)** - record assessments in the treatment room
      without a stable Wi-Fi connection and synchronise later. Stage 1 makes the app
      installable (own item), stage 2 adds the service worker, an offline queue for
      entries and the conflict handling on top. This is also the first mobile client:
      installable, no app store, and the groundwork the native app builds on (see
      "Mobile client for therapists"). *(long term)*
- [ ] **Browser notifications** - optional per user and browser, with explicit
      permission, delivered through the service worker without a push provider and
      never containing patient data. The in-app notification centre and RSS feeds
      work without it; this is the part of the original notification concept that is
      still open *(long term)*
- [ ] **Analytics** - anonymised statistics over your own caseload *(long term)*
- [ ] **Import from other systems** - CSV/Excel for patient master data and
      digitisation of paper files *(long term)*
- [ ] **Telematics infrastructure (TI)** - connector and KIM for the secure
      exchange of medical letters and findings, card terminals (eHBA / SMC-B) and,
      as far as available for remedy providers, electronic prescriptions *(long term)*

## Done

- [x] **i18n wiring, local DTA envelope & dashboard calendar polish (0.34.1)** –
      - Wired 2,046+ `Lang.T` translations across 48 HTML templates plus
        `partials.html` (`apptrows`), quick-create dialog dropdowns (`quick.js`),
        and all new `0.34.0` team/overtime/working-hours/calendar strings (EN/NL).
      - Extended local-only GKV § 302 SGB V preflight (`/rezept/{id}/abrechnung/dta`)
        with § 293 SGB V IK check-digit validation, TA 21/22 switch (transition
        period through `30.04.2027`), unsigned `UNB`..`UNZ` EDIFACT envelope,
        `.auf` preview and audit-logged test downloads ([docs/dta-302.md](docs/dta-302.md)).
      - Standardized human-readable dates in `.auf` preview and absence reminder
        banner to `DD.MM.YYYY`; translated technical docs (`docs/dta-302.md`,
        `docs/telematik.md`) to English.
      - Reduced calendar SVG zoom on wide monitors (`calWidth = 1320`) and
        increased dashboard *Tagesplan* height to `min(72vh, 44rem)`.

- [x] **Team scheduling, overtime, carryover & calendar UX (0.34.0, migrations 33–35)** –
      - **Working-hours grid** (`/admin/team/{id}#arbeitszeiten`): interactive
        20-minute weekly grid (`Mo–So`, `07:00–20:00`, migration `33`
        `therapist_work_slots`) with mouse/touch rectangle drag-selection,
        weekday header toggles, and presets with statutory 40-min lunch break
        (`Mo–Fr 08–17`, `08–16`, `08–12`, `Mo → Mo–Fr`, `Alle leeren`), saving
        without reload or scroll jump.
      - **Overtime & comp-time tracking** (migration `34`): appointments outside
        configured working hours (including off-days/weekends) automatically
        accrue overtime; `overtime_comp` (*Überstundenausgleich*) deducts
        automatically or manually, allowing negative balances (*Minusstunden*).
      - **Prior-year vacation carryover**: displays remaining vacation from the
        previous year with configurable expiry date (`vacation_carryover_expiry`,
        default `31.03.`) under `/admin/einstellungen`.
      - **Printable work schedule & employee ICS QR feed** (migration `35`
        `therapists.cal_token`): A4 print sheet
        (`/admin/team/{id}/arbeitsplan/druck`, informal *Du* form) with weekly
        hours, vacation/overtime summary, and embedded QR code; token-protected
        public ICS feed (`/kalender/team/<token>.ics`) without patient names or
        diagnoses, plus instant token rotation.
      - **Zero-reload year switcher**: moved into the *Urlaub* section with
        visible label and partial swap preserving scroll position.
      - **Calendar, dashboard & patient search**: full-width dashboard day plan
        with live time pill and absence badge; redesigned toolbar with optional
        `Mo–Fr` / `Mo–So` (`we=1`) week view; off-hours & lunch-break shading;
        absent/off-day therapists sorted right and greyed out with dashed
        appointments and reminder banner (notes/blocks remain normal); live
        patient search in *Neuer Termin* and `+ Termin`.
      - **Layout, cache-busting & translations**: fixed sticky topbar/sidebar/footer
        drift, moved language switcher to topbar globe menu, added commit-scoped
        asset cache-busting (`?v=0.34.0-<commit>`), and added 2,139 English and
        Dutch UI translations (`internal/web/language.go`).

- [x] **Website authoring and optional static hosting (0.32.0)** – sample
      homepage on an empty draft, private live Markdown preview, phone width,
      full-tab preview and a separate Caddy service for a read-only site folder.
- [x] **Browser coverage (0.32.0)** – preview without persistence, responsive
      form fixes and updated assessment navigation tests.

- [x] ~~**P1 Security & Operational Resilience Block** *(0.31.0–0.31.1, migration 32)* –
      closes all remaining P1 items from `docs/security-assurance-report.md`:
      - **Per-patient access rights & locum mode (ASVS V8.2.2, § 203 StGB):**
        configurable in `/admin/einstellungen` or pinned via
        `PHYSIOBASE_PATIENT_ACCESS=assigned`. Restricts therapist accounts (`user`)
        to explicitly assigned patients (`/patient/{id}#zugriff`, direct or
        time-limited) and active team-wide substitutions
        (`/admin/benutzer#vertretungen`), with automatic assignment on patient
        creation, child-resource IDOR guards (`404`) and append-only `denied`
        audit-log entries (ASVS V16.3.2).
      - **Field-level separation (ASVS V8.2.3):** `reception` and `editor` no
        longer receive clinical notes, clinical sections or clinical counts on
        `/patient/{id}` or `/api/patienten` and cannot overwrite `patient.notes`.
      - **Optimistic locking (ASVS V2.3.4):** `version` counters on `patients`,
        `befunde`, `prescriptions` and `summaries` refuse stale concurrent saves
        with HTTP `409 Conflict` and a clear conflict banner.
      - **Mandatory MFA (ASVS V6.3.3):** `PHYSIOBASE_REQUIRE_MFA=1` enforces
        TOTP or passkey for all user accounts via a cryptographically bound
        `mfa=1` session claim, an enrollment gate on `/konto`, and protection
        against disabling the last active factor.
      - **Practical backup & restore drill:** per-snapshot `"Restore testen"`
        action in `/admin/backup` (isolated temp restore, `PRAGMA integrity_check`,
        `PRAGMA foreign_key_check`, schema/row counts, SHA-256, audit-logged),
        CLI `physiobase restore-check` / `physiobase restore` (automatic
        pre-restore safety copy), and `tests/run-restore-drill.sh` (rehearsed on
        a live DB backup copy and the test instance).
      - **Authenticated ZAP scans & release evidence mapping (ASVS V15.1.1, V16.1.1):**
        `tests/run-zap.sh auth` (223 authenticated URLs scanned on `0.31.1`, 61
        PASS, 0 FAIL, 0 genuine findings), `GET /api/version`, `physiobase version
        --json`, SHA-256 checksummed `*.meta.json` evidence reports, and a formal
        logging & evidence inventory in `docs/security.md`.~~
- [x] ~~**Therapists, treatment types and licences** *(0.30.0–0.30.1)* –
      `/admin/team` lists all team members with individual profile pages
      (structured base profession across physiotherapy, masseur & med.
      Bademeister, occupational therapy, speech therapy or further professions;
      optional academic title such as B.Sc./B.A./M.Sc./M.A./Dr.; master data,
      weekly hours, annual vacation entitlement, yearly vacation/absence overview
      with optional automatic calendar blocks, uploaded qualification
      certificates), a GKV Anlage 7 (§ 125 Abs. 1 SGB V) certificate matrix (MT,
      MLD/KPE for physiotherapists and masseurs/med. Bademeister, KG-Gerät, and
      separately KG-ZNS Bobath adults/children, Vojta adults/children and PNF
      adults), interprofessional GKV base-training services without certificate
      requirements (Physio, Masseur, Ergo, Logo) and configurable per-payer
      licence rules (GKV, BG, Bundeswehr vs. private, self-payer, Beihilfe).
      Certificate selection and server-side validation enforce base-profession
      eligibility; appointment booking filters to therapists with valid
      non-expired licences for licence-requiring payers (warning clearly when
      none is licensed), keeps all therapists available with licence info for
      other payers, and never rewrites existing appointments.~~
- [x] ~~**Knowledge base & practice-organisation editor role (`editor`)** *(0.30.0)* –
      fourth role next to `admin`, therapist (`user`) and `reception`. Maintains
      the knowledge base (entries, media, sources) and has scoped access under
      `/admin` to the full patient master-data directory (`/admin/patienten`,
      without clinical export) and live website quick-push announcements/opening
      hours (`/admin/website/aktuelles`), while clinical records, appointments,
      billing and all other admin areas return 404. Enforced server-side and
      verified in `roles_test.go` and `routes_matrix_test.go` (migration 30).~~
- [x] ~~**Prescription-linked appointment follow-ups** *(0.30.0)* – planning an
      appointment from a prescription prefills treatment type, inferred duration,
      therapist, payer, house-visit location and measures (both server-side via
      `?rezept=` and dynamically when switching the prescription); the calendar
      links directly to the patient record, latest assessment (hidden for
      `reception`) and linked prescription; each selected measure on an
      appointment carries its own unit quantity
      (`appointment_prescription_measures.units`) while prescription capacity
      remains counted once per appointment; and the quick-create dialog layout
      has been rebuilt inside a clean modal card.~~
- [x] ~~**Recall list** *(0.30.0)* – dedicated `/recall` view with configurable
      follow-up interval for due assessments, open prescriptions with
      approaching/overdue start deadlines or ≤ 2 remaining units, and – for
      admins – expired or soon-expiring therapist certificates.~~
- [x] ~~**Handout templates** *(0.30.0)* – general handouts without a patient
      binding act as reusable templates and can be applied to any patient in one
      click from the patient page, copying exercises, dosages and notes.~~
- [x] ~~**Security & operations quick wins** *(0.30.0)* – `Cache-Control: private,
      no-store` and `Pragma: no-cache` on all authenticated HTML/JSON responses,
      configurable sliding idle session timeout (`PHYSIOBASE_IDLE_TIMEOUT`),
      local context-specific password blocklist, dashboard KPI strip, on-demand
      verified SQLite backups in `/admin/backup`, and German Art. 13 / Art. 33–34
      compliance templates (`docs/datenschutz-patienten.md`,
      `docs/vorfall-prozess.md`).~~
- [x] ~~**Retention guard for all clinical records** *(0.26.8)* – deletion is
      refused before the ten-year period (§ 630f Abs. 3 BGB) for patients,
      assessments, treatment-log entries, prescriptions, documents, summaries,
      test results and patient-bound handouts. The **deadline is derived from all
      eight of those sources**, so a record holding only one of them still gets a
      deadline. The check runs **inside the deletion transaction**, and a failed
      owner lookup aborts the request instead of skipping the check. Deletion and
      audit entry share that transaction. An admin can override with a mandatory,
      logged reason (Art. 17 Abs. 3 DSGVO). Seven isolated tests cover one record
      type each; scheduling data and knowledge-base content stay deletable by
      design.~~
      - *Why this took three releases:* 0.26.6 added the check but left the deadline
        derived from four sources only, so it had nothing to compare against for the
        other four; an external review found that and 0.26.8 fixed it.
- [x] ~~**Vollständiger Patientenexport** – `GET/POST /admin/patient/{id}/export`,
      reachable from the admin patient list. A dialog selects the parts to include;
      the ZIP carries master data, assessments and their revisions, treatment log,
      appointments, prescriptions, tests, summaries, documents with the original
      files and the audit log, plus a README. Each export is logged. Art. 15/20
      DSGVO.~~
- [x] ~~**OWASP ASVS assessment matrix** – every level 1 and 2 requirement (253) plus
      7 selected level 3 requirements assessed against the vendored ASVS 5.0.0
      catalogue, with a status per requirement (*Verified*, *Implemented*,
      *Partial*, *Not met*, *Not tested*, *Not applicable*) and a code or test
      reference. Summary in `docs/security-assurance-report.md`. ZAP reports are now
      stored with the scanned version and commit in `$REPORT_DIR` of `tests/run-zap.sh`.
      Result (updated for 0.30.1): 23 verified, 84 implemented, 49 partial, 10 not met, 20 not tested.~~
- [x] ~~**Befundrevisionen / Änderungshistorie** – every assessment save stores the
      previous content in an immutable revision table (migration 20) with author,
      timestamp and an optional reason. Revisions are listed on the assessment page
      and readable individually; `UPDATE` on them is rejected by a database trigger.
      § 630f Abs. 2 BGB.~~
- [x] ~~**Aufbewahrung und Löschschutz** – deletion before the ten-year period
      (§ 630f Abs. 3 BGB) is blocked with a clear message; an admin can override
      with a mandatory, logged reason (Art. 17 Abs. 3 DSGVO). The date is the last
      documented treatment plus `PHYSIOBASE_RETENTION_YEARS`.~~
- [x] ~~**Browser end-to-end tests** – Playwright suite in `tests/e2e` against a
      throw-away instance: login/navigation, the JavaScript test search in an
      assessment, and Ctrl+S saving. Runner `tests/run-e2e.sh`.~~
- [x] ~~**Blankoverordnung end-to-end** – the data model, the UI, diagnostic
      measures, create/edit round trips and the HTTP flow are covered by tests;
      appointments can be linked and completed, the prescription kind is locked
      once appointments exist, and closing with open appointments requires
      confirmation. A test with a linked appointment first exposed that blanko
      prescriptions (0 prescribed units) were refused as "units exhausted"; fixed
      in 0.27.4.~~
- [x] ~~**Paginate the patient page** – assessments and sessions show the newest
      20 rows, `?alle=1` reveals the rest, and the print view stays complete
      (`patientspage_test.go`).~~
- [x] ~~**Notification centre for every user** – a bell in the top bar with an unread
      counter and a dropdown, for every signed-in user including reception. Notices
      are practice announcements or collected RSS/Atom items; selecting one opens the
      linked page and never performs an action, and the read state is per user.
      Admins publish notices and subscribe feeds (public https only) under
      `/admin/hinweise`; a background job refreshes the feeds every six hours and
      fills the same list. A sidebar tab "Neuigkeiten" lists the notices grouped by
      date with a source filter and an unread badge. The demo ships a welcome
      notice. Released in 0.27.3 and 0.27.4.~~
- [x] ~~**Prescriptions for several professions, plus a free prescription** – one
      button per profession in the patient page (Physio, Ergo, Logo …), the
      professions are chosen in the admin area and only the enabled ones appear.
      Every prescription records its profession (migration 23) and keeps the
      existing GKV/private rules. GKV catalogues with positions, prices and copay are
      built in for physiotherapy (valid from 01.01.2026) and for occupational therapy
      and speech therapy (valid from 01.07.2026); the measures are pulled from the
      catalogue into the form. A free prescription carries measures as text without
      fixed prices, prescription fee or GKV deadlines, and its units may stay open
      through the blanko checkbox. Released in 0.27.2 and 0.27.3.~~
- [x] ~~**Modular assessment forms** – forms are data: validated packages in the
      `physiobase-form/1` format, installed from the admin area by upload or https
      folder, one practice default and a searchable picker per assessment;
      “Re-Befund” copies an assessment from its row. Every assessment records its
      form (migration 22), and the demo ships the occupational and speech therapy
      examples from the community repository. No version freezing in the alpha
      (0.27.0).~~
- [x] ~~**Reception / assistant role** – third role next to admin and therapist.
      Reception uses appointments, blocked times, notes, patient master data and its
      own account; clinical content and `/admin` answer 404, enforced server-side in
      one guard, and the navigation only shows what the role may open. Migration 21
      rebuilds `users` for the new CHECK constraint; covered by `roles_test.go` and
      `m21_test.go` (0.27.0).~~
- [x] ~~**GKV and private prescription management** - multiple prescriptions per
      patient, prescription details and historical tariff snapshots, linked
      appointments with multiple measures, planned/completed unit tracking and early
      closure with a reason. Includes 51 regular GKV physiotherapy positions and
      rates effective 01.01.2026. Released in 0.24.0 and included in 0.24.1.~~
- [x] ~~**Security and quality hardening** - bounded repeated-appointment allocation,
      validated internal redirect targets, and Secure preference cookies on HTTPS
      deployments (0.24.1).~~
- [x] ~~**Admin strong authentication (opt-in)** - setting
      `PHYSIOBASE_ADMIN_STRONG_AUTH=1` requires a fresh TOTP/recovery code or
      passkey confirmation before an Admin account can access the application;
      `/konto` remains available for factor setup. The signed, HttpOnly step-up
      cookie expires after 15 minutes; the setting is off by default (0.23.0).~~
- [x] ~~**Patient directory usability** - the everyday patient list searches live,
      orders patients by last edit (newest first), shows eight at a time and offers
      previous/next controls; Admin has a separate directory containing active and
      archived patients (0.23.0).~~
- [x] ~~**Assessment search** - search active patients, assessment titles and text
      values in assessment JSON from `/befunde`, with patient and assessment links (0.23.0).~~
- [x] ~~**Note editing and therapist selection** - calendar notes can be edited;
      the therapist selector uses checkboxes with Shift-range selection; the Admin
      link is available to admins in the sidebar (0.22.0).~~
- [x] ~~**Calendar and quick-create polish** - legacy generated note titles remain
      optional, timed note cards link to their editor, and the quick-create dialog
      reports loading/errors and handles empty lists (0.23.0).~~
- [x] ~~**Quick create dialog** - a dialog reachable from every page ("+ Neu" in the
      sidebar, "+ Termin" in the calendar header, right click or long press on free
      space in the day plan) creates an appointment, a blocked time or a note without
      leaving the page, pre-filled with the clicked date, time and therapist. Lists
      come from `GET /api/quick` on first open; the forms post to the existing
      endpoints, so validation and conflict checks stay in one place. Without
      JavaScript the menu entries stay plain links to the forms on the appointments
      page (0.21.0)~~
- [x] ~~**All-day and multi-day calendar entries, plus free notes** - appointments and
      blocked times can be marked as all-day with an inclusive date range ("until"
      counts), stored as midnight of the first day plus days * 1440 minutes, so the
      daylight saving change never shifts the range. All-day entries appear as a band
      above the time grid (day view), as cards in the week view and in the day print,
      and a timed appointment inside one is flagged as a conflict. New: free calendar
      notes (no patient, no block) for reminders such as "order the prescription",
      optionally bound to a therapist. Patient calendar feeds export all-day
      appointments as DATE values. Migration 15 (0.20.0)~~
- [x] ~~**Date of birth as a real date** - the field accepts a date, a year or an
      age; the value is stored as an ISO date plus its precision (day, month, year,
      or age derived from a birth year), shown by one `dobLabel` helper on screen and
      in print, and unreadable legacy values keep their original text. A one-time
      start-up pass normalises existing records. Migration 13 adds `dob_precision`
      and `dob_raw` (0.16.0)~~
- [x] ~~**Calendar readability** - blocks show the last name and the first initial
      (for example "Müller H.") instead of the full name and the time; the time axis
      is labelled every 20 minutes and hovering a block lights up its time span in
      the left column, so a 40-minute appointment highlights two 20-minute fields
      (0.16.0)~~
- [x] ~~**Home page as dashboard, navigation in a collapsible sidebar** - the start
      page is a dashboard: the day plan per therapist, patients seen in the last week,
      assessments due for a follow-up, recently changed knowledge entries, a search
      field and the most common actions. The knowledge base moved to `/wissen` (old
      links with query parameters redirect). A persistent left sidebar with the areas
      (patients, knowledge, tests, handouts, appointments, account), collapsible per
      device via cookie and a drawer on narrow screens; server-rendered, no framework
      (0.15.0)~~
- [x] ~~**Test history as a chart** - the score of a test over time in the patient
      profile as a server-rendered SVG sparkline with a trend indicator and the
      comparison to the previous assessment, plus a dedicated history page with the
      full chart (0.15.0)~~
- [x] ~~**Installable web app (PWA, stage 1)** - `/manifest.webmanifest` served with the
      practice name, short name, standalone display and theme colour; the manifest uses
      **the logo the practice configured** (SVG as `any`, raster images with their size)
      instead of a generated icon, plus `theme-color`, `apple-touch-icon` and
      `apple-mobile-web-app-*`; a "add to home screen" hint on the login page;
      `worker-src` and `manifest-src` in the CSP so stage 2 can register a service
      worker; manifest and icons reachable without a login (0.14.0)~~
- [x] ~~**Wording in the inspection section** - the term "Haltung" is scientifically
      contested: static alignment is a weak predictor of pain, inter-rater agreement
      of postural judgements is moderate at best, and "posture faults" as an
      indication are not supported (Slater et al., "Sit Up Straight: Time to
      Re-evaluate", JOSPT 2019; Lederman, "The fall of the postural-structural-
      biomechanical model", 2011). The field now says "Alignment" and the
      "Subjektive Wahrnehmung (Suggestiv)" field asks for the impression from the
      patient's report **and** from the inspection (0.13.8)~~
- [x] ~~**Assessment form polish** - section "Assessments - Notizen" renamed to
      "Tests/Assessments"; the header prints an age entered as "45" as "45 Jahre"
      (date and year keep the "geb." label, one `dobLabel` helper for screen and
      print); the printout drops table columns without values (empty "Subtyp (nur
      nozizeptiv)" disappears, the input form and the comparison keep all columns);
      inspection gained a field "Subjektive Wahrnehmung (Suggestiv)"; the yellow
      flag "Niedergeschlagenheit, Angst, Stress" became "Depressive/pessimistische
      Symptomatik" and the yellow flags gained their own "Bewertung & Vorgehen"
      field like the red flags (0.13.7)~~
- [x] ~~**Faster test runs and testable logic** - `t.Parallel()` in all web tests
      plus `-p`/`-parallel` in the pipelines: the suite dropped from ~170 s to ~25 s.
      `patientTests` and `questionnaireHistory` were split into pure functions
      (`mergeTestResults`, `buildQuestionnaireHistory`, `applyResult`, `newerThan`)
      with their own unit tests, including the date rule (a newer assessment beats a
      single run, the same date stays with the single run) and corrupt data. A
      `Makefile` wraps the container-based checks (`make test|check|fuzz|coverage`)
      (0.13.3)~~
- [x] ~~**Test suite without artificial waits** - the brute-force pauses after a failed
      attempt and the bcrypt cost are configurable (`PHYSIOBASE_TEST_NO_DELAY`,
      `PHYSIOBASE_BCRYPT_COST`), set by the test suite itself; production keeps the
      real values. `make test` now runs in about 20-25 s (0.13.4)~~
- [x] ~~**Test hardening and reproducible image** - migration test from every
      intermediate schema version, backup/restore round trip with
      `integrity_check`, five fuzz targets for input that comes from outside
      (assessment JSON, questionnaire schemas, legacy import files, TOTP codes),
      SMTP delivery against a fake server (which caught `a@b` being accepted as an
      address), route/permission matrix for 15 routes and a 404 test for unknown
      ids; CI now runs `-shuffle=on`, writes a coverage report as an artifact,
      runs the fuzz targets with a short budget, sets `go mod verify`, and treats
      `govulncheck` as blocking again; base images are pinned by digest and the
      binary builds reproducibly (`-buildvcs=false -buildid=`, verified by two
      identical builds) (0.13.2)~~
- [x] ~~**Faster test search and deleting from lists** - clicking the search field
      lists every test, typing filters letter by letter, arrow keys and Enter pick
      one; entries can be deleted from the knowledge list and appointments from the
      overview, each with the confirmation step (0.12.0)~~
- [x] ~~**Free assessments included** - 13 free, evidence-based instruments (Berg
      Balance Scale, Mini-BESTest, FAC, Trunk Control Test, TUG, 10 m walk test,
      6MWT, 30 s chair stand, 5xSTS, 4-stage balance, functional reach, SPPB, PSFS)
      with scale, cut-offs and reference; licensed instruments stay with the
      practice. Pain (NRS) and PSFS already live in the assessment form.
      `physiobase seed-assessments` adds them to an existing database (0.13.0)~~
- [x] ~~**Two-factor sign-in** - optional TOTP per user (Google Authenticator, Aegis,
      1Password, Vaultwarden …), QR code for setup, eight one-time recovery codes,
      admin reset when the device is lost (0.10.0)~~
- [x] ~~**Roadmap tab in the forge** - this file is shown as a tab in the project
      view, including the open/done counter~~
- [x] ~~**Extended patient master data** - address, occupation, insurance, family
      doctor, other physicians, self-payer / private / subsidy / employers'
      liability (0.9.3)~~
- [x] ~~**Tests on patients** - search inside the assessment, dedicated block in the
      patient overview, result and repeat run without an assessment, demo data
      (0.9.2)~~
- [x] ~~**Custom stamp symbols** - manage symbols via `/admin/symbole`; built-in
      symbol labels and characters are editable without changing stable keys or the
      appearance of existing stamps (0.9.1, built-in overrides in 0.23.0)~~
- [x] ~~**Body chart with stamps, pain sources (P1, P2 ...), scoring questionnaires**
      (0.9.0)~~

## Versioning

Semantic versioning, pre-1.0 with a fixed rule so the numbers stay informative:

| Change | Version |
|---|---|
| New feature, new field, new page, database migration | `0.<minor>.0` – 0.10.0, 0.11.0, 0.12.0 … |
| Bug fix only, no new function, no migration | `0.<minor>.<patch>` – 0.10.1, 0.10.2 … |
| First stable release | `1.0.0` |

Rules:

- A migration always means a new minor version, so "do I need a backup before
  updating?" depends only on the second number.
- Patch releases never change the database schema and never remove a feature, so
  they are safe on a running practice.
- Breaking changes are allowed before 1.0.0, but they are called out in the
  release notes.
- Dates in the repository, in releases and in the app: `TT.MM.JJJJ`. Units metric.

### What 1.0.0 requires

- Data model settled: no migration that rewrites patient data, only additive ones.
- Backup and restore in the UI, tested on a real copy of a practice database.
- Reports, handouts and summaries printed without manual fixes.
- Every "Next" item on this roadmap done or moved to a later release on purpose.
- One full release cycle (four weeks) on the live practice instance without a
  data-loss incident.

After 1.0.0 the same table applies with the major digit in front: features bump
`1.<minor>.0`, fixes `1.<minor>.<patch>`, breaking changes `2.0.0`.

## Release process

1. Bump `internal/version/version.go` according to the table above; update the
   release notes and the roadmap's Done section.
2. Run `make check` locally. The Forge pipeline additionally runs fuzz targets and
   scans the release image with Trivy.
3. Commit and create the annotated tag `vX.Y.Z`. Push to the two supported remotes
   explicitly (never use the multi-push `origin`, which also targets GitLab):
   `git push forge-helios:physiobase master vX.Y.Z` and
   `git push github master vX.Y.Z`.
4. Wait for both Forge pipelines (master and tag) to finish successfully. Confirm
   that the tag pipeline published `forge.gpl-nas.de/physiobase:vX.Y.Z` and
   `:latest` and that the image scan completed.
5. Create a GitHub release with the English changelog:
   `scripts/github-release.sh vX.Y.Z [notes.md]`. Include highlights, details and
   upgrade instructions. Every release from 0.15.0 on gets a changelog.
6. Sync the GitHub wiki without targeting GitLab:
   `env WIKI_URL=https://github.com/dobo290/physiobase.wiki.git scripts/wiki-sync.sh`.
7. Deploy only the published tag. On helios use
   the operator's deploy script; verify the version and `healthz` on
   both Live and Demo. Never build a deployment image locally.
