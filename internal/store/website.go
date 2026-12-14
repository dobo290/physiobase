package store

import (
	"context"
	"database/sql"
	"errors"
)

type WebsitePage struct{ Title, Body string }

func (s *Store) WebsiteDraft(ctx context.Context) (p WebsitePage, published bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT title,body,live_title IS NOT NULL FROM website_pages WHERE slug='start'`).Scan(&p.Title, &p.Body, &published)
	if errors.Is(err, sql.ErrNoRows) {
		return WebsitePage{Title: "Startseite"}, false, nil
	}
	return p, published, err
}

// PublishedHome never falls back to the draft.
func (s *Store) PublishedHome(ctx context.Context) (p WebsitePage, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT live_title,live_body FROM website_pages WHERE slug='start' AND live_title IS NOT NULL`).Scan(&p.Title, &p.Body)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return p, err
}

func (s *Store) SaveWebsiteHome(ctx context.Context, p WebsitePage, publish bool) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO website_pages(slug,title,body,live_title,live_body)
 VALUES('start',?1,?2,CASE WHEN ?3 THEN ?1 END,CASE WHEN ?3 THEN ?2 END)
 ON CONFLICT(slug) DO UPDATE SET title=excluded.title,body=excluded.body,
 live_title=coalesce(excluded.live_title,live_title),live_body=coalesce(excluded.live_body,live_body)`, p.Title, p.Body, publish)
	return err
}

func (s *Store) UnpublishHome(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE website_pages SET live_title=NULL,live_body=NULL WHERE slug='start'`)
	return err
}
