package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

// maxAllDayDays begrenzt ganztägige Einträge (Urlaub, Reha …) auf ein Jahr.
const maxAllDayDays = 366

var (
	errWhenDate    = errors.New("Bitte ein gültiges Von-Datum angeben.")         //nolint:staticcheck // ST1005: Meldung wird direkt angezeigt
	errWhenDateTo  = errors.New("Bitte ein gültiges Bis-Datum angeben.")         //nolint:staticcheck // ST1005
	errWhenOrder   = errors.New("Das Bis-Datum liegt vor dem Von-Datum.")        //nolint:staticcheck // ST1005
	errWhenTooLong = errors.New("Ganztägige Einträge gehen höchstens 366 Tage.") //nolint:staticcheck // ST1005
	errWhenClock   = errors.New("Datum oder Uhrzeit fehlt bzw. ist ungültig")    //nolint:staticcheck // ST1005
)

// parseWhen liest den Zeitpunkt eines Eintrags aus dem Formular. Mit dem Präfix p
// ("" im Bearbeiten-Formular, "t.appt.3." für Zeile 3 der Sammel-Eingabe).
//
//	allday=1 → date (von) und date_to (bis, inklusiv); Ergebnis: Mitternacht des
//	           ersten Tages und Tage*1440 Minuten.
//	sonst    → date + time + duration (5…480 Minuten, sonst defaultDur).
func parseWhen(r *http.Request, p string, defaultDur int) (time.Time, int, bool, error) {
	if formText(r, p+"allday") == "1" {
		from := strings.TrimSpace(formText(r, p+"date"))
		to := strings.TrimSpace(formText(r, p+"date_to"))
		if to == "" {
			to = from
		}
		start, err := time.ParseInLocation("2006-01-02", from, time.Local)
		if err != nil {
			return time.Time{}, 0, false, errWhenDate
		}
		end, err := time.ParseInLocation("2006-01-02", to, time.Local)
		if err != nil {
			return time.Time{}, 0, false, errWhenDateTo
		}
		if end.Before(start) {
			return time.Time{}, 0, false, errWhenOrder
		}
		days := int(end.Sub(start).Hours()/24) + 1
		if days < 1 || days > maxAllDayDays {
			return time.Time{}, 0, false, errWhenTooLong
		}
		return start, days * store.MinutesPerDay, true, nil
	}
	start, err := time.ParseInLocation("2006-01-02 15:04", formText(r, p+"date")+" "+formText(r, p+"time"), time.Local)
	if err != nil {
		return time.Time{}, 0, false, errWhenClock
	}
	dur, err := strconv.Atoi(formText(r, p+"duration"))
	if err != nil || dur < 5 || dur > 480 {
		dur = defaultDur
	}
	return start, dur, false, nil
}

// spanLabel beschreibt einen Eintrag kurz: „14:00–14:30“ oder – bei ganztägigen
// Einträgen – „24.12.2026“ bzw. „24.12.2026–26.12.2026“.
func spanLabel(start time.Time, duration int, allDay bool) string {
	if !allDay {
		return hmOf(start) + "–" + hmOf(start.Add(time.Duration(duration)*time.Minute))
	}
	days := max(1, duration/store.MinutesPerDay)
	last := start.AddDate(0, 0, days-1)
	if days == 1 {
		return start.Format("02.01.2006")
	}
	return start.Format("02.01.2006") + "–" + last.Format("02.01.2006")
}

// allDaySpanLabel liefert die Spanne eines ganztägigen Eintrags, aber nur wenn er
// mehr als einen Tag umfasst (für die Bänder im Kalender).
func allDaySpanLabel(a store.Appointment) string {
	if !a.AllDay {
		return ""
	}
	days := a.AllDayDays()
	if days < 2 {
		return ""
	}
	return "bis " + a.LastDay().Format("02.01.2006")
}
