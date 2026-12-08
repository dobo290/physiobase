package store

import (
	"context"
	"testing"
)

func TestNotificationsAndFeeds(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	uid, err := s.CreateUser(ctx, User{Username: "hinweis", Role: "user"})
	if err != nil {
		t.Fatal(err)
	}

	id, err := s.CreateNotification(ctx, Notification{Kind: "info", Title: "Wartung am Abend", Body: "Kurz", Source: "Praxis"})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.UnreadNotifications(ctx, uid); err != nil || n != 1 {
		t.Fatalf("ungelesen: %d, %v", n, err)
	}
	list, err := s.Notifications(ctx, uid, "", 10)
	if err != nil || len(list) != 1 || list[0].Read {
		t.Fatalf("Liste: %+v, %v", list, err)
	}
	if err := s.MarkNotificationRead(ctx, id, uid); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.UnreadNotifications(ctx, uid); n != 0 {
		t.Fatalf("nach dem Lesen: %d ungelesen", n)
	}
	// Ein zweites Markieren bleibt folgenlos.
	if err := s.MarkNotificationRead(ctx, id, uid); err != nil {
		t.Fatal(err)
	}

	if _, err := s.CreateNotification(ctx, Notification{Kind: "info", Title: "Zweiter"}); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkAllNotificationsRead(ctx, uid); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.UnreadNotifications(ctx, uid); n != 0 {
		t.Fatalf("nach „alle gelesen“: %d", n)
	}

	// Feeds
	feedID, err := s.SaveFeed(ctx, NotificationFeed{Name: "Cochrane", URL: "https://example.org/feed.xml", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	feeds, err := s.Feeds(ctx)
	if err != nil || len(feeds) != 1 || feeds[0].Name != "Cochrane" {
		t.Fatalf("Feeds: %+v, %v", feeds, err)
	}
	if _, err := s.SaveFeed(ctx, NotificationFeed{Name: "Cochrane neu", URL: "https://example.org/feed.xml", Active: true, ID: feedID}); err != nil {
		t.Fatal(err)
	}
	if f, err := s.Feed(ctx, feedID); err != nil || f.Name != "Cochrane neu" {
		t.Fatalf("Feed aktualisieren: %+v, %v", f, err)
	}
	if err := s.SetFeedResult(ctx, feedID, "HTTP 500"); err != nil {
		t.Fatal(err)
	}
	if f, _ := s.Feed(ctx, feedID); f.LastError != "HTTP 500" || f.LastFetch.IsZero() {
		t.Fatalf("Fehler nicht gespeichert: %+v", f)
	}

	// Feed-Meldungen sind eindeutig je Quelle.
	item := Notification{Kind: "feed", Title: "Meldung", FeedID: feedID, ExternalID: "ext-1", Source: "Cochrane"}
	if _, err := s.CreateNotification(ctx, item); err != nil {
		t.Fatal(err)
	}
	if exists, err := s.FeedItemExists(ctx, feedID, "ext-1"); err != nil || !exists {
		t.Fatalf("FeedItemExists: %v, %v", exists, err)
	}
	if exists, _ := s.FeedItemExists(ctx, feedID, "ext-2"); exists {
		t.Error("unbekannte Meldung gilt als vorhanden")
	}

	if err := s.DeleteFeed(ctx, feedID); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.Notifications(ctx, uid, "", 10); len(n) != 2 { // zwei Praxis-Hinweise; der Feed-Hinweis fällt mit der Quelle weg
		t.Errorf("nach dem Löschen der Quelle: %d Hinweise", len(n))
	}
}
