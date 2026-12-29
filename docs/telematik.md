# Telematics Infrastructure (TI), KIM, and e-Prescription (*eVerordnung*)

**As of:** 28.12.2026  
**Status:** Early assessment and architectural framing (no production integration yet).

This document summarizes the regulatory and technical framework for a future
integration of PhysioBase with the German *Telematikinfrastruktur* (TI).

## Regulatory and Timeline Framework

- **§ 360 Abs. 7 SGB V:** Starting **01.01.2027**, care providers named in § 360
  Abs. 2 sentence 1 and psychotherapists are required to issue remedy
  prescriptions (*Heilmittelverordnungen*) electronically using TI services and
  components.
- **Electronic billing (GKV-DTA):** Technical Annex 1 Version 22 (as of
  18.12.2026) applies starting **01.02.2027**, with a 3-month transition period
  for Version 21 through **30.04.2027**.
- The current local DTA preflight in PhysioBase (`/rezept/{id}/abrechnung/dta`)
  supports TA 21 and TA 22 preparation, validates § 293 SGB V IK check digits,
  and generates an unsigned local `UNB`..`UNZ` EDIFACT envelope plus `.auf`
  order-file preview with no transmission and no billing-status change (see
  [dta-302.md](dta-302.md)).

## Relevant TI Components

| Component | Role | Implications for PhysioBase |
|---|---|---|
| **TI Access / TI Gateway** | Protected connection into the health network (gradually replacing classic connectors) | Encapsulate integration behind a clean adapter interface rather than binding directly to a single hardware device. |
| **SMC-B / eHBA** | Institutional / health-professional smart cards for authentication and signing | Key material stays inside the approved TI environment — never inside SQLite or the container. |
| **KIM** | Secure health-sector messaging with entries in the KIM address directory (SMC-B/HBA holders) | Most realistic first use case: encrypted transfer of assessments/reports to partner practices without insecure e-mail. |
| **e-Prescription (*eVerordnung* / eVO)** | Electronic retrieval of remedy prescriptions via the TI specialist service | Requires identity verification, fetch/lock logic, signature verification, and full mapping onto the existing `prescriptions` model. |

## Architectural Guidelines for PhysioBase

1. **Core stays offline-capable:** The core principles (single Go binary, single
   SQLite file, no cloud requirement) remain untouched. TI capabilities are
   added strictly as optional, separately configured integrations.
2. **No key material in the app database:** SMC-B/eHBA credentials, PINs and KIM
   certificates are not stored inside PhysioBase.
3. **Phased rollout:**
   - Phase 1: Close internal data-model gaps for eVO and complete local DTA
     preparation (TA 22, IK/recipient routing, test envelopes; external
     certificates and acceptance testing remain open).
   - Phase 2: Optional KIM adapter talking to an external TI gateway / KIM
     client service (LAN-only or mTLS).
   - Phase 3: eVO retrieval and status feedback once the relevant gematik
     specifications are finalized and accepted.

## Sources (checked locally on 28.12.2026)

- § 360 SGB V (`gesetze-im-internet.de`)
- gematik: `heilmittelerbringende`, `kim`, `ti`, `e-rezept`
- GKV-Datenaustausch: Technical Annex 1 Version 21 & Version 22 (as of 18.12.2026) and TA 3 Version 21
