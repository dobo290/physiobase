package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

var (
	ErrPrescriptionClosed     = errors.New("verordnung ist abgeschlossen")
	ErrPrescriptionUnits      = errors.New("verordnete Behandlungseinheiten sind ausgeschöpft")
	ErrAppointmentInFuture    = errors.New("ein zukünftiger Termin kann nicht als durchgeführt markiert werden")
	ErrPrescriptionWrongOwner = errors.New("verordnung gehört nicht zu diesem Patienten")
)

type PrescriptionMeasure struct {
	ID, PrescriptionID int64
	Position           int
	Code, Name         string
	Kind               string // "treatment" oder "diagnostic"
	FindingNotes       string
	Units              int
	UnitPriceCents     int64
	CopayCents         int64
	PriceSource        string
	PriceValidFrom     string
}

type Prescription struct {
	ID, PatientID, PreviousID                          int64
	Kind, Profession, Status                           string
	Date, ValidUntil                                   string
	Urgent                                             bool
	PrescribedUnits                                    int
	DoctorName, DoctorPractice, DoctorLANR, DoctorBSNR string
	InsurerName, InsuredNumber, InsuredStatus          string
	Diagnosis, ICD10, DiagnosisGroup, LeadingSymptom   string
	TherapyFrequency                                   string
	HouseVisit, ReportRequested, CopayExempt           bool
	Blanko                                             bool
	TherapyGoal, MedicalNotes                          string
	PrescriptionFeeCents                               int64
	ClosureReason                                      string
	ClosedAt                                           time.Time
	Version                                            int64
	Measures                                           []PrescriptionMeasure
	DiagnosticMeasures                                 []PrescriptionMeasure
	CompletedUnits, PlannedUnits                       int
	RemainingUnits, UnplannedUnits                     int
	EstimatedValueCents, EstimatedCopayCents           int64
	HasEstimatedValue                                  bool
	PatientName                                        string
}

const prescriptionColumns = `id, patient_id, COALESCE(previous_id,0), kind, profession, status, prescription_date, valid_until, urgent,
	blanko, prescribed_units, doctor_name, doctor_practice, doctor_lanr, doctor_bsnr, insurer_name, insured_number, insured_status,
	diagnosis, icd10, diagnosis_group, leading_symptom, therapy_frequency, house_visit, report_requested, therapy_goal, medical_notes,
	copay_exempt, prescription_fee_cents, closure_reason, COALESCE(closed_at,0), version`

func scanPrescription(sc scanner) (Prescription, error) {
	var p Prescription
	var urgent, houseVisit, report, exempt, blanko bool
	var closedAt int64
	err := sc.Scan(&p.ID, &p.PatientID, &p.PreviousID, &p.Kind, &p.Profession, &p.Status, &p.Date, &p.ValidUntil, &urgent,
		&blanko, &p.PrescribedUnits, &p.DoctorName, &p.DoctorPractice, &p.DoctorLANR, &p.DoctorBSNR,
		&p.InsurerName, &p.InsuredNumber, &p.InsuredStatus, &p.Diagnosis, &p.ICD10, &p.DiagnosisGroup,
		&p.LeadingSymptom, &p.TherapyFrequency, &houseVisit, &report, &p.TherapyGoal, &p.MedicalNotes, &exempt,
		&p.PrescriptionFeeCents, &p.ClosureReason, &closedAt, &p.Version)
	p.Urgent, p.HouseVisit, p.ReportRequested, p.CopayExempt, p.Blanko = urgent, houseVisit, report, exempt, blanko
	if closedAt != 0 {
		p.ClosedAt = time.Unix(closedAt, 0)
	}
	return p, err
}

func (s *Store) Prescriptions(ctx context.Context, patientID int64) ([]Prescription, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+prescriptionColumns+` FROM prescriptions WHERE patient_id=? ORDER BY prescription_date DESC,id DESC`, patientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Prescription
	for rows.Next() {
		p, err := scanPrescription(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if err := s.enrichPrescription(ctx, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) Prescription(ctx context.Context, id int64) (Prescription, error) {
	p, err := scanPrescription(s.db.QueryRowContext(ctx, `SELECT `+prescriptionColumns+` FROM prescriptions WHERE id=?`, id))
	if err != nil {
		return Prescription{}, notFound(err)
	}
	if err := s.enrichPrescription(ctx, &p); err != nil {
		return Prescription{}, err
	}
	return p, nil
}

func (s *Store) enrichPrescription(ctx context.Context, p *Prescription) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id,prescription_id,position,code,name,kind,finding_notes,prescribed_units,unit_price_cents,copay_cents,price_source,price_valid_from
		FROM prescription_measures WHERE prescription_id=? ORDER BY position,id`, p.ID)
	if err != nil {
		return err
	}
	if err := func() error {
		defer rows.Close()
		for rows.Next() {
			var m PrescriptionMeasure
			if err := rows.Scan(&m.ID, &m.PrescriptionID, &m.Position, &m.Code, &m.Name, &m.Kind, &m.FindingNotes, &m.Units,
				&m.UnitPriceCents, &m.CopayCents, &m.PriceSource, &m.PriceValidFrom); err != nil {
				return err
			}
			if m.Kind == "diagnostic" {
				p.DiagnosticMeasures = append(p.DiagnosticMeasures, m)
			} else {
				p.Measures = append(p.Measures, m)
			}
		}
		return rows.Err()
	}(); err != nil {
		return err
	}
	var completed, planned int
	if err := s.db.QueryRowContext(ctx, `SELECT
		COALESCE((SELECT sum(treatment_units) FROM appointments WHERE prescription_id=? AND completed_at IS NOT NULL AND cancelled=0),0),
		COALESCE((SELECT sum(treatment_units) FROM appointments WHERE prescription_id=? AND completed_at IS NULL AND cancelled=0),0)`,
		p.ID, p.ID).Scan(&completed, &planned); err != nil {
		return err
	}
	p.CompletedUnits, p.PlannedUnits = completed, planned
	p.RemainingUnits = max(0, p.PrescribedUnits-completed)
	if p.Status == "closed" {
		p.RemainingUnits = 0
	} else {
		p.UnplannedUnits = max(0, p.PrescribedUnits-completed-planned)
	}
	var allocated int
	var estimated int64
	validPrices := len(p.Measures) > 0
	for _, m := range p.Measures {
		if m.Units == 0 {
			validPrices = false
			continue
		}
		allocated += m.Units
		if m.UnitPriceCents <= 0 {
			validPrices = false
			continue
		}
		estimated += int64(m.Units) * m.UnitPriceCents
	}
	if len(p.Measures) == 1 && p.Measures[0].Units == 0 && p.Measures[0].UnitPriceCents > 0 {
		allocated = p.PrescribedUnits
		estimated = int64(p.PrescribedUnits) * p.Measures[0].UnitPriceCents
		validPrices = true
	}
	if allocated == p.PrescribedUnits && validPrices {
		p.EstimatedValueCents, p.HasEstimatedValue = estimated, true
		if p.Kind == "gkv" && !p.CopayExempt {
			copay := p.PrescriptionFeeCents
			for _, m := range p.Measures {
				units := m.Units
				if units == 0 && len(p.Measures) == 1 {
					units = p.PrescribedUnits
				}
				copay += int64(units) * m.CopayCents
			}
			p.EstimatedCopayCents = copay
		}
	}
	return nil
}

func validatePrescription(p Prescription) error {
	if p.Kind != "gkv" && p.Kind != "private" && p.Kind != "free" {
		return errors.New("ungültige Verordnungsart")
	}
	if p.Profession == "" || !KnownProfession(p.Profession) {
		return errors.New("ungültige Berufsgruppe")
	}
	if _, err := time.Parse("2006-01-02", p.Date); err != nil {
		return errors.New("gültiges Verordnungsdatum erforderlich")
	}
	// Blankoverordnung: der Arzt gibt keine Einheitenzahl vor, der Therapeut
	// bestimmt sie nach Befund. Normale Verordnungen brauchen 1-500 Einheiten.
	if !p.Blanko && p.Kind != "free" && (p.PrescribedUnits < 1 || p.PrescribedUnits > 500) {
		return errors.New("1 bis 500 Behandlungseinheiten sind erforderlich")
	}
	if (p.Blanko || p.Kind == "free") && p.PrescribedUnits < 0 {
		return errors.New("behandlungseinheiten dürfen nicht negativ sein")
	}
	if p.Kind == "private" && p.ValidUntil != "" {
		if _, err := time.Parse("2006-01-02", p.ValidUntil); err != nil {
			return errors.New("das Gültigkeitsdatum der Privatverordnung ist ungültig")
		}
	}
	if len(p.Measures) == 0 && len(p.DiagnosticMeasures) == 0 {
		return errors.New("mindestens eine Maßnahme ist erforderlich")
	}
	allocated := 0
	all := append(append([]PrescriptionMeasure{}, p.Measures...), p.DiagnosticMeasures...)
	for _, m := range all {
		if strings.TrimSpace(m.Name) == "" {
			return errors.New("maßnahmen benötigen eine Bezeichnung")
		}
		if m.Units < 0 || m.UnitPriceCents < 0 || m.CopayCents < 0 {
			return errors.New("einheiten und Beträge dürfen nicht negativ sein")
		}
		allocated += m.Units
	}
	if !p.Blanko && p.Kind != "free" && allocated > p.PrescribedUnits {
		return errors.New("die Maßnahmen-Einheiten überschreiten die Verordnungsmenge")
	}
	return nil
}

func (s *Store) CreatePrescription(ctx context.Context, p Prescription) (int64, error) {
	if p.Profession == "" {
		p.Profession = "physiotherapy"
	}
	if err := validatePrescription(p); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if p.PreviousID > 0 {
		var owner int64
		if err := tx.QueryRowContext(ctx, `SELECT patient_id FROM prescriptions WHERE id=?`, p.PreviousID).Scan(&owner); err != nil {
			return 0, notFound(err)
		}
		if owner != p.PatientID {
			return 0, ErrPrescriptionWrongOwner
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO prescriptions (
		patient_id,previous_id,kind,profession,status,prescription_date,valid_until,urgent,blanko,prescribed_units,
		doctor_name,doctor_practice,doctor_lanr,doctor_bsnr,insurer_name,insured_number,insured_status,
		diagnosis,icd10,diagnosis_group,leading_symptom,therapy_frequency,house_visit,report_requested,therapy_goal,medical_notes,
		copay_exempt,prescription_fee_cents)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		p.PatientID, nullID(p.PreviousID), p.Kind, p.Profession, "open", p.Date, p.ValidUntil, p.Urgent, p.Blanko, p.PrescribedUnits,
		p.DoctorName, p.DoctorPractice, p.DoctorLANR, p.DoctorBSNR, p.InsurerName, p.InsuredNumber, p.InsuredStatus,
		p.Diagnosis, p.ICD10, p.DiagnosisGroup, p.LeadingSymptom, p.TherapyFrequency, p.HouseVisit, p.ReportRequested,
		p.TherapyGoal, p.MedicalNotes, p.CopayExempt, p.PrescriptionFeeCents)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	allMes := append([]PrescriptionMeasure{}, p.Measures...)
	allMes = append(allMes, p.DiagnosticMeasures...)
	if err := savePrescriptionMeasures(ctx, tx, id, allMes); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE patients SET updated_at=unixepoch() WHERE id=?`, p.PatientID); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func (s *Store) UpdatePrescription(ctx context.Context, p Prescription) error {
	if p.Profession == "" {
		p.Profession = "physiotherapy"
	}
	if err := validatePrescription(p); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var status, existingKind, existingProfession string
	var existingVersion int64
	if err := tx.QueryRowContext(ctx, `SELECT status,kind,profession,version FROM prescriptions WHERE id=? AND patient_id=?`, p.ID, p.PatientID).Scan(&status, &existingKind, &existingProfession, &existingVersion); err != nil {
		return notFound(err)
	}
	if p.Version > 0 && existingVersion != p.Version {
		return ErrVersionConflict
	}
	if status != "open" {
		return ErrPrescriptionClosed
	}
	if p.Kind != existingKind || p.Profession != existingProfession {
		var linked int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM appointments WHERE prescription_id=?`, p.ID).Scan(&linked); err != nil {
			return err
		}
		if linked > 0 {
			return errors.New("die Verordnungsart kann nach der Zuordnung zu Terminen nicht mehr geändert werden")
		}
	}
	if p.PreviousID == p.ID && p.ID > 0 {
		return errors.New("eine Verordnung kann nicht ihre eigene Vorgängerverordnung sein")
	}
	if p.PreviousID > 0 {
		var owner int64
		if err := tx.QueryRowContext(ctx, `SELECT patient_id FROM prescriptions WHERE id=?`, p.PreviousID).Scan(&owner); err != nil {
			return notFound(err)
		}
		if owner != p.PatientID {
			return ErrPrescriptionWrongOwner
		}
		var cycle bool
		if err := tx.QueryRowContext(ctx, `WITH RECURSIVE chain(id) AS (
			SELECT ? UNION SELECT rx.previous_id FROM prescriptions rx JOIN chain c ON rx.id=c.id WHERE rx.previous_id IS NOT NULL
		) SELECT EXISTS(SELECT 1 FROM chain WHERE id=?)`, p.PreviousID, p.ID).Scan(&cycle); err != nil {
			return err
		}
		if cycle {
			return errors.New("die Vorgängerverordnung würde eine Kreisverknüpfung erzeugen")
		}
	}
	var reserved int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(treatment_units),0) FROM appointments WHERE prescription_id=? AND cancelled=0`, p.ID).Scan(&reserved); err != nil {
		return err
	}
	if !p.Blanko {
		if p.PrescribedUnits < reserved {
			return ErrPrescriptionUnits
		}
	}
	res, err := tx.ExecContext(ctx, `UPDATE prescriptions SET previous_id=?,kind=?,profession=?,prescription_date=?,valid_until=?,urgent=?,blanko=?,prescribed_units=?,
		doctor_name=?,doctor_practice=?,doctor_lanr=?,doctor_bsnr=?,insurer_name=?,insured_number=?,insured_status=?,
		diagnosis=?,icd10=?,diagnosis_group=?,leading_symptom=?,therapy_frequency=?,house_visit=?,report_requested=?,therapy_goal=?,medical_notes=?,
		copay_exempt=?,prescription_fee_cents=?,version=version+1,updated_at=unixepoch() WHERE id=? AND version=?`,
		nullID(p.PreviousID), p.Kind, p.Profession, p.Date, p.ValidUntil, p.Urgent, p.Blanko, p.PrescribedUnits,
		p.DoctorName, p.DoctorPractice, p.DoctorLANR, p.DoctorBSNR, p.InsurerName, p.InsuredNumber, p.InsuredStatus,
		p.Diagnosis, p.ICD10, p.DiagnosisGroup, p.LeadingSymptom, p.TherapyFrequency, p.HouseVisit, p.ReportRequested,
		p.TherapyGoal, p.MedicalNotes, p.CopayExempt, p.PrescriptionFeeCents, p.ID, existingVersion)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrVersionConflict
	}
	allMeasures := append([]PrescriptionMeasure{}, p.Measures...)
	allMeasures = append(allMeasures, p.DiagnosticMeasures...)
	if err := updatePrescriptionMeasures(ctx, tx, p.ID, allMeasures); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE patients SET updated_at=unixepoch() WHERE id=?`, p.PatientID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func savePrescriptionMeasures(ctx context.Context, tx *sql.Tx, id int64, measures []PrescriptionMeasure) error {
	for i, m := range measures {
		if m.Name == "" {
			continue
		}
		if m.Units < 0 || m.UnitPriceCents < 0 || m.CopayCents < 0 {
			return errors.New("einheiten und Beträge dürfen nicht negativ sein")
		}
		kind := m.Kind
		if kind != "treatment" && kind != "diagnostic" {
			kind = "treatment"
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO prescription_measures
			(prescription_id,position,code,name,kind,finding_notes,prescribed_units,unit_price_cents,copay_cents,price_source,price_valid_from)
			VALUES (?,?,?,?,?,?,?,?,?,?,?)`, id, i, m.Code, m.Name, kind, m.FindingNotes, m.Units, m.UnitPriceCents,
			m.CopayCents, m.PriceSource, m.PriceValidFrom); err != nil {
			return err
		}
	}
	return nil
}

func updatePrescriptionMeasures(ctx context.Context, tx *sql.Tx, id int64, measures []PrescriptionMeasure) error {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM prescription_measures WHERE prescription_id=?`, id)
	if err != nil {
		return err
	}
	existing := make(map[int64]bool)
	if err := func() error {
		defer rows.Close()
		for rows.Next() {
			var measureID int64
			if err := rows.Scan(&measureID); err != nil {
				return err
			}
			existing[measureID] = true
		}
		return rows.Err()
	}(); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE prescription_measures SET position=position+1000000 WHERE prescription_id=?`, id); err != nil {
		return err
	}
	kept := make(map[int64]bool)
	for i, m := range measures {
		if strings.TrimSpace(m.Name) == "" {
			continue
		}
		if m.Units < 0 || m.UnitPriceCents < 0 || m.CopayCents < 0 {
			return errors.New("einheiten und Beträge dürfen nicht negativ sein")
		}
		kind := m.Kind
		if kind != "treatment" && kind != "diagnostic" {
			kind = "treatment"
		}
		if m.ID > 0 {
			if !existing[m.ID] {
				return ErrNotFound
			}
			if _, err := tx.ExecContext(ctx, `UPDATE prescription_measures SET position=?,code=?,name=?,kind=?,finding_notes=?,prescribed_units=?,unit_price_cents=?,copay_cents=?,price_source=?,price_valid_from=? WHERE id=? AND prescription_id=?`,
				i, m.Code, m.Name, kind, m.FindingNotes, m.Units, m.UnitPriceCents, m.CopayCents, m.PriceSource, m.PriceValidFrom, m.ID, id); err != nil {
				return err
			}
			kept[m.ID] = true
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO prescription_measures
			(prescription_id,position,code,name,kind,finding_notes,prescribed_units,unit_price_cents,copay_cents,price_source,price_valid_from)
			VALUES (?,?,?,?,?,?,?,?,?,?,?)`, id, i, m.Code, m.Name, kind, m.FindingNotes, m.Units, m.UnitPriceCents,
			m.CopayCents, m.PriceSource, m.PriceValidFrom); err != nil {
			return err
		}
	}
	for measureID := range existing {
		if kept[measureID] {
			continue
		}
		var used int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM appointment_prescription_measures WHERE prescription_measure_id=?`, measureID).Scan(&used); err != nil {
			return err
		}
		if used > 0 {
			return errors.New("eine Maßnahme ist bereits Terminen zugeordnet und kann nicht entfernt werden")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM prescription_measures WHERE id=?`, measureID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ClosePrescription(ctx context.Context, id int64, reason string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var pid int64
	var status string
	var total int
	if err := tx.QueryRowContext(ctx, `SELECT patient_id,status,prescribed_units FROM prescriptions WHERE id=?`, id).Scan(&pid, &status, &total); err != nil {
		return notFound(err)
	}
	if status != "open" {
		return ErrPrescriptionClosed
	}
	var completed int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(treatment_units),0) FROM appointments WHERE prescription_id=? AND completed_at IS NOT NULL AND cancelled=0`, id).Scan(&completed); err != nil {
		return err
	}
	if completed < total && reason == "" {
		return errors.New("bei ungenutzten Behandlungseinheiten bitte einen Abschlussgrund angeben")
	}
	if _, err := tx.ExecContext(ctx, `UPDATE prescriptions SET status='closed',closure_reason=?,closed_at=unixepoch(),updated_at=unixepoch() WHERE id=?`, reason, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE patients SET updated_at=unixepoch() WHERE id=?`, pid); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) PrescriptionOptions(ctx context.Context, patientID int64) ([]Prescription, error) {
	ps, err := s.Prescriptions(ctx, patientID)
	if err != nil {
		return nil, err
	}
	out := ps[:0]
	for _, p := range ps {
		if p.Status == "open" {
			out = append(out, p)
		}
	}
	return out, nil
}

func (s *Store) PrescriptionMeasure(ctx context.Context, prescriptionID, measureID int64) (PrescriptionMeasure, error) {
	var m PrescriptionMeasure
	err := s.db.QueryRowContext(ctx, `SELECT id,prescription_id,position,code,name,prescribed_units,unit_price_cents,copay_cents,price_source,price_valid_from
		FROM prescription_measures WHERE prescription_id=? AND id=?`, prescriptionID, measureID).Scan(
		&m.ID, &m.PrescriptionID, &m.Position, &m.Code, &m.Name, &m.Units, &m.UnitPriceCents,
		&m.CopayCents, &m.PriceSource, &m.PriceValidFrom,
	)
	return m, notFound(err)
}

func (s *Store) DeletePrescription(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var patientID int64
	if err := tx.QueryRowContext(ctx, `SELECT patient_id FROM prescriptions WHERE id=?`, id).Scan(&patientID); err != nil {
		return notFound(err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM appointment_prescription_measures WHERE prescription_measure_id IN (SELECT id FROM prescription_measures WHERE prescription_id=?)`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM prescription_measures WHERE prescription_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE appointments SET prescription_id=NULL WHERE prescription_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM prescriptions WHERE id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE patients SET updated_at=unixepoch() WHERE id=?`, patientID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

func (s *Store) CheckPrescriptionOwner(ctx context.Context, id, patientID int64) error {
	var owner int64
	if err := s.db.QueryRowContext(ctx, `SELECT patient_id FROM prescriptions WHERE id=?`, id).Scan(&owner); err != nil {
		return notFound(err)
	}
	if owner != patientID {
		return ErrPrescriptionWrongOwner
	}
	return nil
}
