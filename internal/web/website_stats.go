package web

import (
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"

	"forge.gpl-nas.de/physiobase/internal/store"
)

func (s *Server) websiteStatisticsPage(w http.ResponseWriter, r *http.Request) {
	stats, err := s.st.WebsiteStats(r.Context(), 14, time.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	pct := 0
	if stats.ConsentTotal > 0 {
		pct = stats.Accepted * 100 / stats.ConsentTotal
	}
	s.render(w, r, "admin_website_stats", 200, map[string]any{
		"Stats": stats, "ConsentPercent": pct, "Disabled": !s.cfg.SiteStats,
		"VisitChart": websiteBarChart(stats.Days, true, "Besucher pro Tag, letzte 14 Tage"),
		"ViewChart":  websiteBarChart(stats.Days, false, "Seitenaufrufe pro Tag, letzte 14 Tage"),
	})
}

func websiteBarChart(days []store.WebsiteDayStat, visitors bool, label string) template.HTML {
	const width, height = 560, 145
	padL, padR, padT, padB := 30, 8, 10, 22
	plotW := float64(width - padL - padR)
	plotH := float64(height - padT - padB)
	maxV := 1
	for _, d := range days {
		v := d.Views
		if visitors {
			v = d.Visitors
		}
		if v > maxV {
			maxV = v
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 %d %d" width="%d" height="%d" role="img" aria-label="%s" class="chart">`, width, height, width, height, label)
	for _, v := range []int{0, maxV / 2, maxV} {
		y := float64(padT) + plotH*(1-float64(v)/float64(maxV))
		fmt.Fprintf(&b, `<line x1="%d" y1="%.1f" x2="%d" y2="%.1f" stroke="currentColor" stroke-opacity=".18" stroke-width="1"/>`, padL, y, width-padR, y)
		fmt.Fprintf(&b, `<text x="%d" y="%.1f" text-anchor="end" font-size="9" fill="currentColor" fill-opacity=".75">%d</text>`, padL-4, y+3, v)
	}
	if len(days) > 0 {
		step := plotW / float64(len(days))
		barW := step * 0.68
		for i, d := range days {
			v := d.Views
			if visitors {
				v = d.Visitors
			}
			h := plotH * float64(v) / float64(maxV)
			x := float64(padL) + step*float64(i) + (step-barW)/2
			y := float64(padT) + plotH - h
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="currentColor" fill-opacity=".72"><title>%s: %d</title></rect>`, x, y, barW, h, shortDay(d.Day), v)
			if i == 0 || i == len(days)/2 || i == len(days)-1 {
				fmt.Fprintf(&b, `<text x="%.1f" y="%d" text-anchor="middle" font-size="9" fill="currentColor" fill-opacity=".75">%s</text>`, x+barW/2, height-4, shortDay(d.Day))
			}
		}
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String()) //nolint:gosec // G203: only server numbers and escaped day labels
}

func shortDay(day string) string {
	if len(day) == 10 {
		return day[8:10] + "." + day[5:7] + "."
	}
	return day
}
