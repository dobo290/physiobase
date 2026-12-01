package web

import (
	"net/http"
	"strings"

	"forge.gpl-nas.de/physiobase/internal/store"
)

func (s *Server) searchAssessments(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var hits []store.BefundSearchHit
	if q != "" {
		var err error
		hits, err = s.st.SearchBefunde(r.Context(), q, 100)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for i := range hits {
			hits[i].Excerpt = truncateSearchExcerpt(hits[i].Excerpt)
		}
	}
	s.render(w, r, "assessment_search", http.StatusOK, map[string]any{"Q": q, "Hits": hits})
}

func truncateSearchExcerpt(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	const maxRunes = 220
	runes := []rune(text)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes]) + " …"
	}
	return text
}
