package service_test

import (
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestNotificationsBroadcastReadAndDismissPerUser(t *testing.T) {
	notifications, ctx, userIDs := newNotificationsService(t)
	broadcast, err := notifications.Notify(ctx, 0, "Suchindex neu aufgebaut", "482 Elemente indexiert", "system")
	if err != nil {
		t.Fatalf("notify broadcast: %v", err)
	}
	alice := core.UserAccess{UserID: userIDs[1]}
	bob := core.UserAccess{UserID: userIDs[2]}

	assertUnread := func(access core.UserAccess, want int64, label string) {
		t.Helper()
		got, err := notifications.UnreadCount(ctx, access)
		if err != nil {
			t.Fatalf("%s unread: %v", label, err)
		}
		if got != want {
			t.Fatalf("%s unread = %d, want %d", label, got, want)
		}
	}
	assertUnread(alice, 1, "alice initial")
	assertUnread(bob, 1, "bob initial")

	// Alice marks the broadcast read — bob stays unread.
	if err := notifications.MarkRead(ctx, alice, broadcast.ID); err != nil {
		t.Fatalf("alice mark read: %v", err)
	}
	assertUnread(alice, 0, "alice after read")
	assertUnread(bob, 1, "bob after alice read")

	entries, err := notifications.List(ctx, alice)
	if err != nil {
		t.Fatalf("alice list: %v", err)
	}
	if len(entries) != 1 || entries[0].ReadAt == nil {
		t.Fatalf("alice entry must show per-user read state: %+v", entries)
	}
	entries, err = notifications.List(ctx, bob)
	if err != nil {
		t.Fatalf("bob list: %v", err)
	}
	if len(entries) != 1 || entries[0].ReadAt != nil {
		t.Fatalf("bob entry must stay unread: %+v", entries)
	}

	// Alice dismisses the broadcast — it disappears only for her.
	if err := notifications.Delete(ctx, alice, broadcast.ID); err != nil {
		t.Fatalf("alice dismiss: %v", err)
	}
	if entries, err := notifications.List(ctx, alice); err != nil || len(entries) != 0 {
		t.Fatalf("alice after dismiss: entries=%v err=%v", entries, err)
	}
	assertUnread(bob, 1, "bob after alice dismiss")

	// Bob dismisses it for himself; own entries still hard-delete.
	if err := notifications.Delete(ctx, bob, broadcast.ID); err != nil {
		t.Fatalf("bob dismiss: %v", err)
	}
	assertUnread(bob, 0, "bob after dismiss")

	own, err := notifications.Notify(ctx, userIDs[1], "Nur für Alice", "", "system")
	if err != nil {
		t.Fatalf("notify own: %v", err)
	}
	if err := notifications.Delete(ctx, bob, own.ID); err == nil {
		t.Fatal("bob must not delete alice's own entry")
	}
	if err := notifications.Delete(ctx, alice, own.ID); err != nil {
		t.Fatalf("alice delete own: %v", err)
	}
}
