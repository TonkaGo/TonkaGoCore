package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

func TestPasswordPolicyRejectsWeak(t *testing.T) {
	policy := DefaultPasswordPolicy
	cases := []struct {
		name, password, wantCode string
	}{
		{"too short", "Ab1!xyz", "too_short"},
		{"common", "password2026!", "too_common"},
		{"padded common", "password123456!", "too_patterned"},
		{"single class long", "abcdefghijklmno", "too_patterned"},
		{"two classes", "kwxmpqzvth!!", "too_weak"},
		{"resembles username", "HansMuster12!", "resembles_account"},
	}
	for _, tc := range cases {
		err := policy.Validate(tc.password, "hansmuster", "hans@example.com")
		if err == nil {
			t.Fatalf("%s: accepted %q", tc.name, tc.password)
		}
		var policyErr *PasswordPolicyError
		if !errors.As(err, &policyErr) {
			t.Fatalf("%s: wrong error type %T", tc.name, err)
		}
		if policyErr.Code != tc.wantCode {
			t.Fatalf("%s: code = %q, want %q", tc.name, policyErr.Code, tc.wantCode)
		}
	}
}

func TestPasswordPolicyAcceptsStrong(t *testing.T) {
	if err := DefaultPasswordPolicy.Validate("Korrekt-Pferd-42-Batterie!", "hans", "hans@example.com"); err != nil {
		t.Fatalf("strong password rejected: %v", err)
	}
	if err := DefaultPasswordPolicy.Validate("nurkleinbuchstabenlang", "hans", ""); err == nil {
		t.Fatal("single-class long password accepted")
	}
}

// --- email OTP with a fake store ---

type fakeSecurityStore struct {
	challenges []core.LoginChallenge
	nextID     int64
	identities []core.AuthIdentity
	passkeys   []core.Passkey
	twoFA      map[int64]bool
}

func (f *fakeSecurityStore) CreateIdentity(_ context.Context, userID int64, provider, subject, email string) (core.AuthIdentity, error) {
	f.nextID++
	row := core.AuthIdentity{ID: f.nextID, UserID: userID, Provider: provider, Subject: subject, Email: email}
	f.identities = append(f.identities, row)
	return row, nil
}

func (f *fakeSecurityStore) FindIdentity(_ context.Context, provider, subject string) (*core.AuthIdentity, error) {
	for i := range f.identities {
		if f.identities[i].Provider == provider && f.identities[i].Subject == subject {
			return &f.identities[i], nil
		}
	}
	return nil, nil
}

func (f *fakeSecurityStore) ListIdentities(_ context.Context, userID int64) ([]core.AuthIdentity, error) {
	out := []core.AuthIdentity{}
	for _, identity := range f.identities {
		if identity.UserID == userID {
			out = append(out, identity)
		}
	}
	return out, nil
}

func (f *fakeSecurityStore) DeleteIdentity(_ context.Context, userID, id int64) error { return nil }

func (f *fakeSecurityStore) CreatePasskey(_ context.Context, key core.Passkey) (core.Passkey, error) {
	f.passkeys = append(f.passkeys, key)
	return key, nil
}

func (f *fakeSecurityStore) FindPasskey(_ context.Context, id []byte) (*core.Passkey, error) {
	for i := range f.passkeys {
		if string(f.passkeys[i].ID) == string(id) {
			return &f.passkeys[i], nil
		}
	}
	return nil, nil
}

func (f *fakeSecurityStore) ListPasskeys(_ context.Context, userID int64) ([]core.Passkey, error) {
	out := []core.Passkey{}
	for _, key := range f.passkeys {
		if key.UserID == userID {
			out = append(out, key)
		}
	}
	return out, nil
}

func (f *fakeSecurityStore) UpdatePasskeyUse(_ context.Context, id []byte, signCount uint64, eligible bool) error {
	return nil
}

func (f *fakeSecurityStore) DeletePasskey(_ context.Context, userID int64, id []byte) error {
	kept := f.passkeys[:0]
	for _, key := range f.passkeys {
		if key.UserID == userID && string(key.ID) == string(id) {
			continue
		}
		kept = append(kept, key)
	}
	f.passkeys = kept
	return nil
}

func (f *fakeSecurityStore) CreateChallenge(_ context.Context, challenge core.LoginChallenge) (core.LoginChallenge, error) {
	f.nextID++
	challenge.ID = f.nextID
	f.challenges = append(f.challenges, challenge)
	return challenge, nil
}

func (f *fakeSecurityStore) LatestChallenge(_ context.Context, userID int64, kind string) (*core.LoginChallenge, error) {
	var latest *core.LoginChallenge
	for i := range f.challenges {
		c := &f.challenges[i]
		if c.UserID == userID && c.Kind == kind && c.ExpiresAt.After(time.Now()) {
			if latest == nil || c.CreatedAt.After(latest.CreatedAt) {
				latest = c
			}
		}
	}
	return latest, nil
}

func (f *fakeSecurityStore) IncChallengeAttempts(_ context.Context, id int64) (int64, error) {
	for i := range f.challenges {
		if f.challenges[i].ID == id {
			if f.challenges[i].Attempts >= 5 {
				return 0, core.ErrNotFound
			}
			f.challenges[i].Attempts++
			return int64(f.challenges[i].Attempts), nil
		}
	}
	return 0, core.ErrNotFound
}

func (f *fakeSecurityStore) DeleteChallenge(_ context.Context, id int64) error {
	out := f.challenges[:0]
	for _, c := range f.challenges {
		if c.ID != id {
			out = append(out, c)
		}
	}
	f.challenges = out
	return nil
}

func (f *fakeSecurityStore) ClearChallenges(_ context.Context, userID int64, kind string) error {
	out := f.challenges[:0]
	for _, c := range f.challenges {
		if c.UserID != userID || c.Kind != kind {
			out = append(out, c)
		}
	}
	f.challenges = out
	return nil
}

func (f *fakeSecurityStore) SetTwoFAEmail(_ context.Context, userID int64, enabled bool) error {
	if f.twoFA == nil {
		f.twoFA = map[int64]bool{}
	}
	f.twoFA[userID] = enabled
	return nil
}

func (f *fakeSecurityStore) SetPasswordLoginDisabled(_ context.Context, userID int64, disabled bool) error {
	return nil
}

type fakeUserLookup struct {
	users map[int64]core.User
}

func (f *fakeUserLookup) FindByID(_ context.Context, id int64) (*core.User, error) {
	if user, ok := f.users[id]; ok {
		return &user, nil
	}
	return nil, nil
}

func (f *fakeUserLookup) FindByUsername(_ context.Context, username string) (*core.User, error) {
	for _, user := range f.users {
		if user.Username == username {
			u := user
			return &u, nil
		}
	}
	return nil, nil
}

func (f *fakeUserLookup) Create(_ context.Context, user core.NewUser) (core.User, error) {
	return core.User{Username: user.Username, Email: user.Email}, nil
}

func (f *fakeUserLookup) RecordLogin(_ context.Context, id int64) error { return nil }

func TestEmailOTPFlow(t *testing.T) {
	store := &fakeSecurityStore{twoFA: map[int64]bool{}}
	users := &fakeUserLookup{users: map[int64]core.User{
		1: {ID: 1, Username: "hans", Email: "hans@example.com", Active: true},
	}}
	svc := NewSecurityService(store, users)
	ctx := context.Background()

	if err := svc.SetEmailTwoFA(ctx, 1, true); err != nil {
		t.Fatal(err)
	}
	if !store.twoFA[1] {
		t.Fatal("twofa not enabled in store")
	}
	code, err := svc.BeginEmailOTP(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(code) != 10 || strings.Contains(store.challenges[0].Payload, code) {
		t.Fatalf("code %q stored in plain text or wrong shape (payload %q)", code, store.challenges[0].Payload)
	}
	if err := svc.VerifyEmailOTP(ctx, 1, "0000000000"); err == nil {
		t.Fatal("wrong code accepted")
	}
	if err := svc.VerifyEmailOTP(ctx, 1, strings.ToLower(code)); err != nil {
		t.Fatalf("correct code (lowercase input) rejected: %v", err)
	}
	if err := svc.VerifyEmailOTP(ctx, 1, code); err == nil {
		t.Fatal("reused code accepted (single use violated)")
	}
	// Exhausting attempts burns the challenge.
	if _, err := svc.BeginEmailOTP(ctx, 1); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < emailOTPMaxTries; i++ {
		_ = svc.VerifyEmailOTP(ctx, 1, "1111111111")
	}
	if err := svc.VerifyEmailOTP(ctx, 1, "1111111111"); err == nil {
		t.Fatal("code accepted after attempts exhausted")
	}
}

func TestSecondFactorMethods(t *testing.T) {
	store := &fakeSecurityStore{twoFA: map[int64]bool{}}
	users := &fakeUserLookup{users: map[int64]core.User{}}
	svc := NewSecurityService(store, users)
	ctx := context.Background()

	user := core.User{ID: 7, Active: true}
	methods, err := svc.SecondFactorMethods(ctx, user)
	if err != nil || len(methods) != 0 {
		t.Fatalf("no factors, methods=%v err=%v", methods, err)
	}
	user.TwoFAEmailEnabled = true
	store.passkeys = append(store.passkeys, core.Passkey{ID: []byte{1}, UserID: 7})
	methods, err = svc.SecondFactorMethods(ctx, user)
	if err != nil || len(methods) != 2 {
		t.Fatalf("both factors, methods=%v err=%v", methods, err)
	}
}

func TestPasswordPolicyRequiresSymbolAndRejectsPatterns(t *testing.T) {
	cases := []struct {
		name, password, wantCode string
	}{
		{"sequence with symbol", "123456$abcd!", "too_patterned"},
		{"ascending run", "Abcdefgh1!xY", "too_patterned"},
		{"descending run", "Zyx98765!aBx", "too_patterned"},
		{"repeated char", "Aaaaaaaa1!xYz", "too_patterned"},
		{"repeated unit", "abcabcabc1!X", "too_patterned"},
		{"keyboard walk", "Qwertz123!xY", "too_patterned"},
		{"no symbol", "KorrektPferd42Batterie", "missing_symbol"},
		{"common padded", "password2026!!!", "too_common"},
	}
	for _, tc := range cases {
		err := DefaultPasswordPolicy.Validate(tc.password, "hansmuster", "hans@example.com")
		if err == nil {
			t.Fatalf("%s: accepted %q", tc.name, tc.password)
		}
		var policyErr *PasswordPolicyError
		if !errors.As(err, &policyErr) || policyErr.Code != tc.wantCode {
			t.Fatalf("%s: err = %v, want code %q", tc.name, err, tc.wantCode)
		}
	}
	// Strong passphrases stay accepted (no false positives on words).
	if err := DefaultPasswordPolicy.Validate("Korrekt-Pferd-42-Batterie!", "hansmuster", "hans@example.com"); err != nil {
		t.Fatalf("strong passphrase rejected: %v", err)
	}
	if err := DefaultPasswordPolicy.Validate("mein-geheimnis-ist-gut-9!", "hansmuster", "hans@example.com"); err != nil {
		t.Fatalf("german passphrase rejected: %v", err)
	}
}

func TestAssessPasswordStrengthScores(t *testing.T) {
	if got := AssessPasswordStrength("123456$abcd!", "", ""); got.Score != 0 {
		t.Fatalf("patterned score = %d, want 0 (%v)", got.Score, got.Problems)
	}
	if got := AssessPasswordStrength("KorrektPferd42Batterie", "", ""); got.Score > 2 {
		t.Fatalf("symbol-less score = %d, want <= 2 (%v)", got.Score, got.Problems)
	}
	if got := AssessPasswordStrength("Korrekt-Pferd-42-Batterie!", "", ""); got.Score < 3 {
		t.Fatalf("strong score = %d, want >= 3 (%v)", got.Score, got.Problems)
	}
	if got := AssessPasswordStrength("kurz1!", "", ""); got.Score > 1 {
		t.Fatalf("short score = %d, want <= 1", got.Score)
	}
}

func TestPasskeyBackupEligibilityPreservesRegisteredFlag(t *testing.T) {
	yes, no := true, false
	store := &fakeSecurityStore{passkeys: []core.Passkey{
		{UserID: 1, BackupEligible: &yes}, {UserID: 1, BackupEligible: &no}, {UserID: 1},
	}}
	svc := &PasskeyService{security: &SecurityService{store: store}}
	for _, candidate := range []bool{true, false} {
		user, err := svc.webUser(t.Context(), core.User{ID: 1}, &candidate)
		if err != nil {
			t.Fatal(err)
		}
		for i, want := range []bool{true, false, candidate} {
			if user.Credentials[i].Flags.BackupEligible != want {
				t.Fatalf("wrong backup eligibility at index %d", i)
			}
		}
		if store.passkeys[2].BackupEligible != nil {
			t.Fatal("unverified assertion modified the record")
		}
	}
}
