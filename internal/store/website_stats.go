package store

import (
	"context"
	"database/sql"
	"time"
)

const WebsiteContactSetting = "contact_to"

type WebsiteDayStat struct {
	Day      string
	Visitors int
	Views    int
}

type WebsitePageStat struct {
	Path  string
	Count int
}

type WebsiteStats struct {
	Days          []WebsiteDayStat
	TopPages      []WebsitePageStat
	Referrers     []WebsitePageStat
	NotFound      []WebsitePageStat
	Accepted      int
	ConsentTotal  int
	TotalVisitors int
	TotalViews    int
}

func websiteDay(t time.Time) string { return t.Format("2006-01-02") }

// RecordWebsiteView stores only a daily visitor hash and a referring domain.
func (s *Store) RecordWebsiteView(ctx context.Context, day, visitor, path, referrer string, status int, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO website_pageviews(day,visitor,path,referrer,status) VALUES(?,?,?,?,?)`, day, visitor, path, referrer, status); err != nil {
		return err
	}
	return s.PurgeWebsiteStats(ctx, now.AddDate(0, 0, -30))
}

func (s *Store) RecordWebsiteConsent(ctx context.Context, day, visitor string, accepted bool, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO website_consents(day,visitor,accepted) VALUES(?,?,?)
 ON CONFLICT(day,visitor) DO UPDATE SET accepted=excluded.accepted`, day, visitor, accepted); err != nil {
		return err
	}
	return s.PurgeWebsiteStats(ctx, now.AddDate(0, 0, -30))
}

func (s *Store) PurgeWebsiteStats(ctx context.Context, before time.Time) error {
	cutoff := websiteDay(before)
	if _, err := s.db.ExecContext(ctx, `DELETE FROM website_pageviews WHERE day < ?`, cutoff); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM website_consents WHERE day < ?`, cutoff)
	return err
}

func (s *Store) WebsiteStats(ctx context.Context, days int, now time.Time) (WebsiteStats, error) {
	var out WebsiteStats
	if days < 1 {
		days = 14
	}
	start := websiteDay(now.AddDate(0, 0, -(days - 1)))
	cutoff := websiteDay(now.AddDate(0, 0, -30))
	rows, err := s.db.QueryContext(ctx, `SELECT day,count(DISTINCT visitor) FILTER (WHERE status=200),count(*) FILTER (WHERE status=200)
 FROM website_pageviews WHERE day >= ? AND day >= ? GROUP BY day ORDER BY day`, start, cutoff)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	byDay := map[string]WebsiteDayStat{}
	for rows.Next() {
		var d WebsiteDayStat
		if err := rows.Scan(&d.Day, &d.Visitors, &d.Views); err != nil {
			return out, err
		}
		byDay[d.Day] = d
	}
	for i := days - 1; i >= 0; i-- {
		day := websiteDay(now.AddDate(0, 0, -i))
		d := byDay[day]
		d.Day = day
		out.Days = append(out.Days, d)
	}
	pageRows, err := s.db.QueryContext(ctx, `SELECT path,count(*) FROM website_pageviews WHERE day >= ? AND status=200 GROUP BY path ORDER BY count(*) DESC, path LIMIT 10`, cutoff)
	if err != nil {
		return out, err
	}
	out.TopPages, err = scanWebsitePageStats(pageRows)
	if err != nil {
		return out, err
	}
	refRows, err := s.db.QueryContext(ctx, `SELECT referrer,count(*) FROM website_pageviews WHERE day >= ? AND status=200 AND referrer<>'' GROUP BY referrer ORDER BY count(*) DESC, referrer LIMIT 10`, cutoff)
	if err != nil {
		return out, err
	}
	out.Referrers, err = scanWebsitePageStats(refRows)
	if err != nil {
		return out, err
	}
	nfRows, err := s.db.QueryContext(ctx, `SELECT path,count(*) FROM website_pageviews WHERE day >= ? AND status=404 GROUP BY path ORDER BY count(*) DESC, path LIMIT 20`, cutoff)
	if err != nil {
		return out, err
	}
	out.NotFound, err = scanWebsitePageStats(nfRows)
	if err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(count(DISTINCT visitor),0), coalesce(count(*),0) FROM website_pageviews WHERE day >= ? AND status=200`, cutoff).Scan(&out.TotalVisitors, &out.TotalViews); err != nil {
		return out, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(sum(accepted),0), count(*) FROM website_consents WHERE day >= ?`, cutoff).Scan(&out.Accepted, &out.ConsentTotal); err != nil {
		return out, err
	}
	return out, nil
}

func scanWebsitePageStats(rows *sql.Rows) ([]WebsitePageStat, error) {
	defer rows.Close()
	var out []WebsitePageStat
	for rows.Next() {
		var p WebsitePageStat
		if err := rows.Scan(&p.Path, &p.Count); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
