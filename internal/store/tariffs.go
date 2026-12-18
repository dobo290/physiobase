package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// TariffVersion repräsentiert eine explizit vom Admin angelegte oder importierte
// Tarif-/Preisliste (GKV-Tarifupdate, Privatpreisliste, Zusatzpositionen, BG/Bundeswehr).
type TariffVersion struct {
	ID         int64
	Profession string // physiotherapy, occupational-therapy, speech-language-pathology
	PayerKind  string // gkv, private, bg, bundeswehr
	Version    string
	ValidFrom  string // YYYY-MM-DD
	SourceURL  string
	Checksum   string
	Active     bool
	Notes      string
	RateCount  int
	CreatedAt  time.Time
}

// TariffRate ist eine einzelne Position innerhalb einer Tarifversion.
type TariffRate struct {
	ID              int64
	TariffVersionID int64
	Code            string
	Name            string
	Category        string // treatment, diagnostic, supplement
	UnitPriceCents  int64
	CopayCents      int64
	DurationMin     int
}

// CopayRule ist eine getrennt versionierte GKV-Zuzahlungsregel (feste
// Rezeptgebühr + prozentualer Anteil, gültig ab Datum der ersten Behandlung).
type CopayRule struct {
	ID                   int64
	ValidFrom            string // YYYY-MM-DD
	PrescriptionFeeCents int64
	Percent              int
	Source               string
	CreatedAt            time.Time
}

func validPayerKind(k string) bool {
	switch k {
	case "gkv", "private", "bg", "bundeswehr":
		return true
	}
	return false
}

func validRateCategory(c string) bool {
	switch c {
	case "treatment", "diagnostic", "supplement":
		return true
	}
	return false
}

// ComputeTariffChecksum berechnet eine stabile SHA-256-Prüfsumme über Metadaten und Positionen.
func ComputeTariffChecksum(v TariffVersion, rates []TariffRate) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s|%s|%s|%s|%s\n", v.Profession, v.PayerKind, v.Version, v.ValidFrom, v.SourceURL)
	for _, r := range rates {
		_, _ = fmt.Fprintf(h, "%s|%s|%s|%d|%d|%d\n", r.Category, r.Code, r.Name, r.UnitPriceCents, r.CopayCents, r.DurationMin)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Store) TariffVersions(ctx context.Context) ([]TariffVersion, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT tv.id, tv.profession, tv.payer_kind, tv.version, tv.valid_from,
		tv.source_url, tv.checksum, tv.active, tv.notes, tv.created_at,
		(SELECT count(*) FROM tariff_rates r WHERE r.tariff_version_id = tv.id)
		FROM tariff_versions tv
		ORDER BY tv.valid_from DESC, tv.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TariffVersion
	for rows.Next() {
		var tv TariffVersion
		var created int64
		if err := rows.Scan(&tv.ID, &tv.Profession, &tv.PayerKind, &tv.Version, &tv.ValidFrom,
			&tv.SourceURL, &tv.Checksum, &tv.Active, &tv.Notes, &created, &tv.RateCount); err != nil {
			return nil, err
		}
		tv.CreatedAt = time.Unix(created, 0)
		out = append(out, tv)
	}
	return out, rows.Err()
}

func (s *Store) TariffRates(ctx context.Context, versionID int64) ([]TariffRate, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, tariff_version_id, code, name, category, unit_price_cents, copay_cents, duration_min
		FROM tariff_rates WHERE tariff_version_id = ?
		ORDER BY CASE category WHEN 'treatment' THEN 0 WHEN 'diagnostic' THEN 1 ELSE 2 END, code, name`, versionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TariffRate
	for rows.Next() {
		var r TariffRate
		if err := rows.Scan(&r.ID, &r.TariffVersionID, &r.Code, &r.Name, &r.Category, &r.UnitPriceCents, &r.CopayCents, &r.DurationMin); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateTariffVersion speichert eine neue Tarifversion samt Positionen atomar.
// Bestehende Verordnungen, Termine und historische Abrechnungen bleiben unberührt.
func (s *Store) CreateTariffVersion(ctx context.Context, v TariffVersion, rates []TariffRate) (int64, error) {
	v.Profession = strings.TrimSpace(v.Profession)
	if v.Profession == "" {
		v.Profession = "physiotherapy"
	}
	if !KnownProfession(v.Profession) {
		return 0, errors.New("ungültige Berufsgruppe")
	}
	v.PayerKind = strings.TrimSpace(v.PayerKind)
	if v.PayerKind == "" {
		v.PayerKind = "gkv"
	}
	if !validPayerKind(v.PayerKind) {
		return 0, errors.New("ungültiger Kostenträger-Typ")
	}
	v.Version = strings.TrimSpace(v.Version)
	if v.Version == "" {
		return 0, errors.New("bitte eine Versionsbezeichnung angeben")
	}
	v.ValidFrom = strings.TrimSpace(v.ValidFrom)
	if _, err := time.Parse("2006-01-02", v.ValidFrom); err != nil {
		return 0, errors.New("bitte ein gültiges Gültigkeitsdatum (JJJJ-MM-TT) angeben")
	}
	cleaned := make([]TariffRate, 0, len(rates))
	for _, r := range rates {
		r.Name = strings.TrimSpace(r.Name)
		r.Code = strings.TrimSpace(r.Code)
		if r.Name == "" {
			continue
		}
		if r.Category == "" {
			r.Category = "treatment"
		}
		if !validRateCategory(r.Category) {
			return 0, errors.New("ungültige Positionskategorie")
		}
		if r.UnitPriceCents < 0 || r.CopayCents < 0 || r.DurationMin < 0 {
			return 0, errors.New("preise, Zuzahlungen und Dauer dürfen nicht negativ sein")
		}
		cleaned = append(cleaned, r)
	}
	if strings.TrimSpace(v.Checksum) == "" {
		v.Checksum = ComputeTariffChecksum(v, cleaned)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO tariff_versions
		(profession, payer_kind, version, valid_from, source_url, checksum, active, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		v.Profession, v.PayerKind, v.Version, v.ValidFrom, strings.TrimSpace(v.SourceURL), v.Checksum, v.Active, strings.TrimSpace(v.Notes))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, r := range cleaned {
		if _, err := tx.ExecContext(ctx, `INSERT INTO tariff_rates
			(tariff_version_id, code, name, category, unit_price_cents, copay_cents, duration_min)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, r.Code, r.Name, r.Category, r.UnitPriceCents, r.CopayCents, r.DurationMin); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func (s *Store) SetTariffVersionActive(ctx context.Context, id int64, active bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE tariff_versions SET active = ? WHERE id = ?`, active, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteTariffVersion(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM tariff_versions WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) AddTariffRate(ctx context.Context, versionID int64, r TariffRate) (int64, error) {
	r.Name = strings.TrimSpace(r.Name)
	r.Code = strings.TrimSpace(r.Code)
	if r.Name == "" {
		return 0, errors.New("bezeichnung der Position fehlt")
	}
	if r.Category == "" {
		r.Category = "treatment"
	}
	if !validRateCategory(r.Category) {
		return 0, errors.New("ungültige Positionskategorie")
	}
	if r.UnitPriceCents < 0 || r.CopayCents < 0 || r.DurationMin < 0 {
		return 0, errors.New("preise, Zuzahlungen und Dauer dürfen nicht negativ sein")
	}
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM tariff_versions WHERE id = ?`, versionID).Scan(&exists); err != nil {
		return 0, err
	}
	if exists == 0 {
		return 0, ErrNotFound
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO tariff_rates
		(tariff_version_id, code, name, category, unit_price_cents, copay_cents, duration_min)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		versionID, r.Code, r.Name, r.Category, r.UnitPriceCents, r.CopayCents, r.DurationMin)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) DeleteTariffRate(ctx context.Context, rateID int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM tariff_rates WHERE id = ?`, rateID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ActiveTariffOn liefert die neueste aktive Tarifversion für Berufsgruppe und Kostenträger,
// deren Gültigkeitsdatum am oder vor onDate liegt.
func (s *Store) ActiveTariffOn(ctx context.Context, profession, payerKind, onDate string) (TariffVersion, []TariffRate, bool, error) {
	if onDate == "" {
		onDate = time.Now().Format("2006-01-02")
	}
	var tv TariffVersion
	var created int64
	err := s.db.QueryRowContext(ctx, `SELECT id, profession, payer_kind, version, valid_from, source_url, checksum, active, notes, created_at
		FROM tariff_versions
		WHERE profession = ? AND payer_kind = ? AND active = 1 AND valid_from <= ?
		ORDER BY valid_from DESC, id DESC LIMIT 1`, profession, payerKind, onDate).
		Scan(&tv.ID, &tv.Profession, &tv.PayerKind, &tv.Version, &tv.ValidFrom, &tv.SourceURL, &tv.Checksum, &tv.Active, &tv.Notes, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return TariffVersion{}, nil, false, nil
	}
	if err != nil {
		return TariffVersion{}, nil, false, err
	}
	tv.CreatedAt = time.Unix(created, 0)
	rates, err := s.TariffRates(ctx, tv.ID)
	if err != nil {
		return TariffVersion{}, nil, false, err
	}
	tv.RateCount = len(rates)
	return tv, rates, true, nil
}

// effectiveRateForCodeTx sucht innerhalb einer Transaktion den aktiven Tarifpreis
// für eine Positionsnummer am Leistungsdatum onDate.
func effectiveRateForCodeTx(ctx context.Context, q rowQueryer, profession, payerKind, code, onDate string) (TariffRate, TariffVersion, bool, error) {
	code = strings.TrimSpace(code)
	if code == "" || onDate == "" {
		return TariffRate{}, TariffVersion{}, false, nil
	}
	var tv TariffVersion
	var r TariffRate
	err := q.QueryRowContext(ctx, `SELECT tv.id, tv.version, tv.valid_from, tv.source_url,
		r.id, r.code, r.name, r.category, r.unit_price_cents, r.copay_cents, r.duration_min
		FROM tariff_rates r
		JOIN tariff_versions tv ON tv.id = r.tariff_version_id
		WHERE tv.profession = ? AND tv.payer_kind = ? AND tv.active = 1 AND tv.valid_from <= ? AND r.code = ?
		ORDER BY tv.valid_from DESC, tv.id DESC, r.id DESC LIMIT 1`,
		profession, payerKind, onDate, code).
		Scan(&tv.ID, &tv.Version, &tv.ValidFrom, &tv.SourceURL,
			&r.ID, &r.Code, &r.Name, &r.Category, &r.UnitPriceCents, &r.CopayCents, &r.DurationMin)
	if errors.Is(err, sql.ErrNoRows) {
		return TariffRate{}, TariffVersion{}, false, nil
	}
	if err != nil {
		return TariffRate{}, TariffVersion{}, false, err
	}
	return r, tv, true, nil
}

// EffectiveRateForCode liefert den aktiven Tarifpreis für eine Positionsnummer am Leistungsdatum.
func (s *Store) EffectiveRateForCode(ctx context.Context, profession, payerKind, code, onDate string) (TariffRate, TariffVersion, bool, error) {
	return effectiveRateForCodeTx(ctx, s.db, profession, payerKind, code, onDate)
}

// ---------- Zuzahlungsregeln (getrennt von Preislisten) ----------

func (s *Store) CopayRules(ctx context.Context) ([]CopayRule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, valid_from, prescription_fee_cents, percent, source, created_at
		FROM copay_rules ORDER BY valid_from DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CopayRule
	for rows.Next() {
		var r CopayRule
		var created int64
		if err := rows.Scan(&r.ID, &r.ValidFrom, &r.PrescriptionFeeCents, &r.Percent, &r.Source, &created); err != nil {
			return nil, err
		}
		r.CreatedAt = time.Unix(created, 0)
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) UpsertCopayRule(ctx context.Context, r CopayRule) error {
	r.ValidFrom = strings.TrimSpace(r.ValidFrom)
	if _, err := time.Parse("2006-01-02", r.ValidFrom); err != nil {
		return errors.New("bitte ein gültiges Gültigkeitsdatum (JJJJ-MM-TT) angeben")
	}
	if r.PrescriptionFeeCents < 0 || r.Percent < 0 || r.Percent > 100 {
		return errors.New("rezeptgebühr oder Prozentsatz ungültig")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO copay_rules (valid_from, prescription_fee_cents, percent, source)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(valid_from) DO UPDATE SET
			prescription_fee_cents = excluded.prescription_fee_cents,
			percent = excluded.percent,
			source = excluded.source`,
		r.ValidFrom, r.PrescriptionFeeCents, r.Percent, strings.TrimSpace(r.Source))
	return err
}

func (s *Store) DeleteCopayRule(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM copay_rules WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// CopayRuleOn liefert die am Stichtag (z. B. Datum der ersten erbrachten Behandlung)
// gültige GKV-Zuzahlungsregel. Fallback ist 10,00 EUR + 10 %.
func (s *Store) CopayRuleOn(ctx context.Context, date string) (CopayRule, error) {
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	var r CopayRule
	var created int64
	err := s.db.QueryRowContext(ctx, `SELECT id, valid_from, prescription_fee_cents, percent, source, created_at
		FROM copay_rules WHERE valid_from <= ? ORDER BY valid_from DESC, id DESC LIMIT 1`, date).
		Scan(&r.ID, &r.ValidFrom, &r.PrescriptionFeeCents, &r.Percent, &r.Source, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return CopayRule{ValidFrom: "2004-01-01", PrescriptionFeeCents: 1000, Percent: 10}, nil
	}
	if err != nil {
		return CopayRule{}, err
	}
	r.CreatedAt = time.Unix(created, 0)
	return r, nil
}
