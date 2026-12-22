package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/TonkaGo/TonkaGoCore/internal/core/htmlsan"
)

// maxRichTextActionResponse bounds a buffered WYSIWYG action answer; the
// studio refuses replacements above 200k characters anyway.
const maxRichTextActionResponse = 1 << 20

// richTextActionResponse buffers a bundle answer so the host can sanitize
// it before the studio sees it.
type richTextActionResponse struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	overflow bool
}

func (r *richTextActionResponse) Header() http.Header { return r.header }

func (r *richTextActionResponse) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}

func (r *richTextActionResponse) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	if r.body.Len()+len(p) > maxRichTextActionResponse {
		r.overflow = true
		return len(p), nil
	}
	return r.body.Write(p)
}

// serveSanitizedRichTextAction runs a declared WYSIWYG action endpoint of a
// bundle and passes the "text" member of a successful JSON answer through
// the rich-text allowlist (htmlsan). Bundle HTML therefore never reaches
// the editor unsanitized, whatever the bundle or its upstream returns.
func serveSanitizedRichTextAction(w http.ResponseWriter, r *http.Request, next http.Handler) {
	recorded := &richTextActionResponse{header: http.Header{}}
	next.ServeHTTP(recorded, r)
	if recorded.status == 0 {
		recorded.status = http.StatusOK
	}
	if recorded.overflow {
		http.Error(w, "bundle response too large", http.StatusBadGateway)
		return
	}
	body := recorded.body.Bytes()
	if recorded.status >= 200 && recorded.status < 300 {
		var members map[string]json.RawMessage
		if err := json.Unmarshal(body, &members); err != nil || members == nil {
			http.Error(w, "invalid bundle response", http.StatusBadGateway)
			return
		}
		if raw, ok := members["text"]; ok {
			var text string
			if err := json.Unmarshal(raw, &text); err != nil {
				http.Error(w, "invalid bundle response", http.StatusBadGateway)
				return
			}
			clean, _ := json.Marshal(htmlsan.Sanitize(text))
			members["text"] = clean
		}
		encoded, err := json.Marshal(members)
		if err != nil {
			http.Error(w, "invalid bundle response", http.StatusBadGateway)
			return
		}
		body = encoded
		recorded.header.Set("Content-Type", "application/json; charset=utf-8")
	}
	for key, values := range recorded.header {
		w.Header()[key] = values
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(recorded.status)
	_, _ = w.Write(body)
}
