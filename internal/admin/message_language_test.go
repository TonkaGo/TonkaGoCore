package admin_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Before sign-in the browser language decides; afterwards the Studio
// language of the user does. English is the default.
func TestErrorMessagesFollowTheReaderLanguage(t *testing.T) {
	handler, auth, db := testHandler(t)
	user, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", "Korrekt-Pferd-42-Batterie!", "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	message := func(cookies, accept, path string) string {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Accept-Language", accept)
		if cookies != "" {
			request.Header.Set("Cookie", cookies)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		var body struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: %v (%s)", path, err, recorder.Body.String())
		}
		return body.Error.Message
	}
	for accept, want := range map[string]string{
		"":                "Not signed in.",
		"de-CH,de;q=0.9":  "Nicht eingeloggt.",
		"fr":              "Vous n'êtes pas connecté.",
		"pt-BR,\"><b>;q=": "Not signed in.",
	} {
		if got := message("", accept, "/admin/api/v1/auth/me"); got != want {
			t.Errorf("Accept-Language %q: %q, want %q", accept, got, want)
		}
	}

	cookies, _ := loginAs(t, handler, "admin", "Korrekt-Pferd-42-Batterie!")
	const missing = "/admin/api/v1/classes/999999"
	if got := message(cookies, "de", missing); got != "Not found." {
		t.Errorf("English user: %q", got)
	}
	if _, err := db.Pool.Exec(db.Ctx, "UPDATE users SET language = 'it' WHERE id = $1", user.ID); err != nil {
		t.Fatal(err)
	}
	if got := message(cookies, "de", missing); got != "Non trovato." {
		t.Errorf("Italian user: %q", got)
	}
}
