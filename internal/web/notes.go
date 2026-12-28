package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

// Freie Notizen im Kalender: kein Patient, keine Sperre – nur ein Merker.
// Sie erscheinen wie Termine und Sperrzeiten im Kalender und im Tagesplan.

// parseNote liest Text, Zeitpunkt und den optionalen Behandler.
func (s *Server) parseNote(r *http.Request) (store.CalendarNote, error) {
	start, dur, allDay, err := parseWhen(r, "", 30)
	if err != nil {
		return store.CalendarNote{}, err
	}
	title := formText(r, "title")
	note := formText(r, "note")
	if note == "" && title == "" {
		return store.CalendarNote{}, store.ErrNoteNoTitle
	}
	// Ohne eigenen Titel zeigt der Kalender den Notiztext an – sonst stünde dort
	// nur das Wort „Notiz“.
	if title == "" {
		title = noteTitle(note)
	}
	tid, _ := formID(r, "therapist")
	return store.CalendarNote{Start: start, Duration: dur, AllDay: allDay, Title: title, Note: note, TherapistID: tid}, nil
}

// noteTitle kürzt den Notiztext auf eine Zeile für Kalenderband und Karten.
func noteTitle(note string) string {
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(note), "\n", 2)[0])
	if line == "" {
		return "Notiz"
	}
	const max = 60
	if r := []rune(line); len(r) > max {
		return strings.TrimSpace(string(r[:max])) + " …"
	}
	return line
}

// noteFormData füllt Schnell-Anlage und Editor.
type noteFormData struct {
	Title, Today, DateTo, Time, Note string
	Duration                         int
	AllDay                           bool
	Therapists                       []store.Therapist
	TherapistID                      int64
}

func (s *Server) noteForm(therapists []store.Therapist, day time.Time) noteFormData {
	f := noteFormData{
		Title: "", Today: day.Format("2006-01-02"), DateTo: day.Format("2006-01-02"),
		Time: s.rawText("appt_default_time"), Duration: 30,
	}
	for _, t := range therapists {
		if t.Active {
			f.Therapists = append(f.Therapists, t)
		}
	}
	return f
}

func (s *Server) createNote(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	n, err := s.parseNote(r)
	if err != nil {
		redirect(w, r, "/kalender?fehler=%s", urlPathEscape(err.Error()))
		return
	}
	noteID, err := s.st.CreateNote(r.Context(), n)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.audit(r, "create", "note", noteID, 0, "Kalendernotiz angelegt")
	redirect(w, r, "/kalender?tag=%s&gespeichert=1", startOfDay(n.Start).Format("2006-01-02"))
}

// noteEditor für die Seite /notiz/{id}.
func (s *Server) noteEditor(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	n, err := s.st.Note(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	therapists, err := s.st.Therapists(ctx, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "note", http.StatusOK, map[string]any{
		"N": n, "Therapists": therapists, "GeneratedTitle": n.Title == noteTitle(n.Note) || (n.Title == "Notiz" && n.Note != ""),
		"Error": r.URL.Query().Get("fehler"), "Saved": r.URL.Query().Get("gespeichert") == "1",
	})
}

func (s *Server) saveNote(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	if _, err := s.st.Note(ctx, id); err != nil {
		s.fail(w, r, err)
		return
	}
	n, err := s.parseNote(r)
	back := func(msg string) {
		redirect(w, r, "/notiz/%d?fehler=%s", id, urlPathEscape(msg))
	}
	if err != nil {
		back(err.Error())
		return
	}
	n.ID = id
	if err := s.st.UpdateNote(ctx, n); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/kalender?tag=%s&gespeichert=1", startOfDay(n.Start).Format("2006-01-02"))
}

func (s *Server) deleteNote(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	n, err := s.st.Note(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.st.DeleteNote(ctx, id); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/kalender?tag=%s&gespeichert=1", startOfDay(n.Start).Format("2006-01-02"))
}

// moveNote verschiebt eine Notiz (Ziehen im Tagesplan, Schnellknöpfe).
func (s *Server) moveNote(w http.ResponseWriter, r *http.Request) {
	if !limitForm(w, r) {
		return
	}
	ctx := r.Context()
	id, ok := pathID(r, "id")
	if !ok {
		http.NotFound(w, r)
		return
	}
	n, err := s.st.Note(ctx, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	start, duration := n.Start, n.Duration
	if d, err := strconv.Atoi(formText(r, "delta_min")); err == nil && d != 0 {
		start = start.Add(time.Duration(d) * time.Minute)
	} else if day, err := time.ParseInLocation("2006-01-02 15:04", formText(r, "date")+" "+formText(r, "time"), time.Local); err == nil {
		start = day
	}
	if d, err := strconv.Atoi(formText(r, "delta_dur")); err == nil && d != 0 {
		duration = max(5, min(480, duration+d))
	}
	if n.AllDay {
		start = startOfDay(start)
	}
	if err := s.st.MoveNote(ctx, id, start, duration, n.AllDay); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		s.fail(w, r, err)
		return
	}
	if wantsJSON(r) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tag": startOfDay(start).Format("2006-01-02")})
		return
	}
	redirect(w, r, "/kalender?tag=%s&gespeichert=1", startOfDay(start).Format("2006-01-02"))
}
