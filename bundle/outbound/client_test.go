package outbound

import (
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestOriginPolicy(t *testing.T) {
	request := func(raw string) *http.Request {
		t.Helper()
		req, err := http.NewRequest("GET", raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		return req
	}
	first := request("https://service.example/path")
	via := []*http.Request{first}
	if err := SameOriginRedirect(request("https://SERVICE.example:443/next"), via); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"https://other.example", "https://service.example:444", "http://service.example", "https://name@service.example"} {
		if err := SameOriginRedirect(request(raw), via); err == nil {
			t.Fatal(raw)
		}
	}
	client := PublicClient(time.Second)
	for _, raw := range []string{"https://localhost./", "https://app.internal/", "http://other.example/", "https://[::1]/"} {
		if err := client.CheckRedirect(request(raw), via); err == nil {
			t.Fatal(raw)
		}
	}
	next := request("https://cdn.example/file")
	next.Header.Set("X-API-Key", "private")
	next.Header.Set("Referer", first.URL.String())
	first.Header.Set("Accept", "image/png")
	if err := client.CheckRedirect(next, via); err != nil || len(next.Header) != 1 || next.Header.Get("Accept") != "image/png" {
		t.Fatal(err, next.Header)
	}
	first.Method = "POST"
	if err := client.CheckRedirect(next, via); err == nil {
		t.Fatal("redirected POST")
	}
}

func TestPrivateAddressRejectedBeforeConnect(t *testing.T) {
	client := PublicClient(time.Second)
	defer client.CloseIdleConnections()
	_, err := client.Get("http://127.0.0.1/") //nolint:bodyclose // refused before a response exists
	if !errors.Is(err, errDestination) {
		t.Fatal(err)
	}
}
