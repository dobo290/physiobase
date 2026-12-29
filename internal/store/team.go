package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// TeamProfession beschreibt einen staatlich anerkannten Grundberuf im Team
// (relevant für GKV-Zulassung & zulässige Zertifikatspositionen nach Anlage 7 § 125 SGB V).
type TeamProfession struct {
	Key   string
	Label string
	Hint  string
}

// TeamProfessions ist die geordnete Liste der auswählbaren Grundberufe.
var TeamProfessions = []TeamProfession{
	{Key: "physiotherapeut", Label: "Physiotherapeut*in", Hint: "Grundausbildung: KG, KG-AT/Muko, KMT, BGM, WT/KT, ET, INH · Anlage-7-Zertifikate: MT, MLD/KPE, KGG, Bobath (E/K), Vojta (E/K), PNF"},
	{Key: "masseur", Label: "Masseur*in und med. Bademeister*in", Hint: "Grundausbildung: KMT, BGM, WT/KT, ET, INH · Anlage-7-Zertifikat: nur Manuelle Lymphdrainage (MLD / KPE)"},
	{Key: "ergotherapeut", Label: "Ergotherapeut*in", Hint: "Grundausbildung (GKV): MFB, SPB, HLT, PFB · keine Anlage-7-Zertifikatspositionen"},
	{Key: "logopaede", Label: "Logopäd*in", Hint: "Grundausbildung (GKV): Stimm-, Sprech-, Sprach- und Schlucktherapie · keine Anlage-7-Zertifikatspositionen"},
	{Key: "other", Label: "Weiterer Heilmittelberuf / Sonstiges", Hint: "z. B. Podologie, Ernährungstherapie, Heilpraktiker*in, Verwaltung (offen für weitere Berufsgruppen)"},
}

// TeamProfessionLabel liefert die lesbare Bezeichnung eines Grundberufs.
func TeamProfessionLabel(key string) string {
	for _, p := range TeamProfessions {
		if p.Key == key {
			return p.Label
		}
	}
	return ""
}

// ValidTeamProfession prüft, ob key ein bekannter Grundberuf (oder leer) ist.
func ValidTeamProfession(key string) bool {
	if key == "" {
		return true
	}
	return TeamProfessionLabel(key) != ""
}

// AllowedProfessionChoices sind die gängigen Berufszuordnungen für Behandlungsarten.
var AllowedProfessionChoices = []struct {
	Value string
	Label string
}{
	{"", "Alle Berufe"},
	{"physiotherapeut", "Nur Physiotherapeut*in"},
	{"physiotherapeut,masseur", "Physiotherapeut*in & Masseur*in / med. Bademeister*in"},
	{"masseur", "Nur Masseur*in & med. Bademeister*in"},
	{"ergotherapeut", "Nur Ergotherapeut*in"},
	{"logopaede", "Nur Logopäd*in"},
}

// TherapistProfile enthält die erweiterten Stammdaten eines Teammitglieds.
type TherapistProfile struct {
	ID                 int64
	Name               string
	Active             bool
	ProfessionKey      string // physiotherapeut, masseur, ergotherapeut, logopaede, other
	AcademicTitle      string // optional, z. B. B.Sc., B.A., M.Sc., M.A., Dr.
	Profession         string // optionale Zusatzbezeichnung / Funktion (z. B. Praxisleitung)
	Email              string
	Phone              string
	Address            string
	HiredAt            string // YYYY-MM-DD
	WeeklyHours        float64
	AnnualVacationDays int
	Notes              string
}

// DisplayProfession verbindet den gewählten Grundberuf mit einer optionalen Zusatzfunktion.
func (t TherapistProfile) DisplayProfession() string {
	base := TeamProfessionLabel(t.ProfessionKey)
	extra := strings.TrimSpace(t.Profession)
	switch {
	case base != "" && extra != "" && !strings.EqualFold(base, extra):
		return base + " · " + extra
	case base != "":
		return base
	default:
		return extra
	}
}

// TreatmentType ist eine vom Admin gepflegte Behandlungsart (z. B. MT, MLD, KMT).
type TreatmentType struct {
	ID                 int64
	Name               string
	Abbr               string
	LicenceRequired    bool
	IsGroup            bool
	DefaultDuration    int
	SortOrder          int
	AllowedProfessions string // kommagetrennte ProfessionKeys, leer = alle Berufe
}

// AllowsProfession meldet, ob ein Teammitglied mit Grundberuf profKey diese
// Behandlungsart bzw. dieses Zertifikat erbringen/erwerben darf.
func (tt TreatmentType) AllowsProfession(profKey string) bool {
	allowed := strings.TrimSpace(tt.AllowedProfessions)
	if allowed == "" {
		return true
	}
	profKey = strings.TrimSpace(profKey)
	if profKey == "" {
		return false
	}
	for _, p := range strings.Split(allowed, ",") {
		if strings.TrimSpace(p) == profKey {
			return true
		}
	}
	return false
}

// AllowedProfessionsLabel liefert eine kompakte Bezeichnung der zulässigen Grundberufe.
func (tt TreatmentType) AllowedProfessionsLabel() string {
	allowed := strings.TrimSpace(tt.AllowedProfessions)
	if allowed == "" {
		return "Alle Berufe"
	}
	var parts []string
	for _, p := range strings.Split(allowed, ",") {
		p = strings.TrimSpace(p)
		if lbl := TeamProfessionLabel(p); lbl != "" {
			parts = append(parts, lbl)
		} else if p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return "Alle Berufe"
	}
	return strings.Join(parts, ", ")
}

// PayerLicenceRule legt je Kostenträger fest, ob Zertifikatspositionen eine
// gültige Qualifikation des Behandlers verlangen.
type PayerLicenceRule struct {
	PayerKind       string
	Label           string
	LicenceRequired bool
	Basis           string
}

// TherapistLicence ist eine Qualifikation oder ein hochgeladenes Zertifikat
// eines Behandlers, optional einer Behandlungsart zugeordnet.
type TherapistLicence struct {
	ID                int64
	TherapistID       int64
	TreatmentTypeID   int64
	TreatmentTypeName string
	TreatmentTypeAbbr string
	Title             string
	CertNumber        string
	IssuedAt          string // YYYY-MM-DD
	ValidUntil        string // YYYY-MM-DD (leer = unbefristet)
	Filename          string
	OriginalName      string
	FileSize          int64
	Notes             string
	CreatedAt         time.Time
}

// Expired meldet, ob das Zertifikat am Stichtag today (YYYY-MM-DD) abgelaufen ist.
func (l TherapistLicence) Expired(today string) bool {
	if l.ValidUntil == "" {
		return false
	}
	if today == "" {
		today = time.Now().Format("2006-01-02")
	}
	return l.ValidUntil < today
}

// ExpiringSoon meldet, ob das Zertifikat innerhalb der nächsten 60 Tage abläuft.
func (l TherapistLicence) ExpiringSoon(today string) bool {
	if l.ValidUntil == "" || l.Expired(today) {
		return false
	}
	ref, err := time.Parse("2006-01-02", today)
	if err != nil {
		ref = time.Now()
	}
	limit := ref.AddDate(0, 0, 60).Format("2006-01-02")
	return l.ValidUntil <= limit
}

// DisplayTitle liefert den Titel des Zertifikats oder den Namen der Behandlungsart.
func (l TherapistLicence) DisplayTitle() string {
	if strings.TrimSpace(l.Title) != "" {
		return l.Title
	}
	if l.TreatmentTypeName != "" {
		if l.TreatmentTypeAbbr != "" {
			return l.TreatmentTypeName + " (" + l.TreatmentTypeAbbr + ")"
		}
		return l.TreatmentTypeName
	}
	return "Zertifikat"
}

// TherapistAbsence dokumentiert Urlaub, Fortbildung, Krankheit, Überstundenausgleich oder sonstige Abwesenheit.
type TherapistAbsence struct {
	ID          int64
	TherapistID int64
	Kind        string // vacation, training, sick, overtime_comp, other
	DateFrom    string // YYYY-MM-DD
	DateTo      string // YYYY-MM-DD (einschließlich)
	WorkDays    float64
	Hours       float64 // vor allem für overtime_comp (0 = automatisch bei Anlage berechnet)
	Note        string
	BlockGroup  string
	CreatedAt   time.Time
}

// VacationSummary fasst Urlaubs- und Abwesenheitstage eines Behandlers für ein Jahr zusammen.
type VacationSummary struct {
	Year             int
	PrevYear         int
	Entitlement      int
	CarryoverDays    float64
	CarryoverUsed    float64
	CarryoverLeft    float64
	CarryoverExpiry  string // YYYY-MM-DD (leer = verfällt nicht)
	CarryoverExpired bool
	VacationUsed     float64
	VacationLeft     float64
	TotalLeft        float64
	TrainingDays     float64
	SickDays         float64
	OvertimeCompDays float64
	OtherDays        float64
}

// OvertimeEntry dokumentiert einen einzelnen Termin außerhalb der regulären Arbeitszeit.
type OvertimeEntry struct {
	AppointmentID int64
	DayYMD        string
	Time          string
	PatientName   string
	Title         string
	DurationMin   int
	OutsideMin    int
	OutsideHours  float64
}

// OvertimeSummary fasst aufgebaute Überstunden, genommene Ausgleichsstunden
// und den resultierenden Saldo (Minusstunden erlaubt) für ein Jahr zusammen.
type OvertimeSummary struct {
	Year        int
	HasSchedule bool
	EarnedHours float64
	TakenHours  float64
	NetHours    float64
	Entries     []OvertimeEntry
}

// CountWeekdays zählt Werktage (Mo–Fr) im inklusiven Datumsbereich.
func CountWeekdays(fromISO, toISO string) float64 {
	from, err1 := time.Parse("2006-01-02", fromISO)
	to, err2 := time.Parse("2006-01-02", toISO)
	if err1 != nil || err2 != nil || to.Before(from) {
		return 0
	}
	days := 0
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		wd := d.Weekday()
		if wd != time.Saturday && wd != time.Sunday {
			days++
		}
	}
	return float64(days)
}

// ---------- Team / Behandler-Stammdaten ----------

const therapistProfileCols = `id, name, active, profession_key, academic_title, profession, email, phone, address, hired_at, weekly_hours, annual_vacation_days, notes`

func scanTherapistProfile(sc scanner) (TherapistProfile, error) {
	var t TherapistProfile
	err := sc.Scan(&t.ID, &t.Name, &t.Active, &t.ProfessionKey, &t.AcademicTitle, &t.Profession, &t.Email, &t.Phone,
		&t.Address, &t.HiredAt, &t.WeeklyHours, &t.AnnualVacationDays, &t.Notes)
	return t, err
}

func (s *Store) TherapistProfiles(ctx context.Context) ([]TherapistProfile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+therapistProfileCols+` FROM therapists ORDER BY active DESC, name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TherapistProfile
	for rows.Next() {
		t, err := scanTherapistProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) TherapistProfile(ctx context.Context, id int64) (TherapistProfile, error) {
	t, err := scanTherapistProfile(s.db.QueryRowContext(ctx, `SELECT `+therapistProfileCols+` FROM therapists WHERE id = ?`, id))
	return t, notFound(err)
}

func (s *Store) CreateTherapistProfile(ctx context.Context, t TherapistProfile) (int64, error) {
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" {
		return 0, errors.New("name fehlt")
	}
	if t.AnnualVacationDays < 0 {
		return 0, errors.New("urlaubstage dürfen nicht negativ sein")
	}
	if t.WeeklyHours < 0 || t.WeeklyHours > 80 {
		return 0, errors.New("wochenstunden müssen zwischen 0 und 80 liegen")
	}
	if t.HiredAt != "" {
		if _, err := time.Parse("2006-01-02", t.HiredAt); err != nil {
			return 0, errors.New("ungültiges Eintrittsdatum")
		}
	}
	t.ProfessionKey = strings.TrimSpace(t.ProfessionKey)
	if !ValidTeamProfession(t.ProfessionKey) {
		return 0, errors.New("ungültiger Grundberuf")
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO therapists
		(name, active, profession_key, academic_title, profession, email, phone, address, hired_at, weekly_hours, annual_vacation_days, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.Name, t.Active, t.ProfessionKey, strings.TrimSpace(t.AcademicTitle), strings.TrimSpace(t.Profession), strings.TrimSpace(t.Email), strings.TrimSpace(t.Phone),
		strings.TrimSpace(t.Address), t.HiredAt, t.WeeklyHours, t.AnnualVacationDays, strings.TrimSpace(t.Notes))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateTherapistProfile(ctx context.Context, t TherapistProfile) error {
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" {
		return errors.New("name fehlt")
	}
	if t.AnnualVacationDays < 0 {
		return errors.New("urlaubstage dürfen nicht negativ sein")
	}
	if t.WeeklyHours < 0 || t.WeeklyHours > 80 {
		return errors.New("wochenstunden müssen zwischen 0 und 80 liegen")
	}
	if t.HiredAt != "" {
		if _, err := time.Parse("2006-01-02", t.HiredAt); err != nil {
			return errors.New("ungültiges Eintrittsdatum")
		}
	}
	t.ProfessionKey = strings.TrimSpace(t.ProfessionKey)
	if !ValidTeamProfession(t.ProfessionKey) {
		return errors.New("ungültiger Grundberuf")
	}
	res, err := s.db.ExecContext(ctx, `UPDATE therapists
		SET name=?, active=?, profession_key=?, academic_title=?, profession=?, email=?, phone=?, address=?, hired_at=?, weekly_hours=?, annual_vacation_days=?, notes=?
		WHERE id=?`,
		t.Name, t.Active, t.ProfessionKey, strings.TrimSpace(t.AcademicTitle), strings.TrimSpace(t.Profession), strings.TrimSpace(t.Email), strings.TrimSpace(t.Phone),
		strings.TrimSpace(t.Address), t.HiredAt, t.WeeklyHours, t.AnnualVacationDays, strings.TrimSpace(t.Notes), t.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- Behandlungsarten ----------

func (s *Store) TreatmentTypes(ctx context.Context) ([]TreatmentType, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, abbr, licence_required, is_group, default_duration, sort_order, allowed_professions
		FROM treatment_types ORDER BY licence_required DESC, sort_order, name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TreatmentType
	for rows.Next() {
		var tt TreatmentType
		if err := rows.Scan(&tt.ID, &tt.Name, &tt.Abbr, &tt.LicenceRequired, &tt.IsGroup, &tt.DefaultDuration, &tt.SortOrder, &tt.AllowedProfessions); err != nil {
			return nil, err
		}
		out = append(out, tt)
	}
	return out, rows.Err()
}

func (s *Store) TreatmentTypeByID(ctx context.Context, id int64) (TreatmentType, error) {
	var tt TreatmentType
	err := s.db.QueryRowContext(ctx, `SELECT id, name, abbr, licence_required, is_group, default_duration, sort_order, allowed_professions
		FROM treatment_types WHERE id = ?`, id).
		Scan(&tt.ID, &tt.Name, &tt.Abbr, &tt.LicenceRequired, &tt.IsGroup, &tt.DefaultDuration, &tt.SortOrder, &tt.AllowedProfessions)
	return tt, notFound(err)
}

func normalizeAllowedProfessions(raw string) string {
	var out []string
	seen := map[string]bool{}
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] || TeamProfessionLabel(p) == "" {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return strings.Join(out, ",")
}

func (s *Store) CreateTreatmentType(ctx context.Context, tt TreatmentType) (int64, error) {
	tt.Name = strings.TrimSpace(tt.Name)
	if tt.Name == "" {
		return 0, errors.New("bezeichnung der Behandlungsart fehlt")
	}
	if tt.DefaultDuration < 0 || tt.DefaultDuration > 480 {
		return 0, errors.New("standarddauer muss zwischen 0 und 480 Minuten liegen")
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO treatment_types (name, abbr, licence_required, is_group, default_duration, sort_order, allowed_professions)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		tt.Name, strings.TrimSpace(tt.Abbr), tt.LicenceRequired, tt.IsGroup, tt.DefaultDuration, tt.SortOrder, normalizeAllowedProfessions(tt.AllowedProfessions))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateTreatmentType(ctx context.Context, tt TreatmentType) error {
	tt.Name = strings.TrimSpace(tt.Name)
	if tt.Name == "" {
		return errors.New("bezeichnung der Behandlungsart fehlt")
	}
	if tt.DefaultDuration < 0 || tt.DefaultDuration > 480 {
		return errors.New("standarddauer muss zwischen 0 und 480 Minuten liegen")
	}
	res, err := s.db.ExecContext(ctx, `UPDATE treatment_types SET name=?, abbr=?, licence_required=?, is_group=?, default_duration=?, allowed_professions=? WHERE id=?`,
		tt.Name, strings.TrimSpace(tt.Abbr), tt.LicenceRequired, tt.IsGroup, tt.DefaultDuration, normalizeAllowedProfessions(tt.AllowedProfessions), tt.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteTreatmentType(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM treatment_types WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- Kostenträger-Qualifikationspflicht ----------

func (s *Store) PayerLicenceRules(ctx context.Context) ([]PayerLicenceRule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT payer_kind, label, licence_required, basis
		FROM payer_licence_rules
		ORDER BY CASE payer_kind WHEN 'gkv' THEN 1 WHEN 'bg' THEN 2 WHEN 'bundeswehr' THEN 3 WHEN 'private' THEN 4 WHEN 'self' THEN 5 ELSE 6 END`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PayerLicenceRule
	for rows.Next() {
		var r PayerLicenceRule
		if err := rows.Scan(&r.PayerKind, &r.Label, &r.LicenceRequired, &r.Basis); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) SetPayerLicenceRequired(ctx context.Context, payerKind string, required bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE payer_licence_rules SET licence_required = ? WHERE payer_kind = ?`, required, payerKind)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- Qualifikationen & Zertifikate ----------

const therapistLicenceSelect = `SELECT l.id, l.therapist_id, COALESCE(l.treatment_type_id, 0),
	COALESCE(tt.name, ''), COALESCE(tt.abbr, ''), l.title, l.cert_number, l.issued_at, l.valid_until,
	l.filename, l.original_name, l.file_size, l.notes, l.created_at
	FROM therapist_licences l
	LEFT JOIN treatment_types tt ON tt.id = l.treatment_type_id`

func scanTherapistLicence(sc scanner) (TherapistLicence, error) {
	var l TherapistLicence
	var created int64
	err := sc.Scan(&l.ID, &l.TherapistID, &l.TreatmentTypeID, &l.TreatmentTypeName, &l.TreatmentTypeAbbr,
		&l.Title, &l.CertNumber, &l.IssuedAt, &l.ValidUntil, &l.Filename, &l.OriginalName, &l.FileSize, &l.Notes, &created)
	l.CreatedAt = time.Unix(created, 0)
	return l, err
}

func (s *Store) TherapistLicences(ctx context.Context, therapistID int64) ([]TherapistLicence, error) {
	where := `ORDER BY l.therapist_id, COALESCE(tt.sort_order, 999), l.valid_until, l.id`
	var args []any
	if therapistID > 0 {
		where = `WHERE l.therapist_id = ? ` + where
		args = append(args, therapistID)
	}
	rows, err := s.db.QueryContext(ctx, therapistLicenceSelect+` `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TherapistLicence
	for rows.Next() {
		l, err := scanTherapistLicence(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) TherapistLicenceByID(ctx context.Context, id int64) (TherapistLicence, error) {
	l, err := scanTherapistLicence(s.db.QueryRowContext(ctx, therapistLicenceSelect+` WHERE l.id = ?`, id))
	return l, notFound(err)
}

func (s *Store) CreateTherapistLicence(ctx context.Context, l TherapistLicence) (int64, error) {
	if l.TherapistID <= 0 {
		return 0, ErrNotFound
	}
	if _, err := s.TherapistProfile(ctx, l.TherapistID); err != nil {
		return 0, err
	}
	l.Title = strings.TrimSpace(l.Title)
	if l.TreatmentTypeID == 0 && l.Title == "" {
		return 0, errors.New("bitte eine Behandlungsart wählen oder einen Zertifikatstitel angeben")
	}
	if l.IssuedAt != "" {
		if _, err := time.Parse("2006-01-02", l.IssuedAt); err != nil {
			return 0, errors.New("ungültiges Ausstellungsdatum")
		}
	}
	if l.ValidUntil != "" {
		if _, err := time.Parse("2006-01-02", l.ValidUntil); err != nil {
			return 0, errors.New("ungültiges Ablaufdatum")
		}
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO therapist_licences
		(therapist_id, treatment_type_id, title, cert_number, issued_at, valid_until, filename, original_name, file_size, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.TherapistID, nullID(l.TreatmentTypeID), l.Title, strings.TrimSpace(l.CertNumber),
		l.IssuedAt, l.ValidUntil, l.Filename, l.OriginalName, l.FileSize, strings.TrimSpace(l.Notes))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DeleteTherapistLicence(ctx context.Context, id int64) (TherapistLicence, error) {
	l, err := s.TherapistLicenceByID(ctx, id)
	if err != nil {
		return TherapistLicence{}, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM therapist_licences WHERE id = ?`, id); err != nil {
		return TherapistLicence{}, err
	}
	return l, nil
}

// ValidTreatmentTypesByTherapist liefert für jeden Behandler die Liste der am
// Stichtag gültigen (nicht abgelaufenen) und berufszulässigen Behandlungsarten-IDs.
func (s *Store) ValidTreatmentTypesByTherapist(ctx context.Context, today string) (map[int64][]int64, error) {
	if today == "" {
		today = time.Now().Format("2006-01-02")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT l.therapist_id, l.treatment_type_id, t.profession_key, COALESCE(tt.allowed_professions, '')
		FROM therapist_licences l
		JOIN therapists t ON t.id = l.therapist_id
		LEFT JOIN treatment_types tt ON tt.id = l.treatment_type_id
		WHERE l.treatment_type_id IS NOT NULL AND (l.valid_until = '' OR l.valid_until >= ?)
		ORDER BY l.therapist_id, l.treatment_type_id`, today)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]int64{}
	for rows.Next() {
		var tid, ttid int64
		var profKey, allowed string
		if err := rows.Scan(&tid, &ttid, &profKey, &allowed); err != nil {
			return nil, err
		}
		if profKey != "" && !(TreatmentType{AllowedProfessions: allowed}).AllowsProfession(profKey) {
			continue
		}
		out[tid] = append(out[tid], ttid)
	}
	return out, rows.Err()
}

// ---------- Urlaub & Abwesenheiten ----------

func validAbsenceKind(k string) bool {
	switch k {
	case "vacation", "training", "sick", "overtime_comp", "other":
		return true
	}
	return false
}

func (s *Store) TherapistAbsences(ctx context.Context, therapistID int64, year int) ([]TherapistAbsence, error) {
	var rows *sql.Rows
	var err error
	if year > 0 {
		start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		end := time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		if therapistID > 0 {
			rows, err = s.db.QueryContext(ctx, `SELECT id, therapist_id, kind, date_from, date_to, work_days, hours, note, block_group, created_at
				FROM therapist_absences WHERE therapist_id = ? AND date_from <= ? AND date_to >= ?
				ORDER BY date_from DESC, id DESC`, therapistID, end, start)
		} else {
			rows, err = s.db.QueryContext(ctx, `SELECT id, therapist_id, kind, date_from, date_to, work_days, hours, note, block_group, created_at
				FROM therapist_absences WHERE date_from <= ? AND date_to >= ?
				ORDER BY date_from DESC, id DESC`, end, start)
		}
	} else {
		rows, err = s.db.QueryContext(ctx, `SELECT id, therapist_id, kind, date_from, date_to, work_days, hours, note, block_group, created_at
			FROM therapist_absences WHERE (? = 0 OR therapist_id = ?)
			ORDER BY date_from DESC, id DESC`, therapistID, therapistID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TherapistAbsence
	for rows.Next() {
		var a TherapistAbsence
		var created int64
		if err := rows.Scan(&a.ID, &a.TherapistID, &a.Kind, &a.DateFrom, &a.DateTo, &a.WorkDays, &a.Hours, &a.Note, &a.BlockGroup, &created); err != nil {
			return nil, err
		}
		a.CreatedAt = time.Unix(created, 0)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) CreateTherapistAbsence(ctx context.Context, a TherapistAbsence) (int64, error) {
	if a.TherapistID <= 0 {
		return 0, ErrNotFound
	}
	profile, err := s.TherapistProfile(ctx, a.TherapistID)
	if err != nil {
		return 0, err
	}
	if a.Kind == "" {
		a.Kind = "vacation"
	}
	if !validAbsenceKind(a.Kind) {
		return 0, errors.New("ungültige Abwesenheitsart")
	}
	from, err := time.Parse("2006-01-02", a.DateFrom)
	if err != nil {
		return 0, errors.New("ungültiges Startdatum")
	}
	if a.DateTo == "" {
		a.DateTo = a.DateFrom
	}
	to, err := time.Parse("2006-01-02", a.DateTo)
	if err != nil || to.Before(from) {
		return 0, errors.New("das Enddatum darf nicht vor dem Startdatum liegen")
	}
	if a.WorkDays <= 0 {
		a.WorkDays = CountWeekdays(a.DateFrom, a.DateTo)
	}
	if a.Hours < 0 {
		return 0, errors.New("stunden dürfen nicht negativ sein")
	}
	if a.Kind == "overtime_comp" && a.Hours == 0 {
		slots, err := s.TherapistWorkSlots(ctx, a.TherapistID)
		if err == nil && len(slots) > 0 {
			minByWD := map[int]int{}
			for _, sl := range slots {
				wd := sl.Weekday
				minByWD[wd] += sl.EndMin - sl.StartMin
			}
			totalMin := 0
			for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
				wd := int(d.Weekday())
				if wd == 0 {
					wd = 7
				}
				totalMin += minByWD[wd]
			}
			a.Hours = math.Round(float64(totalMin)/60.0*100) / 100
		}
		if a.Hours == 0 {
			perDay := 8.0
			if profile.WeeklyHours > 0 {
				perDay = profile.WeeklyHours / 5.0
			}
			a.Hours = math.Round(a.WorkDays*perDay*100) / 100
		}
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO therapist_absences
		(therapist_id, kind, date_from, date_to, work_days, hours, note, block_group)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		a.TherapistID, a.Kind, a.DateFrom, a.DateTo, a.WorkDays, a.Hours, strings.TrimSpace(a.Note), a.BlockGroup)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DeleteTherapistAbsence(ctx context.Context, id int64) (TherapistAbsence, error) {
	var a TherapistAbsence
	var created int64
	err := s.db.QueryRowContext(ctx, `SELECT id, therapist_id, kind, date_from, date_to, work_days, hours, note, block_group, created_at
		FROM therapist_absences WHERE id = ?`, id).
		Scan(&a.ID, &a.TherapistID, &a.Kind, &a.DateFrom, &a.DateTo, &a.WorkDays, &a.Hours, &a.Note, &a.BlockGroup, &created)
	if err != nil {
		return TherapistAbsence{}, notFound(err)
	}
	a.CreatedAt = time.Unix(created, 0)
	if _, err := s.db.ExecContext(ctx, `DELETE FROM therapist_absences WHERE id = ?`, id); err != nil {
		return TherapistAbsence{}, err
	}
	if a.BlockGroup != "" {
		_, _ = s.db.ExecContext(ctx, `DELETE FROM calendar_blocks WHERE group_uid = ?`, a.BlockGroup)
	}
	return a, nil
}

// VacationSummaryFor berechnet Urlaubsanspruch, genutzte Urlaubstage, Resturlaub
// sowie Fortbildungs-, Krankheits- und Überstundenausgleichstage eines Behandlers im gewählten Jahr.
func (s *Store) VacationSummaryFor(ctx context.Context, profile TherapistProfile, year int) (VacationSummary, []TherapistAbsence, error) {
	if year <= 0 {
		year = time.Now().Year()
	}
	absences, err := s.TherapistAbsences(ctx, profile.ID, year)
	if err != nil {
		return VacationSummary{}, nil, err
	}
	sum := VacationSummary{
		Year:        year,
		Entitlement: profile.AnnualVacationDays,
	}
	for _, a := range absences {
		switch a.Kind {
		case "vacation":
			sum.VacationUsed += a.WorkDays
		case "training":
			sum.TrainingDays += a.WorkDays
		case "sick":
			sum.SickDays += a.WorkDays
		case "overtime_comp":
			sum.OvertimeCompDays += a.WorkDays
		default:
			sum.OtherDays += a.WorkDays
		}
	}
	sum.VacationLeft = float64(sum.Entitlement) - sum.VacationUsed
	return sum, absences, nil
}

// OvertimeSummaryFor berechnet aufgebaute Überstunden aus Terminen außerhalb der
// gespeicherten Arbeitszeiten sowie abgezogene Ausgleichsstunden (Minusstunden erlaubt).
func (s *Store) OvertimeSummaryFor(ctx context.Context, profile TherapistProfile, absences []TherapistAbsence, year int) (OvertimeSummary, error) {
	if year <= 0 {
		year = time.Now().Year()
	}
	sum := OvertimeSummary{Year: year}
	slots, err := s.TherapistWorkSlots(ctx, profile.ID)
	if err != nil {
		return OvertimeSummary{}, err
	}
	sum.HasSchedule = len(slots) > 0
	for _, a := range absences {
		if a.Kind == "overtime_comp" {
			h := a.Hours
			if h == 0 {
				perDay := 8.0
				if profile.WeeklyHours > 0 {
					perDay = profile.WeeklyHours / 5.0
				}
				h = a.WorkDays * perDay
			}
			sum.TakenHours += h
		}
	}
	if sum.HasSchedule {
		byWD := map[int][]WorkSlot{}
		for _, sl := range slots {
			byWD[sl.Weekday] = append(byWD[sl.Weekday], sl)
		}
		rangesByWD := make(map[int][]WorkRange, len(byWD))
		for wd, list := range byWD {
			rangesByWD[wd] = MergeWorkRanges(list)
		}
		from := time.Date(year, 1, 1, 0, 0, 0, 0, time.Local).Unix()
		to := time.Date(year+1, 1, 1, 0, 0, 0, 0, time.Local).Unix()
		rows, err := s.db.QueryContext(ctx, `SELECT a.id, a.starts_at, a.duration_min, a.title, p.name
			FROM appointments a
			JOIN patients p ON p.id = a.patient_id
			WHERE a.therapist_id = ?
			  AND a.cancelled = 0
			  AND a.all_day = 0
			  AND a.starts_at >= ? AND a.starts_at < ?
			ORDER BY a.starts_at ASC`, profile.ID, from, to)
		if err != nil {
			return OvertimeSummary{}, err
		}
		defer rows.Close()
		earnedMin := 0
		for rows.Next() {
			var id int64
			var startsAt int64
			var dur int
			var title, patName string
			if err := rows.Scan(&id, &startsAt, &dur, &title, &patName); err != nil {
				return OvertimeSummary{}, err
			}
			if dur <= 0 {
				continue
			}
			st := time.Unix(startsAt, 0).In(time.Local)
			wd := int(st.Weekday())
			if wd == 0 {
				wd = 7
			}
			sMin := st.Hour()*60 + st.Minute()
			eMin := sMin + dur
			if eMin > 1440 {
				eMin = 1440
			}
			overlap := 0
			for _, wr := range rangesByWD[wd] {
				lo := max(sMin, wr.StartMin)
				hi := min(eMin, wr.EndMin)
				if hi > lo {
					overlap += hi - lo
				}
			}
			outside := (eMin - sMin) - overlap
			if outside > 0 {
				earnedMin += outside
				sum.Entries = append(sum.Entries, OvertimeEntry{
					AppointmentID: id,
					DayYMD:        st.Format("2006-01-02"),
					Time:          st.Format("15:04"),
					PatientName:   patName,
					Title:         title,
					DurationMin:   dur,
					OutsideMin:    outside,
					OutsideHours:  math.Round(float64(outside)/60.0*100) / 100,
				})
			}
		}
		if err := rows.Err(); err != nil {
			return OvertimeSummary{}, err
		}
		sum.EarnedHours = math.Round(float64(earnedMin)/60.0*100) / 100
	}
	sum.TakenHours = math.Round(sum.TakenHours*100) / 100
	sum.NetHours = math.Round((sum.EarnedHours-sum.TakenHours)*100) / 100
	return sum, nil
}

// ExpiringLicence beschreibt ein abgelaufenes oder bald auslaufendes Zertifikat
// für die Recall-Liste im Admin-Überblick.
type ExpiringLicence struct {
	ID            int64
	TherapistID   int64
	TherapistName string
	TreatmentCode string
	TreatmentName string
	Title         string
	ValidUntil    string
	Expired       bool
}

// ExpiringLicences liefert alle Zertifikate mit Ablaufdatum bis einschließlich cutoff.
func (s *Store) ExpiringLicences(ctx context.Context, today, cutoff string) ([]ExpiringLicence, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT l.id, l.therapist_id, t.name, COALESCE(tt.abbr, ''), COALESCE(tt.name, ''), l.title, l.valid_until
		FROM therapist_licences l
		JOIN therapists t ON t.id = l.therapist_id
		LEFT JOIN treatment_types tt ON tt.id = l.treatment_type_id
		WHERE l.valid_until <> '' AND l.valid_until <= ?
		ORDER BY l.valid_until ASC, t.name COLLATE NOCASE`, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ExpiringLicence
	for rows.Next() {
		var x ExpiringLicence
		if err := rows.Scan(&x.ID, &x.TherapistID, &x.TherapistName, &x.TreatmentCode, &x.TreatmentName, &x.Title, &x.ValidUntil); err != nil {
			return nil, err
		}
		x.Expired = x.ValidUntil < today
		out = append(out, x)
	}
	return out, rows.Err()
}

// ---------- Regelmäßige Arbeitszeiten ----------

// WorkSlot beschreibt einen einzelnen Arbeitszeit-Block (z. B. 30 Min.) an einem Wochentag (1=Mo..7=So).
type WorkSlot struct {
	TherapistID int64
	Weekday     int // 1=Mo .. 7=So
	StartMin    int
	EndMin      int
}

// WorkRange fasst zusammenhängende Arbeitszeit-Blöcke zu einem Bereich zusammen.
type WorkRange struct {
	StartMin int
	EndMin   int
}

// TherapistWorkSlots liefert gespeicherte Arbeitszeit-Blöcke (therapistID=0: alle Behandler).
func (s *Store) TherapistWorkSlots(ctx context.Context, therapistID int64) ([]WorkSlot, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT therapist_id, weekday, start_min, end_min
		FROM therapist_work_slots
		WHERE (? = 0 OR therapist_id = ?)
		ORDER BY therapist_id, weekday, start_min`, therapistID, therapistID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WorkSlot
	for rows.Next() {
		var w WorkSlot
		if err := rows.Scan(&w.TherapistID, &w.Weekday, &w.StartMin, &w.EndMin); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// SetTherapistWorkSlots ersetzt alle Arbeitszeit-Blöcke eines Behandlers in einer Transaktion.
func (s *Store) SetTherapistWorkSlots(ctx context.Context, therapistID int64, slots []WorkSlot) error {
	if therapistID <= 0 {
		return errors.New("ungültiger Behandler")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM therapist_work_slots WHERE therapist_id = ?`, therapistID); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO therapist_work_slots (therapist_id, weekday, start_min, end_min) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer func() { _ = stmt.Close() }()
	seen := map[[2]int]bool{}
	for _, sl := range slots {
		if sl.Weekday < 1 || sl.Weekday > 7 || sl.StartMin < 0 || sl.EndMin > 1440 || sl.EndMin <= sl.StartMin {
			continue
		}
		key := [2]int{sl.Weekday, sl.StartMin}
		if seen[key] {
			continue
		}
		seen[key] = true
		if _, err := stmt.ExecContext(ctx, therapistID, sl.Weekday, sl.StartMin, sl.EndMin); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// MergeWorkRanges verschmilzt direkt aneinanderliegende Blöcke eines Tages.
func MergeWorkRanges(slots []WorkSlot) []WorkRange {
	if len(slots) == 0 {
		return nil
	}
	sorted := make([]WorkSlot, len(slots))
	copy(sorted, slots)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].StartMin != sorted[j].StartMin {
			return sorted[i].StartMin < sorted[j].StartMin
		}
		return sorted[i].EndMin < sorted[j].EndMin
	})
	var out []WorkRange
	cur := WorkRange{StartMin: sorted[0].StartMin, EndMin: sorted[0].EndMin}
	for _, sl := range sorted[1:] {
		if sl.StartMin <= cur.EndMin {
			if sl.EndMin > cur.EndMin {
				cur.EndMin = sl.EndMin
			}
		} else {
			out = append(out, cur)
			cur = WorkRange{StartMin: sl.StartMin, EndMin: sl.EndMin}
		}
	}
	out = append(out, cur)
	return out
}

// ---------- Persönlicher Kalender-Link für Angestellte ----------

// TherapistCalToken liefert den Abo-Token des Behandelnden und legt ihn bei Bedarf an.
func (s *Store) TherapistCalToken(ctx context.Context, id int64) (string, error) {
	var tok sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT cal_token FROM therapists WHERE id = ?`, id).Scan(&tok); err != nil {
		return "", notFound(err)
	}
	if tok.Valid && tok.String != "" {
		return tok.String, nil
	}
	return s.RotateTherapistCalToken(ctx, id)
}

// RotateTherapistCalToken erzeugt einen neuen Token; der alte Link/QR-Code verfällt sofort.
func (s *Store) RotateTherapistCalToken(ctx context.Context, id int64) (string, error) {
	tok := randomToken(24)
	res, err := s.db.ExecContext(ctx, `UPDATE therapists SET cal_token = ? WHERE id = ?`, tok, id)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", ErrNotFound
	}
	return tok, nil
}

// TherapistByCalToken sucht einen Behandelnden anhand seines öffentlichen Feed-Tokens.
func (s *Store) TherapistByCalToken(ctx context.Context, token string) (TherapistProfile, error) {
	if len(token) < 32 {
		return TherapistProfile{}, ErrNotFound
	}
	t, err := scanTherapistProfile(s.db.QueryRowContext(ctx, `SELECT `+therapistProfileCols+` FROM therapists WHERE cal_token = ?`, token))
	if errors.Is(err, sql.ErrNoRows) {
		return TherapistProfile{}, ErrNotFound
	}
	return t, err
}

// TherapistFeedEntries liefert alle Termine und Sperrzeiten eines Behandelnden ab since
// für den persönlichen ICS-Kalender-Feed (bewusst ohne Patientennamen).
func (s *Store) TherapistFeedEntries(ctx context.Context, therapistID int64, since time.Time) ([]Appointment, error) {
	from := since.Unix()
	var out []Appointment
	rows, err := s.db.QueryContext(ctx, `SELECT id, uid, starts_at, duration_min, all_day, title, location, note, cancelled, sequence, updated_at
		FROM appointments
		WHERE therapist_id = ? AND starts_at >= ?
		ORDER BY starts_at ASC`, therapistID, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a Appointment
		var startsAt, updated int64
		if err := rows.Scan(&a.ID, &a.UID, &startsAt, &a.Duration, &a.AllDay, &a.Title, &a.Location, &a.Note, &a.Cancelled, &a.Sequence, &updated); err != nil {
			return nil, err
		}
		a.Kind = "termin"
		a.TherapistID = therapistID
		a.Start = time.Unix(startsAt, 0).In(time.Local)
		a.Updated = time.Unix(updated, 0).In(time.Local)
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	brows, err := s.db.QueryContext(ctx, `SELECT id, starts_at, duration_min, all_day, title, note
		FROM calendar_blocks
		WHERE therapist_id = ? AND (starts_at + duration_min * 60) >= ?
		ORDER BY starts_at ASC`, therapistID, from)
	if err != nil {
		return nil, err
	}
	defer brows.Close()
	for brows.Next() {
		var b Appointment
		var startsAt int64
		if err := brows.Scan(&b.ID, &startsAt, &b.Duration, &b.AllDay, &b.Title, &b.Note); err != nil {
			return nil, err
		}
		b.Kind = "block"
		b.UID = fmt.Sprintf("block-%d", b.ID)
		b.TherapistID = therapistID
		b.Start = time.Unix(startsAt, 0).In(time.Local)
		b.Updated = b.Start
		out = append(out, b)
	}
	return out, brows.Err()
}
