package admin_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testPicture(width, height int) image.Image {
	picture := image.NewPaletted(image.Rect(0, 0, width, height), color.Palette{color.Black, color.White})
	for x := range width {
		picture.SetColorIndex(x, height/2, 1)
	}
	return picture
}

func TestOwnProfilePicture(t *testing.T) {
	handler, auth, db, _ := testState(t)
	const password = "Korrekt-Pferd-42-Batterie!"
	admin, err := auth.CreateUser(db.Ctx, "admin", "admin@example.com", password, "Admin", true)
	if err != nil {
		t.Fatal(err)
	}
	other, err := auth.CreateUser(db.Ctx, "bob", "bob@example.com", password, "Bob", false)
	if err != nil {
		t.Fatal(err)
	}
	call := func(cookie, method, path, token string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, "/admin/api/v1"+path, bytes.NewReader(body))
		if cookie != "" {
			request.Header.Set("Cookie", cookie)
		}
		if token != "" {
			request.Header.Set("X-CSRF-Token", token)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}
	encode := func(write func(*bytes.Buffer) error) []byte {
		t.Helper()
		var out bytes.Buffer
		if err := write(&out); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	// A picture with a script behind its last byte (polyglot file).
	const payload = "<script>alert(1)</script><?php system($_GET[0]); ?>"
	photo := append(encode(func(out *bytes.Buffer) error { return jpeg.Encode(out, testPicture(900, 600), nil) }), payload...)
	own := fmt.Sprintf("/users/%d/avatar", admin.ID)

	if code := call("", http.MethodPut, "/auth/me/avatar", "", photo).Code; code != http.StatusForbidden {
		t.Fatalf("anonymous upload = %d", code)
	}
	if code := call("", http.MethodGet, own, "", nil).Code; code != http.StatusUnauthorized {
		t.Fatalf("anonymous picture = %d", code)
	}
	cookie, token := loggedInAPISession(t, handler)
	if code := call(cookie, http.MethodPut, "/auth/me/avatar", "", photo).Code; code != http.StatusForbidden {
		t.Fatalf("upload without CSRF token = %d", code)
	}
	if code := call(cookie, http.MethodGet, own, "", nil).Code; code != http.StatusNotFound {
		t.Fatalf("no picture yet = %d", code)
	}
	if answer := call(cookie, http.MethodPut, "/auth/me/avatar", token, photo); answer.Code != http.StatusOK || !strings.Contains(answer.Body.String(), `"avatar":"`) {
		t.Fatalf("upload = %d %s", answer.Code, answer.Body)
	}

	stored := call(cookie, http.MethodGet, own, "", nil)
	config, format, err := image.DecodeConfig(bytes.NewReader(stored.Body.Bytes()))
	if err != nil || format != "png" || config.Width != 256 || config.Height != 256 {
		t.Fatalf("stored picture = %s %dx%d, %v", format, config.Width, config.Height, err)
	}
	if bytes.Contains(stored.Body.Bytes(), []byte("script")) || bytes.Contains(stored.Body.Bytes(), []byte("php")) {
		t.Fatal("the stored picture keeps bytes of the upload")
	}
	for name, want := range map[string]string{
		"Content-Type": "image/png", "X-Content-Type-Options": "nosniff",
		"Content-Security-Policy": "sandbox; default-src 'none'", "Cache-Control": "private, no-store",
	} {
		if got := stored.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if me := call(cookie, http.MethodGet, "/auth/me", "", nil).Body.String(); strings.Contains(me, `"avatar":""`) || !strings.Contains(me, `"avatar":"`) {
		t.Fatalf("me = %s", me)
	}

	huge := encode(func(out *bytes.Buffer) error { return png.Encode(out, testPicture(4097, 1)) })
	cut := encode(func(out *bytes.Buffer) error { return png.Encode(out, testPicture(300, 300)) })
	for name, test := range map[string]struct {
		upload []byte
		want   int
	}{
		"svg":             {[]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="9" height="9"><script>alert(1)</script></svg>`), http.StatusBadRequest},
		"html":            {[]byte("<html><script>alert(1)</script></html>"), http.StatusBadRequest},
		"program":         {append([]byte("MZ"), make([]byte, 512)...), http.StatusBadRequest},
		"only a header":   {[]byte("\x89PNG\r\n\x1a\n" + payload), http.StatusBadRequest},
		"cut off":         {cut[:len(cut)-40], http.StatusBadRequest},
		"too many pixels": {huge, http.StatusBadRequest},
		"empty":           {nil, http.StatusBadRequest},
		"too large":       {make([]byte, 5<<20+1), http.StatusRequestEntityTooLarge},
		"gif":             {encode(func(out *bytes.Buffer) error { return gif.Encode(out, testPicture(40, 90), nil) }), http.StatusOK},
	} {
		if answer := call(cookie, http.MethodPut, "/auth/me/avatar", token, test.upload); answer.Code != test.want {
			t.Errorf("%s = %d %s, want %d", name, answer.Code, answer.Body, test.want)
		}
	}

	// Others see a picture only with the right to manage users.
	login := httptest.NewRequest(http.MethodPost, "/admin/api/v1/auth/login", strings.NewReader(`{"username":"bob","password":"`+password+`"}`))
	login.Header.Set("Content-Type", "application/json")
	signedIn := httptest.NewRecorder()
	handler.ServeHTTP(signedIn, login)
	var session struct {
		Token string `json:"csrf_token"`
	}
	if err := json.Unmarshal(signedIn.Body.Bytes(), &session); err != nil || session.Token == "" {
		t.Fatalf("login of bob = %d %s", signedIn.Code, signedIn.Body)
	}
	bobCookie, bobToken := responseCookies(t, signedIn.Result()), session.Token
	if code := call(bobCookie, http.MethodGet, own, "", nil).Code; code != http.StatusForbidden {
		t.Fatalf("picture of another user = %d", code)
	}
	if code := call(bobCookie, http.MethodPut, "/auth/me/avatar", bobToken, photo).Code; code != http.StatusOK {
		t.Fatalf("upload of a user without rights = %d", code)
	}
	if code := call(cookie, http.MethodGet, fmt.Sprintf("/users/%d/avatar", other.ID), "", nil).Code; code != http.StatusOK {
		t.Fatalf("administrator reads = %d", code)
	}

	if code := call(cookie, http.MethodDelete, "/auth/me/avatar", "", nil).Code; code != http.StatusForbidden {
		t.Fatalf("delete without CSRF token = %d", code)
	}
	if code := call(cookie, http.MethodDelete, "/auth/me/avatar", token, nil).Code; code != http.StatusNoContent {
		t.Fatalf("delete = %d", code)
	}
	if code := call(cookie, http.MethodGet, own, "", nil).Code; code != http.StatusNotFound {
		t.Fatalf("deleted picture = %d", code)
	}
}
