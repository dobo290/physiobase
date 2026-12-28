package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Notification ist ein Hinweis im Benachrichtigungszentrum: entweder von der
// Praxis verfasst ("info") oder aus einem RSS-Feed eingesammelt ("feed").
type Notification struct {
	ID                 int64
	Kind, Title, Body  string
	URL, Source        string
	ExternalID         string
	FeedID             int64
	Published, Created time.Time
	Read               bool
}

// NotificationFeed ist eine abonnierte RSS-/Atom-Quelle.
type NotificationFeed struct {
	ID                   int64
	Name, URL, LastError string
	Active               bool
	LastFetch            time.Time
	Created              time.Time
}

const notificationCols = `n.id, n.kind, n.title, n.body, n.url, n.source, n.external_id, COALESCE(n.feed_id,0),
	COALESCE(n.published_at,0), n.created_at, r.read_at IS NOT NULL`

// Notifications liefert die neuesten Hinweise mit Lesezustand des Benutzers,
// optional nur die einer Quelle.
func (s *Store) Notifications(ctx context.Context, userID int64, source string, limit int) ([]Notification, error) {
	if limit < 1 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+notificationCols+`
		FROM notifications n LEFT JOIN notification_reads r ON r.notification_id = n.id AND r.user_id = ?
		WHERE (? = '' OR n.source = ?) AND (n.kind <> 'tariff' OR EXISTS (SELECT 1 FROM users WHERE id=? AND role='admin'))
		ORDER BY COALESCE(n.published_at, n.created_at) DESC, n.id DESC LIMIT ?`,
		userID, source, source, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Notification
	for rows.Next() {
		n, err := scanNotification(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func scanNotification(sc scanner) (Notification, error) {
	var n Notification
	var published, created int64
	if err := sc.Scan(&n.ID, &n.Kind, &n.Title, &n.Body, &n.URL, &n.Source, &n.ExternalID, &n.FeedID,
		&published, &created, &n.Read); err != nil {
		return n, err
	}
	if published > 0 {
		n.Published = time.Unix(published, 0)
	}
	n.Created = time.Unix(created, 0)
	return n, nil
}

// NotificationSources liefert die vorkommenden Quellen alphabetisch.
func (s *Store) NotificationSources(ctx context.Context, userID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT source FROM notifications WHERE source <> '' AND (kind <> 'tariff' OR EXISTS (SELECT 1 FROM users WHERE id=? AND role='admin')) ORDER BY source COLLATE NOCASE`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var src string
		if err := rows.Scan(&src); err != nil {
			return nil, err
		}
		out = append(out, src)
	}
	return out, rows.Err()
}

// UnreadNotifications zählt ungelesene Hinweise eines Benutzers.
func (s *Store) UnreadNotifications(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM notifications n
		WHERE (n.kind <> 'tariff' OR EXISTS (SELECT 1 FROM users WHERE id=? AND role='admin'))
		AND NOT EXISTS (SELECT 1 FROM notification_reads r WHERE r.notification_id = n.id AND r.user_id = ?)`, userID, userID).Scan(&n)
	return n, err
}

// MarkNotificationRead setzt den Lesezustand eines Hinweises für einen Benutzer.
func (s *Store) MarkNotificationRead(ctx context.Context, notificationID, userID int64) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO notification_reads (notification_id, user_id)
		SELECT id, ? FROM notifications WHERE id=? AND (kind <> 'tariff' OR EXISTS (SELECT 1 FROM users WHERE id=? AND role='admin'))
		ON CONFLICT DO NOTHING`, userID, notificationID, userID)
	return err
}

// MarkAllNotificationsRead markiert alle Hinweise als gelesen.
func (s *Store) MarkAllNotificationsRead(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO notification_reads (notification_id, user_id)
		SELECT id, ? FROM notifications WHERE (kind <> 'tariff' OR EXISTS (SELECT 1 FROM users WHERE id=? AND role='admin')) AND NOT EXISTS (
			SELECT 1 FROM notification_reads r WHERE r.notification_id = notifications.id AND r.user_id = ?
		)`, userID, userID, userID)
	return err
}

// NotifyTariff uses a durable deduplication marker even if the notification is dismissed.
func (s *Store) NotifyTariff(ctx context.Context, key, title, body, link string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "INSERT INTO settings (key,value) VALUES (?, '1') ON CONFLICT DO NOTHING", "gkv_notified:"+key)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO notifications(kind,title,body,url,source,external_id) VALUES('tariff',?,?,?,'GKV-Spitzenverband',?)`, title, body, link, key); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CreateNotification legt einen Hinweis an.
func (s *Store) CreateNotification(ctx context.Context, n Notification) (int64, error) {
	var published any
	if !n.Published.IsZero() {
		published = n.Published.Unix()
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO notifications (kind, title, body, url, source, external_id, feed_id, published_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		n.Kind, n.Title, n.Body, n.URL, n.Source, n.ExternalID, nullID(n.FeedID), published)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DeleteNotification entfernt einen Hinweis.
func (s *Store) DeleteNotification(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM notifications WHERE id = ?`, id)
	return err
}

// Feeds listet die abonnierten Quellen.
func (s *Store) Feeds(ctx context.Context) ([]NotificationFeed, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, url, active, COALESCE(last_fetch,0), last_error, created_at
		FROM notification_feeds ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NotificationFeed
	for rows.Next() {
		var f NotificationFeed
		var fetch, created int64
		if err := rows.Scan(&f.ID, &f.Name, &f.URL, &f.Active, &fetch, &f.LastError, &created); err != nil {
			return nil, err
		}
		if fetch > 0 {
			f.LastFetch = time.Unix(fetch, 0)
		}
		f.Created = time.Unix(created, 0)
		out = append(out, f)
	}
	return out, rows.Err()
}

// Feed liefert eine Quelle.
func (s *Store) Feed(ctx context.Context, id int64) (NotificationFeed, error) {
	var f NotificationFeed
	var fetch, created int64
	err := s.db.QueryRowContext(ctx, `SELECT id, name, url, active, COALESCE(last_fetch,0), last_error, created_at
		FROM notification_feeds WHERE id = ?`, id).Scan(&f.ID, &f.Name, &f.URL, &f.Active, &fetch, &f.LastError, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return f, ErrNotFound
	}
	if fetch > 0 {
		f.LastFetch = time.Unix(fetch, 0)
	}
	f.Created = time.Unix(created, 0)
	return f, err
}

// SaveFeed legt eine Quelle an oder aktualisiert sie.
func (s *Store) SaveFeed(ctx context.Context, f NotificationFeed) (int64, error) {
	if f.ID > 0 {
		_, err := s.db.ExecContext(ctx, `UPDATE notification_feeds SET name=?, url=?, active=? WHERE id=?`,
			f.Name, f.URL, f.Active, f.ID)
		return f.ID, err
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO notification_feeds (name, url, active) VALUES (?, ?, ?)`,
		f.Name, f.URL, f.Active)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// DeleteFeed entfernt eine Quelle samt ihrer Hinweise.
func (s *Store) DeleteFeed(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM notification_feeds WHERE id = ?`, id)
	return err
}

// SetFeedResult hält Zeitpunkt und Fehler des letzten Abrufs fest.
func (s *Store) SetFeedResult(ctx context.Context, id int64, fetchErr string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE notification_feeds SET last_fetch=unixepoch(), last_error=? WHERE id=?`,
		fetchErr, id)
	return err
}

// FeedItemExists meldet, ob eine Meldung bereits eingesammelt wurde.
func (s *Store) FeedItemExists(ctx context.Context, feedID int64, externalID string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM notifications WHERE feed_id=? AND external_id=?`,
		feedID, externalID).Scan(&n)
	return n > 0, err
}
