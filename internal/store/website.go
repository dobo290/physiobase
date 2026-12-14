package store

import (
	"context"
	"database/sql"
	"errors"
)

type WebsitePage struct{ Title, Body string }

func (s *Store) WebsiteDraft(ctx context.Context, slug string) (p WebsitePage, published bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT title,body,live_title IS NOT NULL FROM website_pages WHERE slug=?`, slug).Scan(&p.Title, &p.Body, &published)
	if errors.Is(err, sql.ErrNoRows) {
		return p, false, ErrNotFound
	}
	return p, published, err
}

func (s *Store) LiveSlugs(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT slug FROM website_pages WHERE live_title IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	live := make(map[string]bool)
	for rows.Next() {
		var slug string
		if err := rows.Scan(&slug); err != nil {
			return nil, err
		}
		live[slug] = true
	}
	return live, rows.Err()
}

// PublishedPage never falls back to the draft.
func (s *Store) PublishedPage(ctx context.Context, slug string) (p WebsitePage, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT live_title,live_body FROM website_pages WHERE slug=? AND live_title IS NOT NULL`, slug).Scan(&p.Title, &p.Body)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return p, err
}

func (s *Store) SaveWebsitePage(ctx context.Context, slug string, p WebsitePage, publish bool) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO website_pages(slug,title,body,live_title,live_body)
 VALUES(?4,?1,?2,CASE WHEN ?3 THEN ?1 END,CASE WHEN ?3 THEN ?2 END)
 ON CONFLICT(slug) DO UPDATE SET title=excluded.title,body=excluded.body,
 live_title=coalesce(excluded.live_title,live_title),live_body=coalesce(excluded.live_body,live_body)`, p.Title, p.Body, publish, slug)
	return err
}

func (s *Store) UnpublishPage(ctx context.Context, slug string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE website_pages SET live_title=NULL,live_body=NULL WHERE slug=?`, slug)
	return err
}
