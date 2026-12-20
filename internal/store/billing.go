package store

import (
	"context"
	"errors"
	"strings"
	"time"
)

// PrescriptionInvoice dokumentiert eine gestellte oder geplante Rechnung zu einer Verordnung
// (unabhängig davon, ob das PDF in PhysioBase oder einem externen Werkzeug erstellt wurde).
type PrescriptionInvoice struct {
	ID             int64
	PrescriptionID int64
	InvoiceNumber  string
	InvoiceDate    string // YYYY-MM-DD
	Payer          string
	GrossCents     int64
	CopayCents     int64
	Status         string // open, billed, paid, cancelled
	PaidAt         string // YYYY-MM-DD oder leer
	Note           string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// PrescriptionBilling fasst die abrechenbaren Leistungen und Rechnungen einer Verordnung zusammen.
type PrescriptionBilling struct {
	Prescription          Prescription
	CompletedAppointments []Appointment
	FirstTreatmentDate    string
	AppliedCopayRule      CopayRule
	ActualGrossCents      int64
	ActualCopayUnitsCents int64
	FixedFeeCents         int64
	TotalCopayCents       int64
	Invoices              []PrescriptionInvoice
	LatestInvoice         *PrescriptionInvoice
	BillingStatus         string // open, billed, paid
}

func validInvoiceStatus(s string) bool {
	switch s {
	case "open", "billed", "paid", "cancelled":
		return true
	}
	return false
}

func scanInvoice(sc scanner) (PrescriptionInvoice, error) {
	var inv PrescriptionInvoice
	var c, u int64
	err := sc.Scan(&inv.ID, &inv.PrescriptionID, &inv.InvoiceNumber, &inv.InvoiceDate,
		&inv.Payer, &inv.GrossCents, &inv.CopayCents, &inv.Status, &inv.PaidAt, &inv.Note, &c, &u)
	inv.CreatedAt, inv.UpdatedAt = time.Unix(c, 0), time.Unix(u, 0)
	return inv, err
}

func (s *Store) PrescriptionInvoices(ctx context.Context, prescriptionID int64) ([]PrescriptionInvoice, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, prescription_id, invoice_number, invoice_date, payer,
		gross_cents, copay_cents, status, paid_at, note, created_at, updated_at
		FROM prescription_invoices WHERE prescription_id = ?
		ORDER BY created_at DESC, id DESC`, prescriptionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PrescriptionInvoice
	for rows.Next() {
		inv, err := scanInvoice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

func (s *Store) PrescriptionInvoice(ctx context.Context, id int64) (PrescriptionInvoice, error) {
	inv, err := scanInvoice(s.db.QueryRowContext(ctx, `SELECT id, prescription_id, invoice_number, invoice_date, payer,
		gross_cents, copay_cents, status, paid_at, note, created_at, updated_at
		FROM prescription_invoices WHERE id = ?`, id))
	return inv, notFound(err)
}

func (s *Store) CreatePrescriptionInvoice(ctx context.Context, inv PrescriptionInvoice) (int64, error) {
	if inv.PrescriptionID <= 0 {
		return 0, ErrNotFound
	}
	if _, err := s.Prescription(ctx, inv.PrescriptionID); err != nil {
		return 0, err
	}
	inv.InvoiceNumber = strings.TrimSpace(inv.InvoiceNumber)
	inv.InvoiceDate = strings.TrimSpace(inv.InvoiceDate)
	if inv.InvoiceDate != "" {
		if _, err := time.Parse("2006-01-02", inv.InvoiceDate); err != nil {
			return 0, errors.New("ungültiges Rechnungsdatum")
		}
	} else {
		inv.InvoiceDate = time.Now().Format("2006-01-02")
	}
	inv.PaidAt = strings.TrimSpace(inv.PaidAt)
	if inv.PaidAt != "" {
		if _, err := time.Parse("2006-01-02", inv.PaidAt); err != nil {
			return 0, errors.New("ungültiges Zahlungsdatum")
		}
	}
	if inv.Status == "" {
		inv.Status = "billed"
	}
	if !validInvoiceStatus(inv.Status) {
		return 0, errors.New("ungültiger Rechnungsstatus")
	}
	if inv.Status == "paid" && inv.PaidAt == "" {
		inv.PaidAt = time.Now().Format("2006-01-02")
	}
	if inv.GrossCents < 0 || inv.CopayCents < 0 {
		return 0, errors.New("beträge dürfen nicht negativ sein")
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO prescription_invoices
		(prescription_id, invoice_number, invoice_date, payer, gross_cents, copay_cents, status, paid_at, note)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		inv.PrescriptionID, inv.InvoiceNumber, inv.InvoiceDate, strings.TrimSpace(inv.Payer),
		inv.GrossCents, inv.CopayCents, inv.Status, inv.PaidAt, strings.TrimSpace(inv.Note))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) MarkPrescriptionInvoicePaid(ctx context.Context, id int64, paidAt string) error {
	paidAt = strings.TrimSpace(paidAt)
	if paidAt == "" {
		paidAt = time.Now().Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", paidAt); err != nil {
		return errors.New("ungültiges Zahlungsdatum")
	}
	res, err := s.db.ExecContext(ctx, `UPDATE prescription_invoices
		SET status = 'paid', paid_at = ?, updated_at = unixepoch()
		WHERE id = ? AND status <> 'cancelled'`, paidAt, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) CancelPrescriptionInvoice(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE prescription_invoices
		SET status = 'cancelled', updated_at = unixepoch() WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// PrescriptionBilling berechnet die tatsächliche Abrechnung einer Verordnung anhand
// der durchgeführten Termine, ihrer Leistungsdaten und der Zuzahlungsregel am Datum
// der ersten erbrachten Behandlung.
func (s *Store) PrescriptionBilling(ctx context.Context, prescriptionID int64) (PrescriptionBilling, error) {
	rx, err := s.Prescription(ctx, prescriptionID)
	if err != nil {
		return PrescriptionBilling{}, err
	}
	return s.buildPrescriptionBilling(ctx, rx)
}

func (s *Store) buildPrescriptionBilling(ctx context.Context, rx Prescription) (PrescriptionBilling, error) {
	b := PrescriptionBilling{Prescription: rx, BillingStatus: "open"}
	appts, err := s.appts(ctx, `WHERE a.prescription_id = ? AND a.completed_at IS NOT NULL AND a.cancelled = 0 ORDER BY a.starts_at ASC`, rx.ID)
	if err != nil {
		return PrescriptionBilling{}, err
	}
	b.CompletedAppointments = appts
	for _, a := range appts {
		if b.FirstTreatmentDate == "" {
			b.FirstTreatmentDate = a.Start.Local().Format("2006-01-02")
		}
		b.ActualGrossCents += a.ChargeCents
		if rx.Kind == "gkv" && !rx.CopayExempt {
			b.ActualCopayUnitsCents += a.CopayChargeCents()
		}
	}
	if rx.Kind == "gkv" && !rx.CopayExempt {
		// Für die feste GKV-Verordnungsgebühr gilt das Datum der ersten erbrachten
		// Behandlung (z. B. 15 EUR ab 01.01.2027 auch bei Rezept vom Dezember 2026).
		refDate := b.FirstTreatmentDate
		if refDate == "" {
			refDate = rx.Date
		}
		rule, err := s.CopayRuleOn(ctx, refDate)
		if err != nil {
			return PrescriptionBilling{}, err
		}
		b.AppliedCopayRule = rule
		if b.FirstTreatmentDate != "" {
			b.FixedFeeCents = rule.PrescriptionFeeCents
		} else {
			b.FixedFeeCents = rx.PrescriptionFeeCents
		}
		b.TotalCopayCents = b.FixedFeeCents + b.ActualCopayUnitsCents
	}
	invoices, err := s.PrescriptionInvoices(ctx, rx.ID)
	if err != nil {
		return PrescriptionBilling{}, err
	}
	b.Invoices = invoices
	for i := range invoices {
		if invoices[i].Status != "cancelled" {
			b.LatestInvoice = &invoices[i]
			switch invoices[i].Status {
			case "paid":
				b.BillingStatus = "paid"
			case "billed":
				b.BillingStatus = "billed"
			default:
				b.BillingStatus = "open"
			}
			break
		}
	}
	return b, nil
}

// BillingOverview liefert alle Verordnungen mit Abrechnungs- und Rechnungsstatus,
// optional gefiltert nach "open", "billed", "paid" oder "all".
func (s *Store) BillingOverview(ctx context.Context, filter string) ([]PrescriptionBilling, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+prescriptionColumns+`, COALESCE((SELECT name FROM patients WHERE id = prescriptions.patient_id), '')
		FROM prescriptions
		ORDER BY prescription_date DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	var rxs []Prescription
	if err := func() error {
		defer rows.Close()
		for rows.Next() {
			var p Prescription
			var urgent, houseVisit, report, exempt, blanko bool
			var closedAt int64
			if err := rows.Scan(&p.ID, &p.PatientID, &p.PreviousID, &p.Kind, &p.Profession, &p.Status, &p.Date, &p.ValidUntil, &urgent,
				&blanko, &p.PrescribedUnits, &p.DoctorName, &p.DoctorPractice, &p.DoctorLANR, &p.DoctorBSNR,
				&p.InsurerName, &p.InsuredNumber, &p.InsuredStatus, &p.Diagnosis, &p.ICD10, &p.DiagnosisGroup,
				&p.LeadingSymptom, &p.TherapyFrequency, &houseVisit, &report, &p.TherapyGoal, &p.MedicalNotes, &exempt,
				&p.PrescriptionFeeCents, &p.ClosureReason, &closedAt, &p.Version, &p.PatientName); err != nil {
				return err
			}
			p.Urgent, p.HouseVisit, p.ReportRequested, p.CopayExempt, p.Blanko = urgent, houseVisit, report, exempt, blanko
			if closedAt != 0 {
				p.ClosedAt = time.Unix(closedAt, 0)
			}
			rxs = append(rxs, p)
		}
		return rows.Err()
	}(); err != nil {
		return nil, err
	}
	var out []PrescriptionBilling
	for i := range rxs {
		if err := s.enrichPrescription(ctx, &rxs[i]); err != nil {
			return nil, err
		}
		b, err := s.buildPrescriptionBilling(ctx, rxs[i])
		if err != nil {
			return nil, err
		}
		if filter != "" && filter != "all" && b.BillingStatus != filter {
			continue
		}
		out = append(out, b)
	}
	return out, nil
}
