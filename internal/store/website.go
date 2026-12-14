package store

import (
	"context"
	"database/sql"
	"errors"
)

type WebsitePage struct {
	Title, Body, Description string
	HeroImage                int64
}

func (s *Store) WebsiteDraft(ctx context.Context, slug string) (p WebsitePage, published bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT title,body,description,hero_image,live_title IS NOT NULL FROM website_pages WHERE slug=?`, slug).Scan(&p.Title, &p.Body, &p.Description, &p.HeroImage, &published)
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
	err = s.db.QueryRowContext(ctx, `SELECT live_title,live_body,coalesce(live_description,''),coalesce(live_hero_image,0) FROM website_pages WHERE slug=? AND live_title IS NOT NULL`, slug).Scan(&p.Title, &p.Body, &p.Description, &p.HeroImage)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return p, err
}

func (s *Store) SaveWebsitePage(ctx context.Context, slug string, p WebsitePage, publish bool) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO website_pages(slug,title,body,description,hero_image,live_title,live_body,live_description,live_hero_image)
 VALUES(?5,?1,?2,?3,?4,CASE WHEN ?6 THEN ?1 END,CASE WHEN ?6 THEN ?2 END,CASE WHEN ?6 THEN ?3 END,CASE WHEN ?6 THEN ?4 END)
 ON CONFLICT(slug) DO UPDATE SET title=excluded.title,body=excluded.body,description=excluded.description,hero_image=excluded.hero_image,
 live_title=coalesce(excluded.live_title,live_title),live_body=coalesce(excluded.live_body,live_body),
 live_description=coalesce(excluded.live_description,live_description),live_hero_image=coalesce(excluded.live_hero_image,live_hero_image)`, p.Title, p.Body, p.Description, p.HeroImage, slug, publish)
	return err
}

func (s *Store) UnpublishPage(ctx context.Context, slug string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE website_pages SET live_title=NULL,live_body=NULL,live_description=NULL,live_hero_image=NULL WHERE slug=?`, slug)
	return err
}

func (s *Store) WebsiteSetting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM website_settings WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *Store) SetWebsiteSetting(ctx context.Context, key, value string) error {
	if value == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM website_settings WHERE key=?`, key)
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO website_settings(key,value) VALUES(?,?)
 ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}
