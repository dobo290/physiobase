package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Therapist struct {
	ID     int64
	Name   string
	Active bool
}

type AppointmentMeasure struct {
	MeasureID      int64
	Code           string
	Name           string
	Units          int
	UnitPriceCents int64
	UnitCopayCents int64
}

type Appointment struct {
	ID, PatientID, TherapistID                  int64
	PrescriptionID                              int64
	MeasureIDs                                  []int64
	Measures                                    []AppointmentMeasure
	UID                                         string
	Kind                                        string // "termin" (Patient) oder "block" (Sperrzeit, kein Patient)
	Start                                       time.Time
	Duration                                    int // Minuten (bei AllDay: Tage * 1440)
	TreatmentUnits                              int
	AllDay, Cancelled                           bool
	CompletedAt                                 time.Time
	UnitPriceCents, UnitCopayCents, ChargeCents int64
	Title, Location, Note, Payer                string
	MeasureName, MeasureCode                    string
	Sequence                                    int
	Updated                                     time.Time
	TherapistName, PatientName                  string
}

// End ist das exklusive Ende. Bei ganztägigen Einträgen wird über Kalendertage
// gerechnet, damit die Zeitumstellung keine Rolle spielt.
func (a Appointment) HasMeasure(id int64) bool {
	for _, measureID := range a.MeasureIDs {
		if measureID == id {
			return true
		}
	}
	return false
}

// MeasureUnits liefert die für eine Maßnahme hinterlegte Einheitenzahl dieses Termins.
func (a Appointment) MeasureUnits(id int64) int {
	for _, m := range a.Measures {
		if m.MeasureID == id && m.Units > 0 {
			return m.Units
		}
	}
	if a.TreatmentUnits > 0 {
		return a.TreatmentUnits
	}
	return 1
}

func (a Appointment) CopayChargeCents() int64 {
	if len(a.Measures) > 0 {
		var sum int64
		for _, m := range a.Measures {
			u := m.Units
			if u < 1 {
				u = max(1, a.TreatmentUnits)
			}
			sum += int64(u) * m.UnitCopayCents
		}
		return sum
	}
	return int64(a.TreatmentUnits) * a.UnitCopayCents
}

func (a Appointment) PlannedChargeCents() int64 {
	if len(a.Measures) > 0 {
		var sum int64
		for _, m := range a.Measures {
			u := m.Units
			if u < 1 {
				u = max(1, a.TreatmentUnits)
			}
			sum += int64(u) * m.UnitPriceCents
		}
		return sum
	}
	return int64(a.TreatmentUnits) * a.UnitPriceCents
}

func (a Appointment) End() time.Time {
	if a.AllDay {
		return a.Start.AddDate(0, 0, a.AllDayDays())
	}
	return a.Start.Add(time.Duration(a.Duration) * time.Minute)
}

// AllDayDays ist die Anzahl der Kalendertage eines ganztägigen Eintrags (mind. 1).
func (a Appointment) AllDayDays() int { return max(1, a.Duration/MinutesPerDay) }

// LastDay ist der letzte Tag eines ganztägigen Eintrags (Ende exklusiv).
func (a Appointment) LastDay() time.Time { return a.End().Add(-time.Minute) }

// MinutesPerDay ist die Dauer eines ganztägigen Eintrags pro Tag.
const MinutesPerDay = 24 * 60

func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand schlägt praktisch nie fehl
	}
	return hex.EncodeToString(b)
}

// ---------- Behandler ----------

func (s *Store) Therapists(ctx context.Context, activeOnly bool) ([]Therapist, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, active FROM therapists WHERE (? = 0 OR active = 1)
		ORDER BY active DESC, name COLLATE NOCASE`, activeOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Therapist
	for rows.Next() {
		var t Therapist
		if err := rows.Scan(&t.ID, &t.Name, &t.Active); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) CreateTherapist(ctx context.Context, name string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO therapists (name) VALUES (?)`, name)
	return err
}

func (s *Store) UpdateTherapist(ctx context.Context, t Therapist) error {
	_, err := s.db.ExecContext(ctx, `UPDATE therapists SET name = ?, active = ? WHERE id = ?`, t.Name, t.Active, t.ID)
	return err
}

// ---------- Termine ----------

const apptSelect = `SELECT a.id, a.uid, a.patient_id, COALESCE(a.therapist_id, 0), a.starts_at, a.duration_min, a.title,
	a.location, a.note, a.payer, a.cancelled, a.sequence, a.updated_at, COALESCE(t.name, ''), p.name, a.all_day,
	COALESCE(a.prescription_id,0), a.treatment_units, COALESCE(a.completed_at,0), a.unit_price_cents, a.unit_copay_cents, a.charge_cents,
	COALESCE((SELECT group_concat(name_snapshot,' + ') FROM appointment_prescription_measures WHERE appointment_id=a.id),''),
	COALESCE((SELECT group_concat(code_snapshot,', ') FROM appointment_prescription_measures WHERE appointment_id=a.id AND code_snapshot<>''),''),
	COALESCE((SELECT group_concat(prescription_measure_id,',') FROM appointment_prescription_measures WHERE appointment_id=a.id),'')
	FROM appointments a JOIN patients p ON p.id = a.patient_id LEFT JOIN therapists t ON t.id = a.therapist_id`

func scanAppt(sc scanner) (Appointment, error) {
	var a Appointment
	var start, upd, completed int64
	var measureIDs string
	err := sc.Scan(&a.ID, &a.UID, &a.PatientID, &a.TherapistID, &start, &a.Duration, &a.Title, &a.Location, &a.Note, &a.Payer,
		&a.Cancelled, &a.Sequence, &upd, &a.TherapistName, &a.PatientName, &a.AllDay,
		&a.PrescriptionID, &a.TreatmentUnits, &completed, &a.UnitPriceCents, &a.UnitCopayCents,
		&a.ChargeCents, &a.MeasureName, &a.MeasureCode, &measureIDs)
	a.Start, a.Updated = time.Unix(start, 0), time.Unix(upd, 0)
	if completed != 0 {
		a.CompletedAt = time.Unix(completed, 0)
	}
	if measureIDs != "" {
		for _, raw := range strings.Split(measureIDs, ",") {
			id, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				return Appointment{}, err
			}
			a.MeasureIDs = append(a.MeasureIDs, id)
		}
	}
	a.Kind = "termin"
	return a, err
}

type multiRowQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func loadAppointmentMeasures(ctx context.Context, q multiRowQueryer, appts []Appointment) error {
	if len(appts) == 0 {
		return nil
	}
	indexByID := make(map[int64]int, len(appts))
	args := make([]any, 0, len(appts))
	placeholders := make([]string, 0, len(appts))
	for i := range appts {
		if appts[i].ID <= 0 {
			continue
		}
		indexByID[appts[i].ID] = i
		args = append(args, appts[i].ID)
		placeholders = append(placeholders, "?")
	}
	if len(args) == 0 {
		return nil
	}
	// placeholders enthält ausschließlich "?"-Literale.
	query := `SELECT appointment_id, prescription_measure_id, code_snapshot, name_snapshot, units, unit_price_cents, unit_copay_cents
		FROM appointment_prescription_measures WHERE appointment_id IN (` + strings.Join(placeholders, ",") + `)
		ORDER BY appointment_id, prescription_measure_id` //nolint:gosec // G202
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var apptID int64
		var m AppointmentMeasure
		if err := rows.Scan(&apptID, &m.MeasureID, &m.Code, &m.Name, &m.Units, &m.UnitPriceCents, &m.UnitCopayCents); err != nil {
			return err
		}
		if idx, ok := indexByID[apptID]; ok {
			appts[idx].Measures = append(appts[idx].Measures, m)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range appts {
		a := &appts[i]
		if len(a.Measures) == 0 {
			continue
		}
		ids := make([]int64, 0, len(a.Measures))
		names := make([]string, 0, len(a.Measures))
		codes := make([]string, 0, len(a.Measures))
		hasCustomUnits := false
		for _, m := range a.Measures {
			if m.Units != a.TreatmentUnits {
				hasCustomUnits = true
			}
		}
		for _, m := range a.Measures {
			ids = append(ids, m.MeasureID)
			if hasCustomUnits {
				names = append(names, fmt.Sprintf("%d× %s", m.Units, m.Name))
			} else {
				names = append(names, m.Name)
			}
			if m.Code != "" {
				codes = append(codes, m.Code)
			}
		}
		a.MeasureIDs = ids
		a.MeasureName = strings.Join(names, " + ")
		a.MeasureCode = strings.Join(codes, ", ")
	}
	return nil
}

func (s *Store) appts(ctx context.Context, where string, args ...any) ([]Appointment, error) {
	rows, err := s.db.QueryContext(ctx, apptSelect+" "+where, args...)
	if err != nil {
		return nil, err
	}
	var out []Appointment
	if err := func() error {
		defer rows.Close()
		for rows.Next() {
			a, err := scanAppt(rows)
			if err != nil {
				return err
			}
			out = append(out, a)
		}
		return rows.Err()
	}(); err != nil {
		return nil, err
	}
	if err := loadAppointmentMeasures(ctx, s.db, out); err != nil {
		return nil, err
	}
	return out, nil
}

// LastTherapistForPrescription liefert den zuletzt verwendeten Behandler einer Verordnung (0 = keiner).
func (s *Store) LastTherapistForPrescription(ctx context.Context, prescriptionID int64) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(therapist_id, 0) FROM appointments
		WHERE prescription_id = ? AND therapist_id IS NOT NULL AND cancelled = 0
		ORDER BY starts_at DESC, id DESC LIMIT 1`, prescriptionID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// LastTherapistForPatient liefert den zuletzt verwendeten Behandler eines Patienten (0 = keiner).
func (s *Store) LastTherapistForPatient(ctx context.Context, patientID int64) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(therapist_id, 0) FROM appointments
		WHERE patient_id = ? AND therapist_id IS NOT NULL AND cancelled = 0
		ORDER BY starts_at DESC, id DESC LIMIT 1`, patientID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// PatientAppointments ab einem Zeitpunkt (Null-Zeit = alle), aufsteigend.
func (s *Store) PatientAppointments(ctx context.Context, pid int64, from time.Time) ([]Appointment, error) {
	var since int64
	if !from.IsZero() {
		since = from.Unix()
	}
	return s.appts(ctx, `WHERE a.patient_id = ? AND a.starts_at + a.duration_min * 60 > ? ORDER BY a.starts_at`, pid, since)
}

// AllPatientAppointments liefert sämtliche Termine eines Patienten, auch
// abgesagte – für den Patientenexport nach Art. 15 DSGVO.
func (s *Store) AllPatientAppointments(ctx context.Context, pid int64) ([]Appointment, error) {
	return s.appts(ctx, `WHERE a.patient_id = ? ORDER BY a.starts_at`, pid)
}

// AppointmentsBetween für die Praxisübersicht, optional nach Behandler gefiltert.
// Geliefert wird alles, was den Zeitraum berührt – wichtig für mehrtägige
// ganztägige Einträge (Urlaub, Reha …).
func (s *Store) AppointmentsBetween(ctx context.Context, from, to time.Time, therapistID int64) ([]Appointment, error) {
	return s.appts(ctx, `WHERE a.starts_at < ? AND a.starts_at + a.duration_min * 60 > ? AND (? = 0 OR a.therapist_id = ?)
		ORDER BY a.starts_at`,
		to.Unix(), from.Unix(), therapistID, therapistID)
}

// NextAppointment nach einem Zeitpunkt (nicht abgesagt).
func (s *Store) NextAppointment(ctx context.Context, pid int64, after time.Time) (Appointment, bool, error) {
	as, err := s.appts(ctx, `WHERE a.patient_id = ? AND a.starts_at > ? AND a.cancelled = 0 ORDER BY a.starts_at LIMIT 1`, pid, after.Unix())
	if err != nil || len(as) == 0 {
		return Appointment{}, false, err
	}
	return as[0], true, nil
}

func (s *Store) Appointment(ctx context.Context, id int64) (Appointment, error) {
	as, err := s.appts(ctx, `WHERE a.id = ?`, id)
	if err != nil {
		return Appointment{}, err
	}
	if len(as) == 0 {
		return Appointment{}, ErrNotFound
	}
	return as[0], nil
}

type rowQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func nullID(id int64) any {
	if id > 0 {
		return id
	}
	return nil
}

func (s *Store) CreateAppointment(ctx context.Context, a Appointment) (int64, error) {
	ids, err := s.CreateAppointments(ctx, []Appointment{a})
	if err != nil {
		return 0, err
	}
	return ids[0], nil
}

// CreateAppointments reserves prescription units and creates a batch atomically.
func (s *Store) CreateAppointments(ctx context.Context, appointments []Appointment) ([]int64, error) {
	if len(appointments) == 0 {
		return nil, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ids := make([]int64, 0, len(appointments))
	for _, a := range appointments {
		if a.TreatmentUnits < 1 {
			a.TreatmentUnits = 1
		}
		if a.TreatmentUnits > 20 {
			return nil, errors.New("pro Termin können höchstens 20 Behandlungseinheiten erfasst werden")
		}
		wanted, err := normalizeAppointmentMeasures(a)
		if err != nil {
			return nil, err
		}
		if err := s.checkPrescriptionCapacity(ctx, tx, a.PatientID, a.PrescriptionID, a.TreatmentUnits, 0); err != nil {
			return nil, err
		}
		measures, err := s.appointmentMeasureSnapshots(ctx, tx, a.PatientID, a.PrescriptionID, wanted)
		if err != nil {
			return nil, err
		}
		price, copay := measureTotals(measures)
		res, err := tx.ExecContext(ctx, `INSERT INTO appointments
			(uid,patient_id,therapist_id,starts_at,duration_min,title,location,note,payer,all_day,prescription_id,treatment_units,unit_price_cents,unit_copay_cents)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, randomToken(16), a.PatientID, nullID(a.TherapistID), a.Start.Unix(), a.Duration,
			a.Title, a.Location, a.Note, strings.TrimSpace(a.Payer), a.AllDay, nullID(a.PrescriptionID), a.TreatmentUnits, price, copay)
		if err != nil {
			return nil, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		if err := insertAppointmentMeasureSnapshots(ctx, tx, id, measures); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}

func (s *Store) checkPrescriptionCapacity(ctx context.Context, q rowQueryer, patientID, prescriptionID int64, units int, excludeAppointmentID int64) error {
	if prescriptionID == 0 {
		return nil
	}
	var owner, total int64
	var status string
	var prescribed int
	var blanko bool
	if err := q.QueryRowContext(ctx, `SELECT patient_id,status,prescribed_units,blanko FROM prescriptions WHERE id=?`, prescriptionID).
		Scan(&owner, &status, &prescribed, &blanko); err != nil {
		return notFound(err)
	}
	if owner != patientID {
		return ErrPrescriptionWrongOwner
	}
	if status != "open" {
		return ErrPrescriptionClosed
	}
	// Bei einer Blankoverordnung bestimmt die Therapeutin die Einheiten nach
	// Befund; die verordnete Zahl ist 0 und darf nicht als Grenze gelten.
	if blanko {
		return nil
	}
	if err := q.QueryRowContext(ctx, `SELECT COALESCE(sum(treatment_units),0) FROM appointments WHERE prescription_id=? AND cancelled=0 AND id<>?`, prescriptionID, excludeAppointmentID).Scan(&total); err != nil {
		return err
	}
	if total+int64(units) > int64(prescribed) {
		return ErrPrescriptionUnits
	}
	return nil
}

func normalizeMeasureIDs(ids []int64) ([]int64, error) {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	for i, id := range ids {
		if id <= 0 || (i > 0 && ids[i-1] == id) {
			return nil, errors.New("ungültige oder doppelte Maßnahme")
		}
	}
	return ids, nil
}

// normalizeAppointmentMeasures vereinheitlicht Maßnahmen mit eigener Einheitenzahl
// (a.Measures) oder fällt abwärtskompatibel auf a.MeasureIDs mit a.TreatmentUnits zurück.
func normalizeAppointmentMeasures(a Appointment) ([]AppointmentMeasure, error) {
	if len(a.Measures) > 0 {
		out := make([]AppointmentMeasure, 0, len(a.Measures))
		for _, m := range a.Measures {
			if m.MeasureID <= 0 {
				return nil, errors.New("ungültige oder doppelte Maßnahme")
			}
			u := m.Units
			if u == 0 {
				u = max(1, a.TreatmentUnits)
			}
			if u < 1 || u > 20 {
				return nil, errors.New("pro Maßnahme sind 1 bis 20 Einheiten zulässig")
			}
			m.Units = u
			out = append(out, m)
		}
		slices.SortFunc(out, func(x, y AppointmentMeasure) int {
			if x.MeasureID < y.MeasureID {
				return -1
			}
			if x.MeasureID > y.MeasureID {
				return 1
			}
			return 0
		})
		for i := 1; i < len(out); i++ {
			if out[i].MeasureID == out[i-1].MeasureID {
				return nil, errors.New("ungültige oder doppelte Maßnahme")
			}
		}
		return out, nil
	}
	ids, err := normalizeMeasureIDs(a.MeasureIDs)
	if err != nil {
		return nil, err
	}
	out := make([]AppointmentMeasure, 0, len(ids))
	for _, id := range ids {
		out = append(out, AppointmentMeasure{MeasureID: id, Units: max(1, a.TreatmentUnits)})
	}
	return out, nil
}

func sameAppointmentMeasures(a, b []AppointmentMeasure) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].MeasureID != b[i].MeasureID || a[i].Units != b[i].Units {
			return false
		}
	}
	return true
}

func (s *Store) appointmentMeasureSnapshots(ctx context.Context, q rowQueryer, patientID, prescriptionID int64, wanted []AppointmentMeasure) ([]AppointmentMeasure, error) {
	if prescriptionID == 0 {
		if len(wanted) > 0 {
			return nil, errors.New("maßnahme ohne Verordnung")
		}
		return nil, nil
	}
	var owner int64
	var status string
	if err := q.QueryRowContext(ctx, `SELECT patient_id,status FROM prescriptions WHERE id=?`, prescriptionID).Scan(&owner, &status); err != nil {
		return nil, notFound(err)
	}
	if owner != patientID {
		return nil, ErrPrescriptionWrongOwner
	}
	if status != "open" {
		return nil, ErrPrescriptionClosed
	}
	measures := make([]AppointmentMeasure, 0, len(wanted))
	for _, w := range wanted {
		var m AppointmentMeasure
		if err := q.QueryRowContext(ctx, `SELECT id,code,name,unit_price_cents,copay_cents FROM prescription_measures WHERE prescription_id=? AND id=?`, prescriptionID, w.MeasureID).Scan(
			&m.MeasureID, &m.Code, &m.Name, &m.UnitPriceCents, &m.UnitCopayCents,
		); err != nil {
			return nil, notFound(err)
		}
		m.Units = max(1, w.Units)
		measures = append(measures, m)
	}
	return measures, nil
}

func measureTotals(measures []AppointmentMeasure) (price, copay int64) {
	for _, measure := range measures {
		price += measure.UnitPriceCents
		copay += measure.UnitCopayCents
	}
	return price, copay
}

func insertAppointmentMeasureSnapshots(ctx context.Context, tx *sql.Tx, appointmentID int64, measures []AppointmentMeasure) error {
	for _, measure := range measures {
		if _, err := tx.ExecContext(ctx, `INSERT INTO appointment_prescription_measures
			(appointment_id,prescription_measure_id,name_snapshot,code_snapshot,units,unit_price_cents,unit_copay_cents)
			VALUES (?,?,?,?,?,?,?)`, appointmentID, measure.MeasureID, measure.Name, measure.Code, max(1, measure.Units), measure.UnitPriceCents, measure.UnitCopayCents); err != nil {
			return err
		}
	}
	return nil
}

// UpdateAppointment erhöht sequence, damit Kalender-Apps die Änderung übernehmen.
func (s *Store) UpdateAppointment(ctx context.Context, a Appointment) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	old, err := scanAppt(tx.QueryRowContext(ctx, apptSelect+` WHERE a.id=?`, a.ID))
	if err != nil {
		return notFound(err)
	}
	oldSlice := []Appointment{old}
	if err := loadAppointmentMeasures(ctx, tx, oldSlice); err != nil {
		return err
	}
	old = oldSlice[0]
	if a.TreatmentUnits < 1 {
		a.TreatmentUnits = 1
	}
	if a.TreatmentUnits > 20 {
		return errors.New("pro Termin können höchstens 20 Behandlungseinheiten erfasst werden")
	}
	wanted, err := normalizeAppointmentMeasures(a)
	if err != nil {
		return err
	}
	sameMeasures := sameAppointmentMeasures(wanted, old.Measures)
	sameLink := a.PrescriptionID == old.PrescriptionID && sameMeasures
	refreshSnapshots := false
	if !old.CompletedAt.IsZero() {
		if a.Cancelled || !sameLink || a.TreatmentUnits != old.TreatmentUnits {
			return errors.New("durchgeführte Termine können nicht abgesagt oder einer anderen Verordnung zugeordnet werden")
		}
		a.UnitPriceCents, a.UnitCopayCents = old.UnitPriceCents, old.UnitCopayCents
	} else {
		if !a.Cancelled && (old.Cancelled || !sameLink || a.TreatmentUnits != old.TreatmentUnits) {
			if err := s.checkPrescriptionCapacity(ctx, tx, old.PatientID, a.PrescriptionID, a.TreatmentUnits, a.ID); err != nil {
				return err
			}
		}
		if sameLink && a.TreatmentUnits == old.TreatmentUnits {
			a.UnitPriceCents, a.UnitCopayCents = old.UnitPriceCents, old.UnitCopayCents
		} else {
			measures, err := s.appointmentMeasureSnapshots(ctx, tx, old.PatientID, a.PrescriptionID, wanted)
			if err != nil {
				return err
			}
			a.UnitPriceCents, a.UnitCopayCents = measureTotals(measures)
			refreshSnapshots = true
		}
	}
	res, err := tx.ExecContext(ctx, `UPDATE appointments SET therapist_id=?, starts_at=?, duration_min=?, title=?, location=?, note=?, payer=?,
		cancelled=?, all_day=?, prescription_id=?,treatment_units=?,unit_price_cents=?,unit_copay_cents=?,sequence=sequence+1, updated_at=unixepoch() WHERE id=?`,
		nullID(a.TherapistID), a.Start.Unix(), a.Duration, a.Title, a.Location, a.Note, strings.TrimSpace(a.Payer), a.Cancelled, a.AllDay,
		nullID(a.PrescriptionID), a.TreatmentUnits, a.UnitPriceCents, a.UnitCopayCents, a.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if refreshSnapshots {
		if _, err := tx.ExecContext(ctx, `DELETE FROM appointment_prescription_measures WHERE appointment_id=?`, a.ID); err != nil {
			return err
		}
		measures, err := s.appointmentMeasureSnapshots(ctx, tx, old.PatientID, a.PrescriptionID, wanted)
		if err != nil {
			return err
		}
		if err := insertAppointmentMeasureSnapshots(ctx, tx, a.ID, measures); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteAppointment(ctx context.Context, id int64) (int64, error) {
	var pid int64
	err := s.db.QueryRowContext(ctx, `SELECT patient_id FROM appointments WHERE id=? AND completed_at IS NULL`, id).Scan(&pid)
	if err != nil {
		return 0, notFound(err)
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM appointments WHERE id=? AND completed_at IS NULL`, id)
	return pid, err
}

// CompleteAppointment marks a performed appointment and snapshots its value for
// later billing. For GKV prescriptions, if an admin-imported tariff version is
// in force on the appointment's service date (Leistungsdatum) and newer than the
// prescription measure's tariff date, that service-date rate is snapshotted on
// this appointment without altering the prescription or earlier appointments.
func (s *Store) CompleteAppointment(ctx context.Context, id int64, complete bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var patientID, prescriptionID, startsAt, completedAt, price, copay int64
	var duration, units int
	var cancelled bool
	if err := tx.QueryRowContext(ctx, `SELECT patient_id,COALESCE(prescription_id,0),starts_at,duration_min,
		COALESCE(completed_at,0),cancelled,treatment_units,unit_price_cents,unit_copay_cents FROM appointments WHERE id=?`, id).Scan(
		&patientID, &prescriptionID, &startsAt, &duration, &completedAt, &cancelled, &units, &price, &copay,
	); err != nil {
		return notFound(err)
	}
	if complete {
		if completedAt != 0 {
			return nil
		}
		if cancelled {
			return errors.New("abgesagte Termine können nicht als durchgeführt markiert werden")
		}
		if startsAt+int64(duration)*60 > time.Now().Unix() {
			return ErrAppointmentInFuture
		}
		var rxKind, rxProfession string
		var rxCopayExempt bool
		if prescriptionID > 0 {
			var status string
			var prescribed int
			var blanko bool
			if err := tx.QueryRowContext(ctx, `SELECT status,kind,profession,copay_exempt,prescribed_units,blanko FROM prescriptions WHERE id=? AND patient_id=?`, prescriptionID, patientID).
				Scan(&status, &rxKind, &rxProfession, &rxCopayExempt, &prescribed, &blanko); err != nil {
				return notFound(err)
			}
			if status != "open" {
				return ErrPrescriptionClosed
			}
			if !blanko {
				var already int
				if err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(treatment_units),0) FROM appointments WHERE prescription_id=? AND completed_at IS NOT NULL AND cancelled=0`, prescriptionID).Scan(&already); err != nil {
					return err
				}
				if already+units > prescribed {
					return ErrPrescriptionUnits
				}
			}
		}
		// Maßnahmen mit eigener Einheitenzahl laden und ggf. Tarif am Leistungsdatum anwenden.
		type apptMeasureRow struct {
			measureID      int64
			code           string
			units          int
			unitPriceCents int64
			unitCopayCents int64
			pmValidFrom    string
		}
		var mrows []apptMeasureRow
		rows, err := tx.QueryContext(ctx, `SELECT am.prescription_measure_id, am.code_snapshot, am.units,
			am.unit_price_cents, am.unit_copay_cents, COALESCE(pm.price_valid_from, '')
			FROM appointment_prescription_measures am
			LEFT JOIN prescription_measures pm ON pm.id = am.prescription_measure_id
			WHERE am.appointment_id = ?`, id)
		if err != nil {
			return err
		}
		if err := func() error {
			defer rows.Close()
			for rows.Next() {
				var r apptMeasureRow
				if err := rows.Scan(&r.measureID, &r.code, &r.units, &r.unitPriceCents, &r.unitCopayCents, &r.pmValidFrom); err != nil {
					return err
				}
				mrows = append(mrows, r)
			}
			return rows.Err()
		}(); err != nil {
			return err
		}
		var charge int64
		if len(mrows) > 0 {
			serviceDate := time.Unix(startsAt, 0).Local().Format("2006-01-02")
			var sumUnitPrice, sumUnitCopay int64
			updatedRates := false
			for i := range mrows {
				r := &mrows[i]
				if rxKind == "gkv" && r.code != "" {
					if tr, tv, ok, err := effectiveRateForCodeTx(ctx, tx, rxProfession, "gkv", r.code, serviceDate); err != nil {
						return err
					} else if ok && (r.pmValidFrom == "" || tv.ValidFrom > r.pmValidFrom) {
						r.unitPriceCents = tr.UnitPriceCents
						if rxCopayExempt {
							r.unitCopayCents = 0
						} else {
							r.unitCopayCents = tr.CopayCents
						}
						if _, err := tx.ExecContext(ctx, `UPDATE appointment_prescription_measures
							SET unit_price_cents=?, unit_copay_cents=?
							WHERE appointment_id=? AND prescription_measure_id=?`,
							r.unitPriceCents, r.unitCopayCents, id, r.measureID); err != nil {
							return err
						}
						updatedRates = true
					}
				}
				mu := max(1, r.units)
				charge += int64(mu) * r.unitPriceCents
				sumUnitPrice += r.unitPriceCents
				sumUnitCopay += r.unitCopayCents
			}
			if updatedRates {
				price, copay = sumUnitPrice, sumUnitCopay
			}
		} else {
			charge = price * int64(units)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE appointments SET completed_at=unixepoch(),unit_price_cents=?,unit_copay_cents=?,charge_cents=?,sequence=sequence+1,updated_at=unixepoch() WHERE id=?`, price, copay, charge, id); err != nil {
			return err
		}
	} else {
		if completedAt == 0 {
			return nil
		}
		if prescriptionID > 0 {
			var status string
			if err := tx.QueryRowContext(ctx, `SELECT status FROM prescriptions WHERE id=?`, prescriptionID).Scan(&status); err != nil {
				return notFound(err)
			}
			if status != "open" {
				return ErrPrescriptionClosed
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE appointments SET completed_at=NULL,charge_cents=0,sequence=sequence+1,updated_at=unixepoch() WHERE id=?`, id); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE patients SET updated_at=unixepoch() WHERE id=?`, patientID); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------- Kalender-Link ----------

// CalToken liefert den Abo-Token des Patienten und legt ihn bei Bedarf an.
func (s *Store) CalToken(ctx context.Context, pid int64) (string, error) {
	var tok sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT cal_token FROM patients WHERE id = ?`, pid).Scan(&tok); err != nil {
		return "", notFound(err)
	}
	if tok.Valid && tok.String != "" {
		return tok.String, nil
	}
	return s.RotateCalToken(ctx, pid)
}

// RotateCalToken erzeugt einen neuen Link; der alte funktioniert danach nicht mehr.
func (s *Store) RotateCalToken(ctx context.Context, pid int64) (string, error) {
	tok := randomToken(24)
	res, err := s.db.ExecContext(ctx, `UPDATE patients SET cal_token = ? WHERE id = ?`, tok, pid)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", ErrNotFound
	}
	return tok, nil
}

// PatientByCalToken für den öffentlichen Feed.
func (s *Store) PatientByCalToken(ctx context.Context, token string) (int64, error) {
	if len(token) < 32 {
		return 0, ErrNotFound
	}
	var pid int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM patients WHERE cal_token = ?`, token).Scan(&pid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return pid, err
}
