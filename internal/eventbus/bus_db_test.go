package eventbus_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/eventbus"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// TestBusDeliversDurably covers the outbox: a new subscriber starts
// after the newest event, events arrive in order, a failing handler is
// retried with the same event, security events reach only security
// subscribers and the log filters work.
func TestBusDeliversDurably(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()
	bus := eventbus.New(db.Pool)

	if err := bus.Emit(ctx, eventbus.Event{Name: "document.save", Kind: "document", ElementID: 1}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var got []string
	var security []string
	failOnce := true
	_ = bus.Subscribe(eventbus.Subscription{Name: "test.all", Pattern: "*", Handle: func(_ context.Context, event eventbus.Event) error {
		mu.Lock()
		defer mu.Unlock()
		if event.Name == "custom.order.paid" && failOnce {
			failOnce = false
			return errors.New("temporary")
		}
		got = append(got, event.Name)
		return nil
	}})
	_ = bus.Subscribe(eventbus.Subscription{Name: "test.security", Pattern: "security.*", Security: true, Handle: func(_ context.Context, event eventbus.Event) error {
		mu.Lock()
		defer mu.Unlock()
		security = append(security, event.Name)
		return nil
	}})
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go bus.Run(runCtx)
	// Cursors are created on the first tick (after the old event).
	time.Sleep(3 * time.Second)

	for _, event := range []eventbus.Event{
		{Name: "object.create", Kind: "object", ElementID: 7, Data: map[string]any{"changes": []string{"title"}}},
		{Name: "custom.order.paid", Source: eventbus.SourceController},
		{Name: "security.login_failed", Data: map[string]any{"username": "x"}},
		{Name: "page.not_found", Source: eventbus.SourcePublic},
	} {
		if err := bus.Emit(ctx, event); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		done := len(got) == 3 && len(security) == 1
		mu.Unlock()
		if done {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	want := []string{"object.create", "custom.order.paid", "page.not_found"}
	if len(got) != len(want) {
		t.Fatalf("delivered %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("delivered %v, want %v (order)", got, want)
		}
	}
	if len(security) != 1 || security[0] != "security.login_failed" {
		t.Fatalf("security subscriber got %v", security)
	}

	visible, err := bus.List(ctx, eventbus.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range visible {
		if event.Security {
			t.Fatal("security event listed without Security filter")
		}
	}
	objects, err := bus.List(ctx, eventbus.Filter{Name: "object.*", ElementID: 7})
	if err != nil || len(objects) != 1 || objects[0].Data["changes"] == nil {
		t.Fatalf("filtered list: %+v %v", objects, err)
	}
	// The bus saves its position after the handler returned.
	caughtUp := func(s eventbus.SubscriberStatus) bool { return s.Pending == 0 && s.Failures == 0 }
	for {
		status, err := bus.Status(ctx)
		if err != nil || len(status) != 2 {
			t.Fatalf("status: %+v %v", status, err)
		}
		if caughtUp(status[0]) && caughtUp(status[1]) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("subscribers not caught up: %+v", status)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestEventLogFiltersAndUsername(t *testing.T) {
	db := dbtest.New(t)
	bus := eventbus.New(db.Pool)
	var userID int64
	if err := db.Pool.QueryRow(db.Ctx, `INSERT INTO users (username,email,password_hash,display_name) VALUES ('rita','test@example.test','x','Rita') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	emit := func(user int64, key, site string) {
		t.Helper()
		if err := bus.Emit(db.Ctx, eventbus.Event{Name: "object.save", UserID: user, Data: map[string]any{"bundle": key, "site_key": site}}); err != nil {
			t.Fatal(err)
		}
	}
	emit(userID, "ai", "north")
	emit(userID, "ai", "north")
	emit(0, "ai", "north")
	emit(userID, "seo", "north")
	emit(userID, "ai", "south")
	filter := eventbus.Filter{Name: "object.*", Actor: "RITA", BundleKey: "ai", SiteKey: "north", Limit: 1}
	read := func(n int) []eventbus.Event {
		t.Helper()
		rows, err := bus.List(db.Ctx, filter)
		if err != nil || len(rows) != n {
			t.Fatalf("page %+v: %+v %v", filter, rows, err)
		}
		return rows
	}
	first := read(1)[0]
	if first.Username != "rita" || first.UserID != userID {
		t.Fatal(first)
	}
	filter.BeforeID = first.ID
	if read(1)[0].ID >= first.ID {
		t.Fatal("cursor ignored")
	}
	filter.BeforeID = 0
	filter.Since = first.Time
	filter.Until = first.Time.Add(time.Second)
	read(1)
	filter.Until = first.Time
	read(0)
}
