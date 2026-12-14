package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

type WebsiteImage struct {
	ID    int64
	Label string
}

var ErrWebsiteImageLimit = errors.New("bildspeicher voll")

func (s *Store) WebsiteImages(ctx context.Context) ([]WebsiteImage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,label FROM website_images ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var images []WebsiteImage
	for rows.Next() {
		var im WebsiteImage
		if err := rows.Scan(&im.ID, &im.Label); err != nil {
			return nil, err
		}
		images = append(images, im)
	}
	return images, rows.Err()
}

func (s *Store) AddWebsiteImage(ctx context.Context, label, mime string, data []byte) error {
	res, err := s.db.ExecContext(ctx, `INSERT INTO website_images(label,mime,data) SELECT ?,?,? WHERE (SELECT count(*) FROM website_images)<100 AND (SELECT coalesce(sum(length(data)),0) FROM website_images)+?<=67108864`, label, mime, data, len(data))
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrWebsiteImageLimit
	}
	return err
}

const liveImage = `EXISTS(SELECT 1 FROM website_pages WHERE instr(live_body, '](/praxisbilder/' || website_images.id || ')')>0 OR instr(live_body, '](/praxisbilder/' || website_images.id || '#')>0)`

func (s *Store) PublicImage(ctx context.Context, id int64) (string, []byte, error) {
	return s.readWebsiteImage(ctx, id, true)
}

func (s *Store) DraftImage(ctx context.Context, id int64) (string, []byte, error) {
	return s.readWebsiteImage(ctx, id, false)
}

func (s *Store) readWebsiteImage(ctx context.Context, id int64, public bool) (string, []byte, error) {
	q := `SELECT mime,data FROM website_images WHERE id=?`
	if public {
		q += " AND " + liveImage
	}
	var mime string
	var data []byte
	err := s.db.QueryRowContext(ctx, q, id).Scan(&mime, &data)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return mime, data, err
}

func (s *Store) RemoveWebsiteImage(ctx context.Context, id int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM website_images WHERE id=? AND NOT `+liveImage+` AND NOT EXISTS(SELECT 1 FROM website_pages WHERE instr(body, '](/praxisbilder/' || website_images.id || ')')>0 OR instr(body, '](/praxisbilder/' || website_images.id || '#')>0)`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

type WebsiteTheme struct{ Accent, Background, Text, Font, Width, Nav, CSS string }

func (s *Store) readTheme(ctx context.Context, slot string) (WebsiteTheme, error) {
	t := WebsiteTheme{Accent: "#075b50", Background: "#fafcfb", Text: "#173732", Font: "system", Width: "normal", Nav: "links"}
	var data string
	err := s.db.QueryRowContext(ctx, `SELECT config FROM website_themes WHERE slot=?`, slot).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return t, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(data), &t)
	}
	return t, err
}

func (s *Store) LiveTheme(ctx context.Context) (WebsiteTheme, error) {
	return s.readTheme(ctx, "live")
}

func (s *Store) DraftTheme(ctx context.Context) (WebsiteTheme, error) {
	return s.readTheme(ctx, "draft")
}

func (s *Store) SaveWebsiteTheme(ctx context.Context, t WebsiteTheme, publish bool) error {
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT OR REPLACE INTO website_themes(slot,config) SELECT 'draft',?1 UNION ALL SELECT 'live',?1 WHERE ?2`, string(b), publish)
	return err
}
