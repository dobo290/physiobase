package web

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

// Sperrzeiten (Pause, Fortbildung, Urlaub …) gehören zu keinem Patienten und
// können für mehrere Behandler gleichzeitig gelten.

// parseBlock liest Datum, Uhrzeit, Dauer, Text und die ausgewählten Behandler.
func parseBlock(r *http.Request) (store.CalendarBlock, []int64, error) {
	start, dur, allDay, err := parseWhen(r, "", 30)
	if err != nil {
		return store.CalendarBlock{}, nil, err
	}
	title := formText(r, "title")
	if title == "" {
		title = "Pause"
	}
	var ids []int64
	for _, v := range r.Form["therapists"] {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return store.CalendarBlock{Start: start, Duration: dur, AllDay: allDay, Title: title, Note: formText(r, "note")}, ids, nil
}

// blockFormData füllt das Formular "Zeit blocken" auf der Kalenderseite.
type blockFormData struct {
	Title, Today, DateTo, Time, Note string
	Duration                         int
	AllDay                           bool
	Therapists                       []store.Therapist
}

func (s *Server) blockForm(therapists []store.Therapist, day time.Time) blockFormData {
	f := blockFormData{
		Title: "Pause", Today: day.Format("2006-01-02"), DateTo: day.Format("2006-01-02"),
		Time: s.rawText("appt_default_time"), Duration: 30, Note: "",
	}
	for _, t := range therapists {
		if t.Active {
			f.Therapists = append(f.Therapists, t)
		}
	}
	return f
}

func (s *Server) createBlock(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	b, ids, err := parseBlock(r)
	if err != nil {
		redirect(w, r, "/kalender?fehler=%s", urlPathEscape(err.Error()))
		return
	}
	if len(ids) == 0 {
		redirect(w, r, "/kalender?fehler=%s", urlPathEscape("Bitte mindestens einen Behandler auswählen."))
		return
	}
	group, err := s.st.CreateCalendarBlockGroup(r.Context(), b, ids)
	if err != nil {
		if errors.Is(err, store.ErrNoTherapist) {
			redirect(w, r, "/kalender?fehler=%s", urlPathEscape(err.Error()))
			return
		}
		s.fail(w, r, err)
		return
	}
	s.audit(r, "create", "block", 0, 0, "Sperrzeit angelegt: "+group)
	redirect(w, r, "/kalender?tag=%s&gespeichert=1", startOfDay(b.Start).Format("2006-01-02"))
}

// blockEditor für die Seite /block/{id}.
func (s *Server) blockEditor(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	b, err := s.st.CalendarBlock(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	group, err := s.st.CalendarBlockGroup(ctx, b.GroupUID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	selected := make(map[int64]bool, len(group))
	for _, x := range group {
		selected[x.TherapistID] = true
	}
	therapists, err := s.st.Therapists(ctx, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "block", http.StatusOK, map[string]any{
		"B": b, "Group": group, "Therapists": therapists, "Selected": selected,
		"Error": r.URL.Query().Get("fehler"), "Saved": r.URL.Query().Get("gespeichert") == "1",
	})
}

func (s *Server) saveBlock(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	old, err := s.st.CalendarBlock(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	b, ids, err := parseBlock(r)
	back := func(msg string) {
		redirect(w, r, "/block/%d?fehler=%s", id, urlPathEscape(msg))
	}
	if err != nil {
		back(err.Error())
		return
	}
	if len(ids) == 0 {
		back("Bitte mindestens einen Behandler auswählen.")
		return
	}
	if err := s.st.UpdateCalendarBlockGroup(ctx, old.GroupUID, b, ids); err != nil {
		if errors.Is(err, store.ErrNoTherapist) {
			back(err.Error())
			return
		}
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/kalender?tag=%s&gespeichert=1", startOfDay(b.Start).Format("2006-01-02"))
}

func (s *Server) deleteBlock(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	b, err := s.st.CalendarBlock(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Ganze Sperrzeit (alle Behandler) löschen.
	if r.FormValue("alle") == "1" {
		if err := s.st.DeleteCalendarBlockGroup(ctx, b.GroupUID); err != nil {
			s.fail(w, r, err)
			return
		}
		redirect(w, r, "/kalender?tag=%s&gespeichert=1", startOfDay(b.Start).Format("2006-01-02"))
		return
	}
	// Nur diesen einen Behandler entfernen.
	group, remaining, err := s.st.DeleteCalendarBlockRow(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if r.FormValue("back") == "editor" && remaining > 0 {
		if rows, err := s.st.CalendarBlockGroup(ctx, group); err == nil && len(rows) > 0 {
			redirect(w, r, "/block/%d?gespeichert=1", rows[0].ID)
			return
		}
	}
	redirect(w, r, "/kalender?tag=%s&gespeichert=1", startOfDay(b.Start).Format("2006-01-02"))
}

// moveBlock verschiebt eine Sperrzeit (alle Behandler gemeinsam). Die Spalte
// (Behandler) bleibt unverändert – gedacht für das Ziehen im Tagesplan.
func (s *Server) moveBlock(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	b, err := s.st.CalendarBlock(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	back := func(msg string) {
		if msg == "" {
			redirect(w, r, "/kalender?tag=%s&gespeichert=1", startOfDay(b.Start).Format("2006-01-02"))
			return
		}
		redirect(w, r, "/kalender?fehler=%s", urlPathEscape(msg))
	}
	if b.AllDay {
		// Ganztägige Sperrzeiten werden tageweise verschoben und bleiben
		// auf Mitternacht; Dauer = Anzahl Tage.
		days := 0
		if d, err := strconv.Atoi(formText(r, "delta_min")); err == nil && d != 0 {
			days = d / store.MinutesPerDay
			if days == 0 {
				days = 1
			}
		} else if d, err := strconv.Atoi(formText(r, "delta_days")); err == nil && d != 0 {
			days = d
		}
		if days != 0 {
			b.Start = startOfDay(b.Start).AddDate(0, 0, days)
		} else if day, err := time.ParseInLocation("2006-01-02", formText(r, "date"), time.Local); err == nil {
			b.Start = day
		}
		if err := s.st.MoveCalendarBlockGroup(ctx, b.GroupUID, b.Start, b.Duration, true); err != nil {
			s.fail(w, r, err)
			return
		}
		if wantsJSON(r) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tag": startOfDay(b.Start).Format("2006-01-02")})
			return
		}
		back("")
		return
	}
	if d, err := strconv.Atoi(formText(r, "delta_min")); err == nil && d != 0 {
		b.Start = b.Start.Add(time.Duration(d) * time.Minute)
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
		b.Start = start
	}
	if d, err := strconv.Atoi(formText(r, "delta_dur")); err == nil && d != 0 {
		b.Duration = max(5, min(480, b.Duration+d))
	} else if dur, err := strconv.Atoi(formText(r, "duration")); err == nil && dur >= 5 && dur <= 480 {
		b.Duration = dur
	}
	if err := s.st.MoveCalendarBlockGroup(ctx, b.GroupUID, b.Start, b.Duration, b.AllDay); err != nil {
		s.fail(w, r, err)
		return
	}
	if wantsJSON(r) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tag": startOfDay(b.Start).Format("2006-01-02")})
		return
	}
	back("")
}
