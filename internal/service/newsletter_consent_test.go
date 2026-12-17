package service_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/service"
	"github.com/tonkago/tonkago/internal/store"
	"github.com/tonkago/tonkago/internal/store/dbtest"
)

func TestNewsletterConsentLifecycle(t *testing.T) {
	db := dbtest.New(t)
	consents := service.NewNewsletterConsentService(store.NewNewsletterConsents(db.Queries()))
	ctx := db.Ctx
	email := "subscriber@EXAMPLE.test"
	token, created, err := consents.Request(ctx, 1, email, "Receive updates")
	if err != nil || !created || token == "" {
		t.Fatalf("request: created=%v error=%v", created, err)
	}
	var digest []byte
	var status string
	if err := db.Pool.QueryRow(ctx, "SELECT confirmation_digest, status FROM newsletter_consents WHERE site_id = $1 AND email = $2", 1, "subscriber@example.test").Scan(&digest, &status); err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		t.Fatal(err)
	}
	expected := sha256.Sum256(raw)
	if !bytes.Equal(digest, expected[:]) || status != "pending" {
		t.Fatal("confirmation token is not stored as a digest")
	}
	if ok, err := consents.Confirmed(ctx, 1, email); err != nil || ok {
		t.Fatalf("pending consent: %v, %v", ok, err)
	}
	if _, err := consents.NewUnsubscribeToken(ctx, 1, email); err == nil {
		t.Fatal("unsubscribe token issued for pending consent")
	}
	if ok, err := consents.Confirm(ctx, token); err != nil || !ok {
		t.Fatalf("confirm: %v, %v", ok, err)
	}
	if ok, err := consents.Confirm(ctx, token); err != nil || ok {
		t.Fatalf("confirmation replay: %v, %v", ok, err)
	}
	if ok, err := consents.Confirmed(ctx, 1, email); err != nil || !ok {
		t.Fatalf("confirmed: %v, %v", ok, err)
	}
	if token, created, err := consents.Request(ctx, 1, email, "Receive updates"); err != nil || created || token != "" {
		t.Fatalf("already confirmed: token=%q created=%v error=%v", token, created, err)
	}
	unsubscribe, err := consents.NewUnsubscribeToken(ctx, 1, email)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := consents.Unsubscribe(ctx, unsubscribe); err != nil || !ok {
		t.Fatalf("unsubscribe: %v, %v", ok, err)
	}
	if ok, err := consents.Unsubscribe(ctx, unsubscribe); err != nil || ok {
		t.Fatalf("unsubscribe replay: %v, %v", ok, err)
	}
	if ok, err := consents.Confirmed(ctx, 1, email); err != nil || ok {
		t.Fatalf("after unsubscribe: %v, %v", ok, err)
	}
	var events []string
	rows, err := db.Pool.Query(ctx, "SELECT event FROM newsletter_consent_events ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var event string
		if err := rows.Scan(&event); err != nil {
			t.Fatal(err)
		}
		events = append(events, event)
	}
	if rows.Err() != nil || strings.Join(events, ",") != "requested,confirmed,unsubscribed" {
		t.Fatalf("events: %v, %v", events, rows.Err())
	}
	if again, created, err := consents.Request(ctx, 1, email, "Receive updates again"); err != nil || created || again != "" {
		t.Fatalf("cooldown: a new mail right after the last change: created=%v error=%v", created, err)
	}
	if _, err := db.Pool.Exec(ctx, "UPDATE newsletter_consents SET updated_at = now() - interval '16 minutes' WHERE site_id = $1 AND email = $2", 1, "subscriber@example.test"); err != nil {
		t.Fatal(err)
	}
	next, created, err := consents.Request(ctx, 1, email, "Receive updates again")
	if err != nil || !created || next == token {
		t.Fatalf("resubscribe: %v, %v", created, err)
	}
	if ok, err := consents.Confirmed(ctx, 1, email); err != nil || ok {
		t.Fatalf("resubscribe must be reconfirmed: %v, %v", ok, err)
	}
	if ok, err := consents.Confirm(ctx, next); err != nil || !ok {
		t.Fatalf("reconfirm: %v, %v", ok, err)
	}
}

func TestNewsletterConsentExpiryAndConcurrentConfirmation(t *testing.T) {
	db := dbtest.New(t)
	consents := service.NewNewsletterConsentService(store.NewNewsletterConsents(db.Queries()))
	expired, created, err := consents.Request(db.Ctx, 1, "expired@example.test", "Updates")
	if err != nil || !created {
		t.Fatalf("request: %v", err)
	}
	if _, err := db.Pool.Exec(db.Ctx, "UPDATE newsletter_consents SET confirmation_expires_at = now() - interval '1 second' WHERE email = $1", "expired@example.test"); err != nil {
		t.Fatal(err)
	}
	if ok, err := consents.Confirm(db.Ctx, expired); err != nil || ok {
		t.Fatalf("expired confirmation: %v, %v", ok, err)
	}
	token, created, err := consents.Request(db.Ctx, 1, "parallel@example.test", "Updates")
	if err != nil || !created {
		t.Fatalf("request: %v", err)
	}
	var wg sync.WaitGroup
	results := make(chan bool, 8)
	errorsFound := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := consents.Confirm(db.Ctx, token)
			results <- ok
			errorsFound <- err
		}()
	}
	wg.Wait()
	close(results)
	close(errorsFound)
	for err := range errorsFound {
		if err != nil {
			t.Fatal(err)
		}
	}
	confirmed := 0
	for ok := range results {
		if ok {
			confirmed++
		}
	}
	if confirmed != 1 {
		t.Fatalf("successful confirmations = %d", confirmed)
	}
}

func TestNewsletterConsentRejectsInvalidInputsAndDatabaseErrors(t *testing.T) {
	db := dbtest.New(t)
	consents := service.NewNewsletterConsentService(store.NewNewsletterConsents(db.Queries()))
	for _, email := range []string{"invalid", "person@example.test\r\nBcc: other@example.test", "Name <person@example.test>"} {
		if _, _, err := consents.Request(db.Ctx, 1, email, "Updates"); !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("invalid email %q: %v", email, err)
		}

	}
	if _, _, err := consents.Request(db.Ctx, 1, "person@example.test", " "); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("missing consent text: %v", err)
	}
	if _, err := consents.Confirm(db.Ctx, "invalid"); !errors.Is(err, core.ErrInvalid) {
		t.Fatalf("invalid token: %v", err)
	}
	ctx, cancel := context.WithCancel(db.Ctx)
	cancel()
	if _, err := consents.Confirmed(ctx, 1, "person@example.test"); err == nil {
		t.Fatal("database error was hidden")
	}
}
