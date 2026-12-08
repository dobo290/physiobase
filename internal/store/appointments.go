package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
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

type Appointment struct {
	ID, PatientID, TherapistID                      int64
	PrescriptionID                                  int64
	MeasureIDs                                      []int64
	UID                                             string
	Kind                                            string // "termin" (Patient) oder "block" (Sperrzeit, kein Patient)
	Start                                           time.Time
	Duration                                        int // Minuten (bei AllDay: Tage * 1440)
	TreatmentUnits                                  int
	AllDay, Cancelled                               bool
	CompletedAt                                     time.Time
	UnitPriceCents, UnitCopayCents, ChargeCents     int64
	Title, Location, Note, MeasureName, MeasureCode string
	Sequence                                        int
	Updated                                         time.Time
	TherapistName, PatientName                      string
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

func (a Appointment) CopayChargeCents() int64 {
	return int64(a.TreatmentUnits) * a.UnitCopayCents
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
	a.location, a.note, a.cancelled, a.sequence, a.updated_at, COALESCE(t.name, ''), p.name, a.all_day,
	COALESCE(a.prescription_id,0), a.treatment_units, COALESCE(a.completed_at,0), a.unit_price_cents, a.unit_copay_cents, a.charge_cents,
	COALESCE((SELECT group_concat(name_snapshot,' + ') FROM appointment_prescription_measures WHERE appointment_id=a.id),''),
	COALESCE((SELECT group_concat(code_snapshot,', ') FROM appointment_prescription_measures WHERE appointment_id=a.id AND code_snapshot<>''),''),
	COALESCE((SELECT group_concat(prescription_measure_id,',') FROM appointment_prescription_measures WHERE appointment_id=a.id),'')
	FROM appointments a JOIN patients p ON p.id = a.patient_id LEFT JOIN therapists t ON t.id = a.therapist_id`

func scanAppt(sc scanner) (Appointment, error) {
	var a Appointment
	var start, upd, completed int64
	var measureIDs string
	err := sc.Scan(&a.ID, &a.UID, &a.PatientID, &a.TherapistID, &start, &a.Duration, &a.Title, &a.Location, &a.Note,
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

func (s *Store) appts(ctx context.Context, where string, args ...any) ([]Appointment, error) {
	rows, err := s.db.QueryContext(ctx, apptSelect+" "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Appointment
	for rows.Next() {
		a, err := scanAppt(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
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
		a.MeasureIDs, err = normalizeMeasureIDs(a.MeasureIDs)
		if err != nil {
			return nil, err
		}
		if err := s.checkPrescriptionCapacity(ctx, tx, a.PatientID, a.PrescriptionID, a.TreatmentUnits, 0); err != nil {
			return nil, err
		}
		measures, err := s.appointmentMeasureSnapshots(ctx, tx, a.PatientID, a.PrescriptionID, a.MeasureIDs)
		if err != nil {
			return nil, err
		}
		price, copay := measureTotals(measures)
		res, err := tx.ExecContext(ctx, `INSERT INTO appointments
			(uid,patient_id,therapist_id,starts_at,duration_min,title,location,note,all_day,prescription_id,treatment_units,unit_price_cents,unit_copay_cents)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`, randomToken(16), a.PatientID, nullID(a.TherapistID), a.Start.Unix(), a.Duration,
			a.Title, a.Location, a.Note, a.AllDay, nullID(a.PrescriptionID), a.TreatmentUnits, price, copay)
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

func (s *Store) appointmentMeasureSnapshots(ctx context.Context, q rowQueryer, patientID, prescriptionID int64, measureIDs []int64) ([]PrescriptionMeasure, error) {
	if prescriptionID == 0 {
		if len(measureIDs) > 0 {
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
	measures := make([]PrescriptionMeasure, 0, len(measureIDs))
	for _, id := range measureIDs {
		var measure PrescriptionMeasure
		if err := q.QueryRowContext(ctx, `SELECT id,code,name,unit_price_cents,copay_cents FROM prescription_measures WHERE prescription_id=? AND id=?`, prescriptionID, id).Scan(
			&measure.ID, &measure.Code, &measure.Name, &measure.UnitPriceCents, &measure.CopayCents,
		); err != nil {
			return nil, notFound(err)
		}
		measures = append(measures, measure)
	}
	return measures, nil
}

func measureTotals(measures []PrescriptionMeasure) (price, copay int64) {
	for _, measure := range measures {
		price += measure.UnitPriceCents
		copay += measure.CopayCents
	}
	return price, copay
}

func insertAppointmentMeasureSnapshots(ctx context.Context, tx *sql.Tx, appointmentID int64, measures []PrescriptionMeasure) error {
	for _, measure := range measures {
		if _, err := tx.ExecContext(ctx, `INSERT INTO appointment_prescription_measures
			(appointment_id,prescription_measure_id,name_snapshot,code_snapshot,unit_price_cents,unit_copay_cents)
			VALUES (?,?,?,?,?,?)`, appointmentID, measure.ID, measure.Name, measure.Code, measure.UnitPriceCents, measure.CopayCents); err != nil {
			return err
		}
	}
	return nil
}

// UpdateAppointment erhöht sequence, damit Kalender-Apps die Änderung übernehmen.
func (s *Store) UpdateAppointment(ctx context.Context, a Appointment) error {
	var err error
	a.MeasureIDs, err = normalizeMeasureIDs(a.MeasureIDs)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	old, err := scanAppt(tx.QueryRowContext(ctx, apptSelect+` WHERE a.id=?`, a.ID))
	if err != nil {
		return notFound(err)
	}
	sameMeasures := slices.Equal(a.MeasureIDs, old.MeasureIDs)
	sameLink := a.PrescriptionID == old.PrescriptionID && sameMeasures
	refreshSnapshots := false
	if !old.CompletedAt.IsZero() {
		if a.Cancelled || !sameLink || a.TreatmentUnits != old.TreatmentUnits {
			return errors.New("durchgeführte Termine können nicht abgesagt oder einer anderen Verordnung zugeordnet werden")
		}
		a.UnitPriceCents, a.UnitCopayCents = old.UnitPriceCents, old.UnitCopayCents
	} else {
		if a.TreatmentUnits < 1 {
			a.TreatmentUnits = 1
		}
		if a.TreatmentUnits > 20 {
			return errors.New("pro Termin können höchstens 20 Behandlungseinheiten erfasst werden")
		}
		if !a.Cancelled && (old.Cancelled || !sameLink || a.TreatmentUnits != old.TreatmentUnits) {
			if err := s.checkPrescriptionCapacity(ctx, tx, old.PatientID, a.PrescriptionID, a.TreatmentUnits, a.ID); err != nil {
				return err
			}
		}
		if sameLink && a.TreatmentUnits == old.TreatmentUnits {
			a.UnitPriceCents, a.UnitCopayCents = old.UnitPriceCents, old.UnitCopayCents
		} else {
			measures, err := s.appointmentMeasureSnapshots(ctx, tx, old.PatientID, a.PrescriptionID, a.MeasureIDs)
			if err != nil {
				return err
			}
			a.UnitPriceCents, a.UnitCopayCents = measureTotals(measures)
			refreshSnapshots = true
		}
	}
	res, err := tx.ExecContext(ctx, `UPDATE appointments SET therapist_id=?, starts_at=?, duration_min=?, title=?, location=?, note=?,
		cancelled=?, all_day=?, prescription_id=?,treatment_units=?,unit_price_cents=?,unit_copay_cents=?,sequence=sequence+1, updated_at=unixepoch() WHERE id=?`,
		nullID(a.TherapistID), a.Start.Unix(), a.Duration, a.Title, a.Location, a.Note, a.Cancelled, a.AllDay,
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
		measures, err := s.appointmentMeasureSnapshots(ctx, tx, old.PatientID, a.PrescriptionID, a.MeasureIDs)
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
// later billing. The current unit price is not changed by subsequent edits to a
// prescription's measure or price list.
func (s *Store) CompleteAppointment(ctx context.Context, id int64, complete bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var patientID, prescriptionID, startsAt, completedAt, price int64
	var duration, units int
	var cancelled bool
	if err := tx.QueryRowContext(ctx, `SELECT patient_id,COALESCE(prescription_id,0),starts_at,duration_min,
		COALESCE(completed_at,0),cancelled,treatment_units,unit_price_cents FROM appointments WHERE id=?`, id).Scan(
		&patientID, &prescriptionID, &startsAt, &duration, &completedAt, &cancelled, &units, &price,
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
		if prescriptionID > 0 {
			var status string
			var prescribed int
			var blanko bool
			if err := tx.QueryRowContext(ctx, `SELECT status,prescribed_units,blanko FROM prescriptions WHERE id=? AND patient_id=?`, prescriptionID, patientID).
				Scan(&status, &prescribed, &blanko); err != nil {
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
		charge := price * int64(units)
		if _, err := tx.ExecContext(ctx, `UPDATE appointments SET completed_at=unixepoch(),charge_cents=?,sequence=sequence+1,updated_at=unixepoch() WHERE id=?`, charge, id); err != nil {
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
