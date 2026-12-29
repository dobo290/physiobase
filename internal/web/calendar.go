package web

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"forge.gpl-nas.de/physiobase/internal/store"
)

// Der Kalender ist der Tagesplan der Praxis: eine Spalte pro Behandler, Zeitachse,
// Blöcke zum Verschieben. Er wird als SVG gerendert (kein Inline-CSS wegen der CSP,
// keine Positionierung per style-Attribut). Die Woche ist eine Übersicht mit einer
// Karte pro Tag.

const (
	calWidth    = 1320.0 // viewBox-Breite; verhindert übermäßiges Aufzoomen auf breiten Monitoren
	calGutter   = 62.0   // Platz für die Uhrzeiten
	calHeader   = 42.0   // Kopfzeile mit den Behandlern
	calBottom   = 12.0
	calPxPerMin = 1.0
)

// calParams sind die Ansichtsparameter aus der Adresse.
type calParams struct {
	View      string // "tag" oder "woche"
	Day       time.Time
	RawDay    time.Time // Tag aus der Adresse, auch wenn die Woche auf Montag springt
	Therapist int64
	Location  string
	Mine      bool
	Weekend   bool
	Selected  int64
}

// calBlock ist ein Termin mit seiner Geometrie im Tagesplan.
type calBlock struct {
	A           store.Appointment
	X, Y, W, H  float64
	Lane        int
	Lanes       int
	Conflict    bool
	Absent      bool
	AbsentLabel string
}

// calColumn ist eine Spalte im Tagesplan (ein Behandler).
type calColumn struct {
	TherapistID int64
	Name        string
	X, W        float64
	Blocks      []calBlock
	Count       int
	Absent      bool
	AbsentLabel string
	OffHours    []store.WorkRange
}

// calAbsentReminder erinnert an einen Patiententermin während einer Abwesenheit/Sperrzeit.
type calAbsentReminder struct {
	ID            int64
	DayYMD        string
	Time          string
	PatientName   string
	TherapistName string
	Reason        string
}

// calBand ist ein ganztägiger Eintrag als Band über dem Zeitraster.
type calBand struct {
	A          store.Appointment
	X, Y, W, H float64
}

// calDay ist ein Tag in der Wochenansicht.
type calDay struct {
	Day        time.Time
	Label      string
	ShortLabel string
	Today      bool
	Appts      []store.Appointment // nur Termine mit Uhrzeit
	AllDay     []store.Appointment // ganztägige Einträge, die diesen Tag berühren
	Columns    []calColumn         // nur in der Tagesansicht gefüllt
}

// calView ist alles, was die Vorlage zum Zeichnen braucht.
type calView struct {
	View                  string
	Day                   time.Time
	From, To              time.Time
	Grid                  int
	StartMin              int
	EndMin                int
	Width                 float64
	Height                float64
	Columns               []calColumn
	Days                  []calDay
	ShowWeekend           bool
	AllDay                []calBand
	AbsentByDay           map[string]map[int64]string
	AbsentApptIDs         map[int64]string
	AbsentReminders       []calAbsentReminder
	WorkByTherapistDay    map[int64]map[int][]store.WorkRange
	HasWorkSchedule       map[int64]bool
	HeaderH               float64
	Appts                 []store.Appointment
	Therapists            []store.Therapist
	Filter                calParams
	Locations             []string
	MineOK                bool
	Selected              *store.Appointment
	SelectedPrescriptions []store.Prescription
	LatestBefund          map[int64]store.Befund
	IsReception           bool
	QuickDay              time.Time // Vorbelegung für „+ Termin“ im Kopf
	Conflicts             []string
	Empty                 bool
	// Vorlage: Navigation, Schnell-Anlage, Druck
	PrevDay, NextDay string
	WeekLabel        string
	WeekEnd          string
	Patients         []store.Patient
	AF               apptFormData
}

func parseClock(v string, def int) int {
	p := strings.SplitN(strings.TrimSpace(v), ":", 2)
	if len(p) != 2 {
		return def
	}
	h, err1 := strconv.Atoi(p[0])
	m, err2 := strconv.Atoi(p[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return def
	}
	return h*60 + m
}

func (s *Server) calendarGrid() int {
	n, err := strconv.Atoi(strings.TrimSpace(s.rawText("calendar_grid")))
	if err != nil || (n != 5 && n != 10) {
		return 10
	}
	return n
}

func (s *Server) calendarStartMin() int { return parseClock(s.rawText("calendar_start"), 8*60) }
func (s *Server) calendarEndMin() int   { return parseClock(s.rawText("calendar_end"), 20*60) }

// calParamsFrom liest die Ansicht aus der Adresse (tag, ansicht, behandler, ort, meine, termin).
func calParamsFrom(r *http.Request) calParams {
	q := r.URL.Query()
	p := calParams{View: "tag", Day: startOfDay(time.Now())}
	if q.Get("ansicht") == "woche" {
		p.View = "woche"
	}
	if v := q.Get("tag"); v != "" {
		if t, err := time.ParseInLocation("2006-01-02", v, time.Local); err == nil {
			p.Day = t
			p.RawDay = t
		}
	}
	if p.View == "woche" {
		p.Day = startOfWeek(p.Day)
	}
	p.Therapist, _ = strconv.ParseInt(q.Get("behandler"), 10, 64)
	p.Location = strings.TrimSpace(q.Get("ort"))
	p.Mine = q.Get("meine") == "1"
	p.Weekend = q.Get("we") == "1"
	p.Selected, _ = strconv.ParseInt(q.Get("termin"), 10, 64)
	return p
}

func startOfWeek(t time.Time) time.Time {
	d := startOfDay(t)
	off := (int(d.Weekday()) + 6) % 7 // Montag = 0
	return d.AddDate(0, 0, -off)
}

// buildCalendar sammelt Termine, Behandler und Spalten für die Ansicht.
func (s *Server) buildCalendar(ctx context.Context, r *http.Request, p calParams) (*calView, error) {
	v := &calView{
		View: p.View, Day: p.Day, Grid: s.calendarGrid(),
		StartMin: s.calendarStartMin(), EndMin: s.calendarEndMin(),
		Width: calWidth, Filter: p,
	}
	if v.EndMin <= v.StartMin {
		v.StartMin, v.EndMin = 8*60, 20*60
	}
	if u, ok := currentUser(r); ok {
		if u.TherapistID > 0 {
			v.MineOK = true
		}
		v.IsReception = u.IsReception()
	}
	// Behandler-Zuordnung: "nur meine Spalte" wirkt nur, wenn ein Behandler hinterlegt ist.
	if p.Mine && v.MineOK {
		if u, ok := currentUser(r); ok {
			p.Therapist = u.TherapistID
		}
	}
	v.Filter = p

	if v.View == "woche" {
		v.From, v.To = p.Day, p.Day.AddDate(0, 0, 7)
	} else {
		v.From, v.To = p.Day, p.Day.AddDate(0, 0, 1)
	}
	as, err := s.st.AppointmentsBetween(ctx, v.From, v.To, 0)
	if err != nil {
		return nil, err
	}
	if allowed, scoped, err := s.accessiblePatientSet(r); err != nil {
		return nil, err
	} else if scoped {
		var filtered []store.Appointment
		for _, a := range as {
			if a.PatientID == 0 || allowed[a.PatientID] {
				filtered = append(filtered, a)
			}
		}
		as = filtered
	}
	blocks, err := s.st.CalendarBlocksBetween(ctx, v.From, v.To)
	if err != nil {
		return nil, err
	}
	notes, err := s.st.NotesBetween(ctx, v.From, v.To)
	if err != nil {
		return nil, err
	}
	// Termine, Sperrzeiten und Notizen gemeinsam anzeigen.
	all := make([]store.Appointment, 0, len(as)+len(blocks)+len(notes))
	all = append(all, as...)
	for _, b := range blocks {
		all = append(all, blockAsAppointment(b))
	}
	for _, n := range notes {
		all = append(all, noteAsAppointment(n))
	}
	// Ort-Filter: leerer Ort gilt als Praxisadresse.
	locs, err := s.st.DistinctLocations(ctx, v.From, v.To)
	if err != nil {
		return nil, err
	}
	v.Locations = locs
	var filtered []store.Appointment
	for _, a := range all {
		if p.Therapist > 0 && a.TherapistID != p.Therapist {
			continue
		}
		// Sperrzeiten und Notizen haben keinen Ort und bleiben beim Ortsfilter sichtbar.
		if a.Kind == "termin" && p.Location != "" && effectiveLocation(a.Location, s.address()) != p.Location {
			continue
		}
		// Notizen ohne Behandler gelten für alle Spalten.
		if p.Therapist > 0 && a.Kind == "notiz" && a.TherapistID == 0 {
			filtered = append(filtered, a)
			continue
		}
		filtered = append(filtered, a)
	}
	// Ganztägige Einträge kommen als Band über das Zeitraster, der Rest in die Spalten.
	timed := make([]store.Appointment, 0, len(filtered))
	var allDay []store.Appointment
	for _, a := range filtered {
		if a.AllDay {
			allDay = append(allDay, a)
			continue
		}
		timed = append(timed, a)
	}
	v.Appts = filtered
	v.Empty = len(filtered) == 0

	therapists, err := s.st.Therapists(ctx, false)
	if err != nil {
		return nil, err
	}
	v.Therapists = therapists

	// Regelmäßige Arbeitszeiten laden (0 Einträge bei einem Behandler = keine Einschränkung).
	v.WorkByTherapistDay = map[int64]map[int][]store.WorkRange{}
	v.HasWorkSchedule = map[int64]bool{}
	allWorkSlots, err := s.st.TherapistWorkSlots(ctx, 0)
	if err != nil {
		return nil, err
	}
	rawByTD := map[int64]map[int][]store.WorkSlot{}
	for _, sl := range allWorkSlots {
		v.HasWorkSchedule[sl.TherapistID] = true
		if rawByTD[sl.TherapistID] == nil {
			rawByTD[sl.TherapistID] = map[int][]store.WorkSlot{}
		}
		rawByTD[sl.TherapistID][sl.Weekday] = append(rawByTD[sl.TherapistID][sl.Weekday], sl)
	}
	for tid, byWD := range rawByTD {
		v.WorkByTherapistDay[tid] = map[int][]store.WorkRange{}
		for wd, sls := range byWD {
			v.WorkByTherapistDay[tid][wd] = store.MergeWorkRanges(sls)
		}
	}

	// Abwesenheiten (Urlaub, Krankheit, Fortbildung, Sonstiges) + ganztägige Sperrzeiten sammeln.
	v.AbsentByDay = map[string]map[int64]string{}
	addAbsent := func(dayYMD string, therapistID int64, reason string) {
		if therapistID <= 0 || reason == "" {
			return
		}
		if v.AbsentByDay[dayYMD] == nil {
			v.AbsentByDay[dayYMD] = map[int64]string{}
		}
		if v.AbsentByDay[dayYMD][therapistID] == "" {
			v.AbsentByDay[dayYMD][therapistID] = reason
		}
	}
	seenYears := map[int]bool{}
	for d := v.From; d.Before(v.To); d = d.AddDate(0, 0, 1) {
		seenYears[d.Year()] = true
	}
	for yr := range seenYears {
		absences, err := s.st.TherapistAbsences(ctx, 0, yr)
		if err != nil {
			return nil, err
		}
		for _, ab := range absences {
			label := absenceLabel(ab.Kind)
			for d := v.From; d.Before(v.To); d = d.AddDate(0, 0, 1) {
				ymd := d.Format("2006-01-02")
				if ab.DateFrom <= ymd && ymd <= ab.DateTo {
					addAbsent(ymd, ab.TherapistID, label)
				}
			}
		}
	}
	for _, b := range blocks {
		if b.AllDay && b.TherapistID > 0 {
			reason := strings.TrimSpace(b.Title)
			if reason == "" {
				reason = "Sperrzeit"
			}
			for d := v.From; d.Before(v.To); d = d.AddDate(0, 0, 1) {
				dayStart := startOfDay(d)
				if !b.Start.After(dayStart.AddDate(0, 0, 1)) && b.End().After(dayStart) {
					addAbsent(d.Format("2006-01-02"), b.TherapistID, reason)
				}
			}
		}
	}
	// Teilzeit / freie Wochentage aus den hinterlegten Arbeitszeiten ebenfalls als „Frei“ markieren.
	for tid := range v.HasWorkSchedule {
		for d := v.From; d.Before(v.To); d = d.AddDate(0, 0, 1) {
			wd := isoWeekday(d)
			if len(v.WorkByTherapistDay[tid][wd]) == 0 {
				addAbsent(d.Format("2006-01-02"), tid, "Frei")
			}
		}
	}

	if v.View == "woche" {
		v.buildWeek()
	} else {
		v.buildDay(all, timed, p)
		v.buildBands(allDay)
	}
	v.markAbsences(all)
	// Editor: ausgewählter Termin samt Konflikten
	if p.Selected > 0 {
		if a, err := s.st.Appointment(ctx, p.Selected); err == nil {
			v.Selected = &a
			v.SelectedPrescriptions, err = s.st.Prescriptions(ctx, a.PatientID)
			if err != nil {
				return nil, err
			}
			conflicts, err := s.appointmentConflicts(ctx, a)
			if err != nil {
				return nil, err
			}
			v.Conflicts = conflicts
		}
	}
	// Letzten Befund je Patient laden, damit Therapeuten aus dem Kalender direkt
	// in den aktuellen Befund springen können. Die Empfangsrolle sieht keine Befunde.
	v.LatestBefund = map[int64]store.Befund{}
	if !v.IsReception {
		var pids []int64
		for _, a := range v.Appts {
			if a.Kind == "termin" && a.PatientID > 0 {
				pids = append(pids, a.PatientID)
			}
		}
		if v.Selected != nil && v.Selected.PatientID > 0 {
			pids = append(pids, v.Selected.PatientID)
		}
		if len(pids) > 0 {
			latest, err := s.st.LatestBefundByPatients(ctx, pids)
			if err != nil {
				return nil, err
			}
			v.LatestBefund = latest
		}
	}
	// Überschneidungen sichtbar machen (rote Umrandung), nicht nur beim Speichern.
	v.markConflicts()

	// Vorbelegung für „+ Termin“: der aufgerufene Tag, in der Wochenansicht der
	// Tag aus der Adresse (sonst der Wochenanfang).
	v.QuickDay = v.Day
	if v.View == "woche" && !p.RawDay.IsZero() && !p.RawDay.Before(v.From) && p.RawDay.Before(v.To) {
		v.QuickDay = p.RawDay
	}

	// Navigation und Vorlagen
	step := 1
	if v.View == "woche" {
		step = 7
		endOffset := 4
		if v.ShowWeekend {
			endOffset = 6
		}
		v.WeekLabel = v.Day.Format("02.01.") + " – " + v.Day.AddDate(0, 0, endOffset).Format("02.01.2006")
		v.WeekEnd = dayLabel(v.Day.AddDate(0, 0, endOffset))
	}
	v.PrevDay = v.Day.AddDate(0, 0, -step).Format("2006-01-02")
	v.NextDay = v.Day.AddDate(0, 0, step).Format("2006-01-02")
	patients, err := s.st.Patients(ctx, "", false)
	if err != nil {
		return nil, err
	}
	v.Patients = patients
	v.AF = s.apptForm(therapists)
	v.AF.Lang = requestLanguage(r)
	return v, nil
}

// blockAsAppointment macht eine Sperrzeit für die gemeinsame Kalenderdarstellung
// verwendbar (kein Patient, eigener Titel).
func blockAsAppointment(b store.CalendarBlock) store.Appointment {
	return store.Appointment{
		ID: b.ID, Kind: "block", TherapistID: b.TherapistID, TherapistName: b.TherapistName,
		Start: b.Start, Duration: b.Duration, AllDay: b.AllDay, Title: b.Title, Note: b.Note,
	}
}

func effectiveLocation(loc, fallback string) string {
	if strings.TrimSpace(loc) == "" {
		return fallback
	}
	return loc
}

// buildDay verteilt die Termine auf Behandler-Spalten und berechnet die Lanes.
func (v *calView) buildDay(all, filtered []store.Appointment, p calParams) {
	// Zeitraum an die Termine anpassen, damit nichts abgeschnitten wird.
	for _, a := range all {
		if a.AllDay {
			continue // steht als Band oben, nicht im Zeitraster
		}
		if m := a.Start.Hour()*60 + a.Start.Minute(); m < v.StartMin {
			v.StartMin = m
		}
		if m := a.End().Hour()*60 + a.End().Minute(); m > v.EndMin {
			v.EndMin = m
		}
	}
	v.StartMin = max(0, v.StartMin/5*5)
	v.EndMin = min(24*60, (v.EndMin+4)/5*5)
	v.HeaderH = calHeader // wird in buildBands um die Bänder erhöht
	v.Height = v.HeaderH + float64(v.EndMin-v.StartMin)*calPxPerMin + calBottom

	// Spalten: alle aktiven Behandler plus Behandler, die an diesem Tag Termine haben.
	// Anwesende/aktive Behandler stehen zuerst, abwesende danach (ausgegraut).
	type col struct {
		id          int64
		name        string
		absent      bool
		absentLabel string
	}
	dayAbsent := v.AbsentByDay[v.Day.Format("2006-01-02")]
	cols := []col{{id: 0, name: "Ohne Behandler"}}
	seen := map[int64]bool{}
	for _, t := range v.Therapists {
		if t.Active {
			lbl := dayAbsent[t.ID]
			cols = append(cols, col{id: t.ID, name: t.Name, absent: lbl != "", absentLabel: lbl})
			seen[t.ID] = true
		}
	}
	for _, a := range all {
		if a.TherapistID > 0 && !seen[a.TherapistID] {
			lbl := dayAbsent[a.TherapistID]
			cols = append(cols, col{id: a.TherapistID, name: a.TherapistName, absent: lbl != "", absentLabel: lbl})
			seen[a.TherapistID] = true
		}
	}
	// Ohne-Behandler-Spalte nur zeigen, wenn es solche Termine gibt.
	hasUnassigned := false
	for _, a := range all {
		if a.TherapistID == 0 {
			hasUnassigned = true
		}
	}
	if !hasUnassigned && len(cols) > 1 {
		cols = cols[1:]
	}
	if p.Therapist > 0 {
		var only []col
		for _, c := range cols {
			if c.id == p.Therapist {
				only = append(only, c)
			}
		}
		if len(only) > 0 {
			cols = only
		}
	}
	if len(cols) == 0 {
		cols = []col{{id: 0, name: "Termine"}}
	}
	sort.SliceStable(cols, func(i, j int) bool {
		if cols[i].absent != cols[j].absent {
			return !cols[i].absent
		}
		return false
	})

	usable := v.Width - calGutter - 4
	colW := usable / float64(len(cols))
	v.Columns = make([]calColumn, len(cols))
	for i, c := range cols {
		var off []store.WorkRange
		if !c.absent && v.HasWorkSchedule[c.id] {
			off = computeOffHours(v.StartMin, v.EndMin, v.WorkByTherapistDay[c.id][isoWeekday(v.Day)])
		}
		v.Columns[i] = calColumn{
			TherapistID: c.id,
			Name:        c.name,
			X:           calGutter + float64(i)*colW,
			W:           colW,
			Absent:      c.absent,
			AbsentLabel: c.absentLabel,
			OffHours:    off,
		}
	}
	idx := map[int64]int{}
	for i, c := range v.Columns {
		idx[c.TherapistID] = i
	}
	byCol := map[int][]store.Appointment{}
	for _, a := range filtered {
		i, ok := idx[a.TherapistID]
		if !ok {
			i = 0
		}
		byCol[i] = append(byCol[i], a)
	}
	for i := range v.Columns {
		blocks := v.layoutColumn(byCol[i], v.Columns[i].X, v.Columns[i].W)
		v.Columns[i].Blocks = blocks
		v.Columns[i].Count = len(blocks)
	}
}

// layoutColumn ordnet die Blöcke einer Spalte und verteilt Überschneidungen auf Lanes.
func (v *calView) layoutColumn(as []store.Appointment, x, w float64) []calBlock {
	sort.SliceStable(as, func(i, j int) bool { return as[i].Start.Before(as[j].Start) })
	blocks := make([]calBlock, 0, len(as))
	for _, a := range as {
		startMin := a.Start.Hour()*60 + a.Start.Minute()
		dur := max(a.Duration, 5)
		y := v.HeaderH + float64(startMin-v.StartMin)*calPxPerMin
		h := float64(dur) * calPxPerMin
		blocks = append(blocks, calBlock{A: a, X: x + 2, Y: y, W: w - 4, H: max(h, 10)})
	}
	// Lanes: für jeden Block zählen, wie viele ihn zeitlich überlappen.
	for i := range blocks {
		lane := 0
		for j := range blocks {
			if i == j {
				continue
			}
			if blocksOverlap(blocks[i], blocks[j]) && blocks[j].A.Start.Before(blocks[i].A.Start) {
				lane++
			}
		}
		blocks[i].Lane = lane
	}
	// Lanes-Anzahl je Überlappungsgruppe (zusammenhängend).
	groupStart := 0
	for i := 0; i <= len(blocks); i++ {
		if i == 0 || i == len(blocks) || !blocksOverlap(blocks[i-1], blocks[i]) {
			n := 1
			for k := groupStart; k < i; k++ {
				n = max(n, blocks[k].Lane+1)
			}
			for k := groupStart; k < i; k++ {
				blocks[k].Lanes = n
			}
			groupStart = i
		}
	}
	for i := range blocks {
		if blocks[i].Lanes < 1 {
			blocks[i].Lanes = 1
		}
		lw := blocks[i].W / float64(blocks[i].Lanes)
		blocks[i].W = lw - 2
		blocks[i].X += float64(blocks[i].Lane) * lw
	}
	return blocks
}

func blocksOverlap(a, b calBlock) bool {
	return a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

// buildWeek füllt die Tage der Wochenansicht (standardmäßig Mo–Fr; Sa/So werden
// per we=1 oder automatisch eingeblendet, sobald ein Termin aufs Wochenende fällt).
func (v *calView) buildWeek() {
	sat := v.Day.AddDate(0, 0, 5)
	sunEnd := v.Day.AddDate(0, 0, 7)
	showWE := v.Filter.Weekend
	if !showWE {
		for _, a := range v.Appts {
			if a.AllDay {
				if !a.Start.After(sunEnd) && a.End().After(sat) {
					showWE = true
					break
				}
			} else if !a.Start.Before(sat) && a.Start.Before(sunEnd) {
				showWE = true
				break
			}
		}
	}
	v.ShowWeekend = showWE
	days := 5
	if showWE {
		days = 7
	}
	wd := [...]string{"So", "Mo", "Di", "Mi", "Do", "Fr", "Sa"}
	today := startOfDay(time.Now())
	for i := range days {
		d := v.Day.AddDate(0, 0, i)
		cd := calDay{
			Day:        d,
			Label:      dayLabel(d),
			ShortLabel: wd[d.Weekday()] + ", " + d.Format("02.01."),
			Today:      startOfDay(d).Equal(today),
		}
		for _, a := range v.Appts {
			if a.AllDay {
				if !a.Start.After(startOfDay(d).AddDate(0, 0, 1)) && a.End().After(startOfDay(d)) {
					cd.AllDay = append(cd.AllDay, a)
				}
				continue
			}
			if startOfDay(a.Start).Equal(d) {
				cd.Appts = append(cd.Appts, a)
			}
		}
		v.Days = append(v.Days, cd)
	}
}

// bandH ist die Höhe einer Ganztags-Zeile im Kopf des Tagesplans.
const bandH = 20.0

// buildBands legt ganztägige Einträge als Bänder über das Zeitraster und schiebt
// das Raster entsprechend nach unten.
func (v *calView) buildBands(allDay []store.Appointment) {
	sort.SliceStable(allDay, func(i, j int) bool {
		if allDay[i].Start.Equal(allDay[j].Start) {
			return allDay[i].Title < allDay[j].Title
		}
		return allDay[i].Start.Before(allDay[j].Start)
	})
	x := calGutter + 2
	w := v.Width - calGutter - 6
	for i, a := range allDay {
		v.AllDay = append(v.AllDay, calBand{
			A: a, X: x, Y: calHeader + float64(i)*bandH, W: w, H: bandH - 3,
		})
	}
	v.HeaderH = calHeader + float64(len(allDay))*bandH
	v.Height = v.HeaderH + float64(v.EndMin-v.StartMin)*calPxPerMin + calBottom
}

// noteAsAppointment macht eine Notiz für die gemeinsame Kalenderdarstellung nutzbar.
func noteAsAppointment(n store.CalendarNote) store.Appointment {
	return store.Appointment{
		ID: n.ID, Kind: "notiz", TherapistID: n.TherapistID, TherapistName: n.TherapistName,
		Start: n.Start, Duration: n.Duration, AllDay: n.AllDay, Title: n.Title, Note: n.Note,
	}
}

// markConflicts kennzeichnet Blöcke, die sich im selben Behandler überschneiden,
// sowie die Konflikte des gerade geöffneten Termins.
// markAbsences markiert Patiententermine, die auf eine Abwesenheit oder Sperrzeit fallen
// (Notizen und Sperrzeiten selbst bleiben normal).
func (v *calView) markAbsences(all []store.Appointment) {
	v.AbsentApptIDs = map[int64]string{}
	timedBlocks := map[int64][]store.Appointment{}
	for _, b := range all {
		if b.Kind == "block" && !b.AllDay && b.TherapistID > 0 {
			timedBlocks[b.TherapistID] = append(timedBlocks[b.TherapistID], b)
		}
	}
	reasonFor := func(a store.Appointment) string {
		if a.Kind != "termin" || a.Cancelled {
			return ""
		}
		ymd := a.Start.Format("2006-01-02")
		if a.TherapistID > 0 {
			if r := v.AbsentByDay[ymd][a.TherapistID]; r != "" {
				return r
			}
			if !a.AllDay {
				for _, tb := range timedBlocks[a.TherapistID] {
					if a.Start.Before(tb.End()) && tb.Start.Before(a.End()) {
						lbl := strings.TrimSpace(tb.Title)
						if lbl == "" {
							lbl = "Sperrzeit"
						}
						return lbl
					}
				}
			}
		}
		return ""
	}
	added := map[int64]bool{}
	remember := func(a store.Appointment, reason string) {
		if reason == "" || added[a.ID] {
			return
		}
		added[a.ID] = true
		v.AbsentApptIDs[a.ID] = reason
		tStr := "ganztägig"
		if !a.AllDay {
			tStr = a.Start.Format("15:04")
		}
		v.AbsentReminders = append(v.AbsentReminders, calAbsentReminder{
			ID:            a.ID,
			DayYMD:        a.Start.Format("2006-01-02"),
			Time:          tStr,
			PatientName:   a.PatientName,
			TherapistName: a.TherapistName,
			Reason:        reason,
		})
	}
	for _, a := range v.Appts {
		if r := reasonFor(a); r != "" {
			remember(a, r)
		}
	}
	for ci := range v.Columns {
		for bi := range v.Columns[ci].Blocks {
			blk := &v.Columns[ci].Blocks[bi]
			if r := v.AbsentApptIDs[blk.A.ID]; r != "" {
				blk.Absent = true
				blk.AbsentLabel = r
			}
		}
	}
	sort.SliceStable(v.AbsentReminders, func(i, j int) bool {
		if v.AbsentReminders[i].DayYMD != v.AbsentReminders[j].DayYMD {
			return v.AbsentReminders[i].DayYMD < v.AbsentReminders[j].DayYMD
		}
		return v.AbsentReminders[i].Time < v.AbsentReminders[j].Time
	})
}

func isoWeekday(t time.Time) int {
	w := int(t.Weekday())
	if w == 0 {
		return 7
	}
	return w
}

func computeOffHours(startMin, endMin int, work []store.WorkRange) []store.WorkRange {
	if endMin <= startMin {
		return nil
	}
	var out []store.WorkRange
	cursor := startMin
	for _, wr := range work {
		s := max(wr.StartMin, startMin)
		e := min(wr.EndMin, endMin)
		if e <= s {
			continue
		}
		if s > cursor {
			out = append(out, store.WorkRange{StartMin: cursor, EndMin: s})
		}
		if e > cursor {
			cursor = e
		}
	}
	if cursor < endMin {
		out = append(out, store.WorkRange{StartMin: cursor, EndMin: endMin})
	}
	return out
}

func absenceLabel(kind string) string {
	switch kind {
	case "vacation":
		return "Urlaub"
	case "sick":
		return "Krank"
	case "training":
		return "Fortbildung"
	default:
		return "Abwesend"
	}
}

func (v *calView) markConflicts() {
	for i := range v.Columns {
		bs := v.Columns[i].Blocks
		for j := range bs {
			for k := range bs {
				if j == k || bs[j].A.Cancelled || bs[k].A.Cancelled {
					continue
				}
				if blocksOverlap(bs[j], bs[k]) {
					v.Columns[i].Blocks[j].Conflict = true
				}
			}
			if v.Selected != nil && bs[j].A.ID != v.Selected.ID && !bs[j].A.Cancelled &&
				overlaps(bs[j].A, *v.Selected) &&
				(bs[j].A.TherapistID == v.Selected.TherapistID || bs[j].A.PatientID == v.Selected.PatientID) {
				v.Columns[i].Blocks[j].Conflict = true
			}
		}
	}
}

// ---------- Konflikte ----------

// appointmentConflicts prüft einen Termin gegen alle anderen am selben Tag:
// Überschneidung im selben Behandler und Doppelbelegung eines Patienten.
func (s *Server) appointmentConflicts(ctx context.Context, a store.Appointment) ([]string, error) {
	// Fenster über alle Tage, die der Termin berührt (wichtig für ganztägige
	// Einträge über mehrere Tage).
	day := startOfDay(a.Start)
	end := day.AddDate(0, 0, 1)
	if last := startOfDay(a.End().Add(-time.Minute)); last.After(day) {
		end = last.AddDate(0, 0, 1)
	}
	as, err := s.st.AppointmentsBetween(ctx, day, end, 0)
	if err != nil {
		return nil, err
	}
	var out []string
	seen := map[string]bool{}
	add := func(msg string) {
		if !seen[msg] {
			seen[msg] = true
			out = append(out, msg)
		}
	}
	for _, b := range as {
		if b.ID == a.ID || b.Cancelled || a.Cancelled {
			continue
		}
		if !overlaps(a, b) {
			continue
		}
		if a.TherapistID > 0 && a.TherapistID == b.TherapistID {
			add(fmt.Sprintf("Überschneidung mit %s, %s (%s)", b.PatientName,
				spanLabel(b.Start, b.Duration, b.AllDay), b.Title))
		}
		if a.PatientID == b.PatientID {
			add(fmt.Sprintf("%s hat zur gleichen Zeit schon einen Termin: %s%s",
				b.PatientName, spanLabel(b.Start, b.Duration, b.AllDay), withTherapist(b.TherapistName)))
		}
	}
	// Sperrzeiten (Pause, Urlaub …) belegen die Spalte ebenfalls.
	blocks, err := s.st.CalendarBlocksBetween(ctx, day, end)
	if err != nil {
		return nil, err
	}
	for _, b := range blocks {
		if a.Kind == "block" || a.Cancelled {
			continue
		}
		if a.TherapistID > 0 && a.TherapistID == b.TherapistID &&
			a.Start.Before(b.End()) && b.Start.Before(a.End()) {
			add(fmt.Sprintf("Sperrzeit: %s, %s", b.Title, spanLabel(b.Start, b.Duration, b.AllDay)))
		}
	}
	return out, nil
}

func overlaps(a, b store.Appointment) bool {
	return a.Start.Before(b.End()) && b.Start.Before(a.End())
}

func hmOf(t time.Time) string { return t.Local().Format("15:04") }

func withTherapist(name string) string {
	if name == "" {
		return ""
	}
	return " bei " + name
}

// ---------- Handler ----------

func (s *Server) calendarPage(w http.ResponseWriter, r *http.Request) {
	p := calParamsFrom(r)
	v, err := s.buildCalendar(r.Context(), r, p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "calendar", http.StatusOK, map[string]any{
		"Cal": v, "BlockForm": s.blockForm(v.Therapists, p.Day),
		"NoteForm": s.noteForm(v.Therapists, p.Day),
		"Error":    r.URL.Query().Get("fehler"), "Saved": r.URL.Query().Get("gespeichert") == "1",
	})
}

// moveAppointment verschiebt einen Termin oder ändert seine Dauer. Derselbe Endpunkt
// bedient das Ziehen im Kalender (JSON) und die Formular-Knöpfe ohne JavaScript
// (Weiterleitung zurück in den Kalender).
func (s *Server) moveAppointment(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	a, err := s.st.Appointment(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if a.PatientID > 0 && !s.requirePatientAccess(w, r, a.PatientID) {
		return
	}
	back := func(msg string) {
		if msg == "" {
			redirect(w, r, "/kalender?tag=%s&termin=%d&gespeichert=1", startOfDay(a.Start).Format("2006-01-02"), id)
			return
		}
		redirect(w, r, "/kalender?tag=%s&termin=%d&fehler=%s", startOfDay(a.Start).Format("2006-01-02"), id, urlPathEscape(msg))
	}
	// Schnellknöpfe (ohne JavaScript): Verschiebung oder Daueränderung als Delta.
	if a.AllDay {
		// Ganztägige Termine werden tageweise geschoben und bleiben auf Mitternacht.
		day := startOfDay(a.Start)
		switch d, err := strconv.Atoi(formText(r, "delta_min")); {
		case err == nil && d != 0:
			step := d / store.MinutesPerDay
			if step == 0 {
				step = 1
			}
			day = day.AddDate(0, 0, step)
		case formText(r, "delta_days") != "":
			if n, err := strconv.Atoi(formText(r, "delta_days")); err == nil && n != 0 {
				day = day.AddDate(0, 0, n)
			}
		case formText(r, "date") != "":
			parsed, err := time.ParseInLocation("2006-01-02", formText(r, "date"), time.Local)
			if err != nil {
				if wantsJSON(r) {
					writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Datum ungültig"})
					return
				}
				back("Datum ist ungültig.")
				return
			}
			day = parsed
		}
		a.Start = day
		if n, err := strconv.Atoi(formText(r, "delta_days_dur")); err == nil && n != 0 {
			a.Duration = max(store.MinutesPerDay, a.Duration+n*store.MinutesPerDay)
		}
	} else {
		if d, err := strconv.Atoi(formText(r, "delta_min")); err == nil && d != 0 {
			a.Start = a.Start.Add(time.Duration(d) * time.Minute)
		} else {
			start, err := time.ParseInLocation("2006-01-02 15:04", formText(r, "date")+" "+formText(r, "time"), time.Local)
			if err != nil {
				if wantsJSON(r) {
					writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "Datum oder Uhrzeit ungültig"})
					return
				}
				back("Datum oder Uhrzeit ist ungültig.")
				return
			}
			a.Start = start
		}
		if d, err := strconv.Atoi(formText(r, "delta_dur")); err == nil && d != 0 {
			a.Duration = max(5, min(480, a.Duration+d))
		} else if dur, err := strconv.Atoi(formText(r, "duration")); err == nil && dur >= 5 && dur <= 480 {
			a.Duration = dur
		}
	}
	if formText(r, "therapist") != "" {
		if tid, ok := formID(r, "therapist"); ok {
			a.TherapistID = tid
		} else {
			a.TherapistID = 0
		}
	}
	if formText(r, "prescription_selection_present") == "1" {
		id, err := strconv.ParseInt(formText(r, "prescription"), 10, 64)
		if err != nil || id < 0 {
			back("Ungültige Verordnung.")
			return
		}
		a.PrescriptionID = id
	}
	if units, err := strconv.Atoi(formText(r, "treatment_units")); err == nil && units > 0 {
		a.TreatmentUnits = min(units, 20)
	}
	if formText(r, "measure_selection_present") == "1" {
		a.MeasureIDs = nil
		a.Measures = nil
		for _, raw := range r.Form["measures"] {
			measureID, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || measureID < 1 {
				back("Ungültige Maßnahme.")
				return
			}
			mUnits := max(1, a.TreatmentUnits)
			if rawUnits := formText(r, "measure_units_"+raw); rawUnits != "" {
				u, err := strconv.Atoi(rawUnits)
				if err != nil || u < 1 || u > 20 {
					back("Einheiten je Maßnahme müssen zwischen 1 und 20 liegen.")
					return
				}
				mUnits = u
			}
			a.MeasureIDs = append(a.MeasureIDs, measureID)
			a.Measures = append(a.Measures, store.AppointmentMeasure{MeasureID: measureID, Units: mUnits})
		}
	}
	if formText(r, "payer") != "" {
		a.Payer = formText(r, "payer")
	}
	conflicts, err := s.appointmentConflicts(r.Context(), a)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if len(conflicts) > 0 && r.FormValue("bestaetigt") != "1" {
		if wantsJSON(r) {
			writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "conflicts": conflicts})
			return
		}
		back("Überschneidung: " + strings.Join(conflicts, "; ") + " – zum Übernehmen erneut mit Bestätigung speichern.")
		return
	}
	if err := s.st.UpdateAppointment(r.Context(), a); err != nil {
		s.fail(w, r, err)
		return
	}
	if wantsJSON(r) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tag": startOfDay(a.Start).Format("2006-01-02")})
		return
	}
	back("")
}

// wantsJSON: das Kalender-Skript fragt mit Accept: application/json an.
func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// printCalendar druckt den Tagesplan (pro Behandler oder für die ganze Praxis).
func (s *Server) printCalendar(w http.ResponseWriter, r *http.Request) {
	p := calParamsFrom(r)
	v, err := s.buildCalendar(r.Context(), r, p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Druck: immer der Tagesplan, auch wenn die Woche gewählt war.
	if v.View == "woche" {
		p.View = "tag"
		v, err = s.buildCalendar(r.Context(), r, p)
		if err != nil {
			s.fail(w, r, err)
			return
		}
	}
	s.render(w, r, "calendar_print", http.StatusOK, map[string]any{
		"Cal": v, "Address": s.address(), "Today": time.Now(),
	})
}

// ---------- SVG ----------

// calendarSVG zeichnet den Tagesplan als SVG. Koordinaten sind fest in einer
// viewBox; CSS skaliert das Bild auf die Seitenbreite. Links öffnen den Editor.
func calendarSVG(v *calView) template.HTML {
	if v == nil || v.View != "tag" {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="cal-svg" viewBox="0 0 %.0f %.0f" role="img" aria-label="Tagesplan" data-cal-day="%s" data-cal-grid="%d" data-cal-startmin="%d" data-cal-pxmin="%.2f" data-cal-gutter="%.0f" data-cal-header="%.0f" data-cal-width="%.0f" data-cal-therapists="%s">`,
		v.Width, v.Height, v.Day.Format("2006-01-02"), v.Grid, v.StartMin, calPxPerMin, calGutter, v.HeaderH, v.Width, therapistIDs(v))

	// Nicht-Arbeitszeiten zuerst hinter das Raster zeichnen (Arbeitszeit bleibt hell).
	for _, c := range v.Columns {
		if c.Absent {
			fmt.Fprintf(&b, `<rect class="cal-col-absent-bg" x="%.1f" y="%.0f" width="%.1f" height="%.0f"/>`,
				c.X, v.HeaderH, c.W, v.Height-v.HeaderH-calBottom)
			continue
		}
		for _, off := range c.OffHours {
			y1 := v.HeaderH + float64(off.StartMin-v.StartMin)*calPxPerMin
			y2 := v.HeaderH + float64(off.EndMin-v.StartMin)*calPxPerMin
			if y2 > y1 {
				fmt.Fprintf(&b, `<rect class="cal-offhours" x="%.1f" y="%.1f" width="%.1f" height="%.1f"/>`,
					c.X, y1, c.W, y2-y1)
			}
		}
	}

	// Zeitachse: Linien im eingestellten Raster, Beschriftung im 20-Minuten-Takt.
	for m := v.StartMin; m <= v.EndMin; m += v.Grid {
		y := v.HeaderH + float64(m-v.StartMin)*calPxPerMin
		hour := m%60 == 0
		cls := "cal-line"
		if hour {
			cls = "cal-line cal-hour"
		}
		fmt.Fprintf(&b, `<line class="%s" x1="%.0f" y1="%.1f" x2="%.0f" y2="%.1f"/>`, cls, calGutter, y, v.Width, y)
		if m%20 == 0 {
			tcls := "cal-time"
			if hour {
				tcls = "cal-time cal-time-hour"
			}
			fmt.Fprintf(&b, `<text class="%s" x="%.0f" y="%.1f" text-anchor="end">%02d:%02d</text>`, tcls, calGutter-6, y+4, m/60, m%60)
		}
	}
	// Spaltenköpfe und Trennlinien
	for _, c := range v.Columns {
		if c.Absent {
			fmt.Fprintf(&b, `<text class="cal-colhead cal-colhead-absent" x="%.1f" y="%.0f" text-anchor="middle">%s</text>`,
				c.X+c.W/2, calHeader-20, html.EscapeString(c.Name))
			lbl := c.AbsentLabel
			if lbl == "" {
				lbl = "abwesend"
			}
			fmt.Fprintf(&b, `<text class="cal-colhead-sub" x="%.1f" y="%.0f" text-anchor="middle">%s</text>`,
				c.X+c.W/2, calHeader-8, html.EscapeString(lbl))
		} else {
			fmt.Fprintf(&b, `<text class="cal-colhead" x="%.1f" y="%.0f" text-anchor="middle">%s</text>`,
				c.X+c.W/2, calHeader-14, html.EscapeString(c.Name))
		}
		fmt.Fprintf(&b, `<line class="cal-colsep" x1="%.1f" y1="%.0f" x2="%.1f" y2="%.0f"/>`, c.X, v.HeaderH, c.X, v.Height-calBottom)
	}
	fmt.Fprintf(&b, `<line class="cal-colsep" x1="%.0f" y1="%.0f" x2="%.0f" y2="%.0f"/>`, v.Width-2, v.HeaderH, v.Width-2, v.Height-calBottom)

	// Jetzt-Linie mit Punkt und Uhrzeit-Badge
	if now := time.Now(); startOfDay(now).Equal(v.Day) {
		m := now.Hour()*60 + now.Minute()
		if m >= v.StartMin && m <= v.EndMin {
			y := v.HeaderH + float64(m-v.StartMin)*calPxPerMin
			fmt.Fprintf(&b, `<g class="cal-now-group" data-now-y="%.1f">`, y)
			fmt.Fprintf(&b, `<line class="cal-now" x1="%.0f" y1="%.1f" x2="%.0f" y2="%.1f"/>`, calGutter, y, v.Width, y)
			fmt.Fprintf(&b, `<circle class="cal-now-dot" cx="%.0f" cy="%.1f" r="4"/>`, calGutter, y)
			fmt.Fprintf(&b, `<rect class="cal-now-pill" x="6" y="%.1f" width="%.0f" height="18" rx="9"/>`, y-9, calGutter-12)
			fmt.Fprintf(&b, `<text class="cal-now-text" x="%.0f" y="%.1f" text-anchor="middle">%02d:%02d</text>`, 6+(calGutter-12)/2, y+3.5, now.Hour(), now.Minute())
			b.WriteString(`</g>`)
		}
	}

	// Ganztägige Bänder (Urlaub, Reha, Notizen …)
	for _, bd := range v.AllDay {
		a := bd.A
		cls := "cal-band"
		switch a.Kind {
		case "block":
			cls += " cal-band-blocked"
		case "notiz":
			cls += " cal-band-note"
		}
		if a.Cancelled {
			cls += " cal-cancelled"
		}
		href := fmt.Sprintf("/kalender?tag=%s&amp;ansicht=tag&amp;termin=%d", v.Day.Format("2006-01-02"), a.ID)
		switch a.Kind {
		case "block":
			href = fmt.Sprintf("/block/%d", a.ID)
		case "notiz":
			href = fmt.Sprintf("/notiz/%d", a.ID)
		}
		label := a.Title
		if a.Kind == "termin" && a.PatientName != "" {
			label = a.PatientName + " · " + a.Title
		}
		if a.Kind == "block" && a.TherapistName != "" {
			label += " · " + a.TherapistName
		}
		if a.Kind == "notiz" && a.TherapistName != "" {
			label += " · " + a.TherapistName
		}
		if d := allDaySpanLabel(a); d != "" {
			label += " · " + d
		}
		fmt.Fprintf(&b, `<a class="cal-link" href="%s" data-kind="%s" data-appt="%d" data-tag="%s" data-who="%s" data-allday="1">`,
			href, a.Kind, a.ID, v.Day.Format("2006-01-02"), html.EscapeString(a.TherapistName))
		fmt.Fprintf(&b, `<g class="%s">`, cls)
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="4"/>`, bd.X, bd.Y, bd.W, bd.H)
		fmt.Fprintf(&b, `<text class="cal-bandtext" x="%.1f" y="%.1f">%s</text>`,
			bd.X+6, bd.Y+bd.H-4, html.EscapeString(label))
		b.WriteString(`</g></a>`)
	}

	// Blöcke
	for _, c := range v.Columns {
		for _, blk := range c.Blocks {
			a := blk.A
			isBlock := a.Kind == "block"
			cls := "cal-block"
			if isBlock {
				cls += " cal-blocked"
			}
			if a.Cancelled {
				cls += " cal-cancelled"
			}
			if blk.Conflict {
				cls += " cal-conflict"
			}
			if blk.Absent {
				cls += " cal-absent-appt"
			}
			if blk.Lanes > 1 {
				cls += " cal-split"
			}
			href := fmt.Sprintf("/block/%d", a.ID)
			if a.Kind == "notiz" {
				href = fmt.Sprintf("/notiz/%d", a.ID)
			} else if !isBlock {
				href = fmt.Sprintf("/kalender?tag=%s&amp;ansicht=tag&amp;termin=%d", v.Day.Format("2006-01-02"), a.ID)
				if v.Filter.Therapist > 0 {
					href += "&behandler=" + strconv.FormatInt(v.Filter.Therapist, 10)
				}
			}
			befundAttr := ""
			var latestBefund store.Befund
			if a.Kind == "termin" && !v.IsReception {
				if lb, ok := v.LatestBefund[a.PatientID]; ok && lb.ID > 0 {
					latestBefund = lb
					befundAttr = fmt.Sprintf(` data-befund="%d"`, lb.ID)
				}
			}
			fmt.Fprintf(&b, `<a class="cal-link" href="%s" data-kind="%s" data-appt="%d" data-patient="%d"%s data-tag="%s" data-who="%s" data-startmin="%d" data-duration="%d" data-therapist="%d" data-col="%d">`,
				href, a.Kind, a.ID, a.PatientID, befundAttr, v.Day.Format("2006-01-02"), html.EscapeString(c.Name),
				a.Start.Hour()*60+a.Start.Minute(), a.Duration, a.TherapistID, c.TherapistID)
			if a.Kind == "notiz" {
				fmt.Fprintf(&b, `<title>Notiz bearbeiten: %s</title>`, html.EscapeString(a.Title))
			}
			fmt.Fprintf(&b, `<g class="%s">`, cls)
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="4"/>`, blk.X, blk.Y, blk.W, blk.H)
			// Text: Name (Nachname + Initial), Art, Behandler – je nach Höhe.
			lines := blockLines(a, blk.H)
			tx := blk.X + 5
			ty := blk.Y + 12
			for i, ln := range lines {
				lcls := "cal-btext"
				if i == 0 {
					lcls = "cal-bname"
				}
				fmt.Fprintf(&b, `<text class="%s" x="%.1f" y="%.1f">%s</text>`, lcls, tx, ty+float64(i)*11, html.EscapeString(ln))
			}
			if a.Cancelled {
				fmt.Fprintf(&b, `<line class="cal-strike" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>`,
					blk.X+2, blk.Y+2, blk.X+blk.W-2, blk.Y+blk.H-2)
			}
			b.WriteString(`</g>`)
			// Beim Überfahren leuchtet der Zeitstreifen in der linken Spalte auf.
			fmt.Fprintf(&b, `<rect class="cal-gutter-hl" x="0" y="%.1f" width="%.1f" height="%.1f" aria-hidden="true"/>`,
				blk.Y, calGutter-4, blk.H)
			b.WriteString(`</a>`)
			// Schnellzugriffe oben rechts, sichtbar beim Überfahren: Patientenakte und Löschen.
			if blk.W >= 40 && blk.H >= 20 {
				b.WriteString(`<g class="cal-actions">`)
				right := blk.X + blk.W - 10
				if a.Kind == "termin" {
					fmt.Fprintf(&b, `<a class="cal-patient" href="/patient/%d#termine" target="_blank" rel="noopener">`, a.PatientID)
					fmt.Fprintf(&b, `<title>Patientenakte von %s</title>`, html.EscapeString(a.PatientName))
					fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="7"/>`, right, blk.Y+10)
					fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle">↗</text>`, right, blk.Y+13)
					b.WriteString(`</a>`)
					right -= 17
					if latestBefund.ID > 0 && blk.W >= 74 {
						fmt.Fprintf(&b, `<a class="cal-befund" href="/befund/%d" target="_blank" rel="noopener">`, latestBefund.ID)
						fmt.Fprintf(&b, `<title>Aktueller Befund: %s</title>`, html.EscapeString(latestBefund.Title))
						fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="7"/>`, right, blk.Y+10)
						fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle">B</text>`, right, blk.Y+13)
						b.WriteString(`</a>`)
						right -= 17
					}
				}
				if blk.W >= 58 || (isBlock && blk.W >= 40) {
					fallback := fmt.Sprintf("/kalender?tag=%s&amp;termin=%d#loeschen", v.Day.Format("2006-01-02"), a.ID)
					if isBlock {
						fallback = fmt.Sprintf("/block/%d#loeschen", a.ID)
					}
					fmt.Fprintf(&b, `<a class="cal-delete" href="%s" data-kind="%s" data-appt="%d" data-tag="%s" data-who="%s">`,
						fallback, a.Kind, a.ID, v.Day.Format("2006-01-02"), html.EscapeString(c.Name))
					fmt.Fprintf(&b, `<title>%s löschen: %s, %s</title>`, blockWord(isBlock), html.EscapeString(apptName(a)), hmOf(a.Start))
					fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="7"/>`, right, blk.Y+10)
					fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle">×</text>`, right, blk.Y+14)
					b.WriteString(`</a>`)
				}
				b.WriteString(`</g>`)
			}
		}
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String()) //nolint:gosec // G203: nur aus geprüften Feldern und html.EscapeString gebaut
}

// blockLines wählt die Zeilen im Block passend zur Höhe. Die Uhrzeit steht
// nicht mehr im Block – sie leuchtet beim Überfahren in der Zeitachse auf.
func blockLines(a store.Appointment, h float64) []string {
	if a.Kind == "block" {
		lines := []string{a.Title}
		if h >= 34 {
			lines = append(lines, "Sperrzeit")
		}
		return lines
	}
	name := shortName(a.PatientName)
	if name == "" {
		name = a.Title
	}
	if name == "" {
		name = "Termin"
	}
	lines := []string{name}
	if h >= 34 && a.Title != "" && a.Title != name {
		lines = append(lines, a.Title)
	}
	if h >= 48 && a.TherapistName != "" {
		lines = append(lines, a.TherapistName)
	}
	return lines
}

// apptName ist der Patient (Termin) oder der Titel (Sperrzeit).
func apptName(a store.Appointment) string {
	if a.Kind == "block" {
		return a.Title
	}
	return a.PatientName
}

// blockWord liefert das passende Wort für Titel und Meldungen.
func blockWord(isBlock bool) string {
	if isBlock {
		return "Sperrzeit"
	}
	return "Termin"
}

// shortName kürzt "Vorname Nachname" auf "Nachname V.".
func shortName(name string) string {
	f := strings.Fields(name)
	if len(f) == 0 {
		return ""
	}
	if len(f) == 1 {
		return f[0]
	}
	last := []rune(f[len(f)-1])
	first := []rune(f[0])
	if len(first) == 0 || len(last) == 0 {
		return strings.Join(f, " ")
	}
	last[0] = unicode.ToUpper(last[0])
	return string(last) + " " + string(unicode.ToUpper(first[0])) + "."
}

// therapistIDs liefert die Spaltenzuordnung als data-Attribut (JS braucht sie beim Ziehen).
func therapistIDs(v *calView) string {
	ids := make([]string, len(v.Columns))
	for i, c := range v.Columns {
		ids[i] = strconv.FormatInt(c.TherapistID, 10)
	}
	return strings.Join(ids, ",")
}
