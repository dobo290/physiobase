package web

import (
	"net/http"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

// Schnell-Anlage („+ Neu“) auf jeder Seite: ein kleiner Dialog, der Termin,
// Sperrzeit oder Notiz anlegt, ohne erst zum Patienten oder in die Terminliste
// zu wechseln. Die Auswahllisten kommen über /api/quick, damit nicht jede Seite
// alle Patienten mitschleppen muss.

type quickPatient struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type quickTherapist struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type quickDefaults struct {
	Date      string `json:"date"`
	Time      string `json:"time"`
	Duration  int    `json:"duration"`
	Type      string `json:"type"`
	Therapist int64  `json:"therapist"` // Behandler des angemeldeten Benutzers, sonst 0
}

type quickData struct {
	Patients   []quickPatient   `json:"patients"`
	Therapists []quickTherapist `json:"therapists"`
	Defaults   quickDefaults    `json:"defaults"`
}

func (s *Server) quickAPI(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var (
		ps  []store.Patient
		err error
	)
	if u, scoped := s.isPatientScopedUser(r); scoped {
		ps, _, err = s.st.PatientPageForUser(ctx, u.ID, s.currentTime().Format("2006-01-02"), "", false, 500, 0)
	} else {
		ps, err = s.st.Patients(ctx, "", false)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ths, err := s.st.Therapists(ctx, true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	data := quickData{
		Patients:   make([]quickPatient, 0, len(ps)),
		Therapists: make([]quickTherapist, 0, len(ths)),
		Defaults: quickDefaults{
			Date:     time.Now().Format("2006-01-02"),
			Time:     s.rawText("appt_default_time"),
			Duration: s.defaultDuration(),
			Type:     s.text("appt_default_type"),
		},
	}
	for _, p := range ps {
		data.Patients = append(data.Patients, quickPatient{ID: p.ID, Name: p.Name})
	}
	for _, t := range ths {
		data.Therapists = append(data.Therapists, quickTherapist{ID: t.ID, Name: t.Name})
	}
	if u, ok := currentUser(r); ok {
		data.Defaults.Therapist = u.TherapistID
	}
	writeJSON(w, http.StatusOK, data)
}
