package mail

import (
	"testing"
)

func TestRenderRFC822ASCII(t *testing.T) {
	raw := string(renderRFC822(Message{
		From: "from@example.com", To: []string{"to@example.com"},
		Subject: "Hello", HTMLBody: "<p>Hallo</p>",
	}))
	for _, want := range []string{
		"From: from@example.com",
		"To: to@example.com",
		"Subject: Hello",
		"Content-Type: text/html",
	} {
		if !contains(raw, want) {
			t.Fatalf("header %q missing in %q", want, raw)
		}
	}
}

func TestEncodeHeaderWord(t *testing.T) {
	if got := encodeHeaderWord("plain"); got != "plain" {
		t.Fatalf("ascii = %q", got)
	}
	if got := encodeHeaderWord("Grüße"); got != "=?utf-8?B?R3LDvMOfZQ==?=" {
		t.Fatalf("utf8 = %q", got)
	}
}

func contains(haystack, needle string) bool {
	return len(needle) > 0 && len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
