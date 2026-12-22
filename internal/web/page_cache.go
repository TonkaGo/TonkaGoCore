package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

const pageCacheTimeout = 300 * time.Millisecond

func (s *SiteRenderer) readPageCache(ctx context.Context, key string) (string, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, pageCacheTimeout)
	defer cancel()
	return s.State.Cache.Get(ctx, key)
}

type warmKey struct{}
type warmRequest struct {
	document, site int64
	stored         bool
}

// A local render never forwards Studio credentials or contacts a domain.
type warmResponse struct{ header http.Header }

func (w warmResponse) Header() http.Header         { return w.header }
func (w warmResponse) Write(b []byte) (int, error) { return io.Discard.Write(b) }
func (w warmResponse) WriteHeader(int)             {}

func markStored(ctx context.Context) {
	if warm, _ := ctx.Value(warmKey{}).(*warmRequest); warm != nil {
		warm.stored = true
	}
}

// PageCacheInfo describes the saved version on the primary domain.
type PageCacheInfo struct {
	Mode      string     `json:"mode"`
	Reason    string     `json:"reason"`
	Generated *time.Time `json:"generated_at"`
	Stored    bool       `json:"stored"`
}

func (s *SiteRenderer) PageCache(ctx context.Context, d *core.Document, current *core.Site, warm bool) (PageCacheInfo, error) {
	info := PageCacheInfo{Mode: "automatic"}
	if d.StaticEnabled {
		info.Mode = "static"
		info.Generated = d.StaticGeneratedAt
	}
	stop := func(reason string) (PageCacheInfo, error) { info.Reason = reason; return info, nil }
	if !d.Published {
		return stop("unpublished")
	}
	host, ok := mainDomainOf(current)
	if !ok || current.ID != d.SiteID {
		return stop("domain")
	}
	path := d.Path
	if current.RootDocumentID != nil {
		root, err := s.State.Documents.DocumentPath(ctx, *current.RootDocumentID)
		if err != nil {
			return info, err
		}
		prefix := strings.TrimSuffix(root, "/")
		if path != prefix && !strings.HasPrefix(path, prefix+"/") {
			return stop("domain")
		}
		path = strings.TrimPrefix(path, prefix)
	}
	if path == "" {
		path = "/"
	}
	tmpl := documentTemplate(d)
	if s.State.DocumentControllers.HasFormResolved(current.Key, tmpl, d.Controller) {
		return stop("form")
	}
	if s.State.DocumentControllers.HasPageController(current.Key, tmpl, d.Controller) {
		return stop("controller")
	}
	rows, err := s.State.Documents.ListEditablesPublished(ctx, d.ID)
	if err != nil {
		return info, err
	}
	if len(s.brickForms(rows)) > 0 {
		return stop("form")
	}
	if s.State.Bricks != nil {
		_, bricks := service.ControllerEditableData(rows)
		for _, b := range bricks {
			if s.State.Bricks.Action(b.Type) != nil {
				return stop("brick")
			}
		}
	}
	if d.StaticEnabled && s.State.StaticPages == nil || !d.StaticEnabled && (s.State.Cache == nil || s.ssrTTL() <= 0) {
		return stop("disabled")
	}
	target := &warmRequest{document: d.ID, site: d.SiteID}
	u := url.URL{Scheme: "https", Host: host, Path: path}
	// Copy cancellation only. Studio session values must never enter public HTML.
	public, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	stopCancel := context.AfterFunc(ctx, cancel)
	defer stopCancel()
	req, err := http.NewRequestWithContext(context.WithValue(public, warmKey{}, target), http.MethodGet, u.String(), nil)
	if err != nil {
		return stop("domain")
	}
	if s.resolveRedirect(req, &current.ID, path) != nil {
		return stop("route")
	}
	if s.State.StaticRoutes != nil {
		route, _, err := s.State.StaticRoutes.Match(ctx, &current.ID, path)
		if err != nil {
			return info, err
		}
		if route != nil {
			return stop("route")
		}
	}
	if warm {
		s.document(warmResponse{make(http.Header)}, req)
		if !target.stored {
			return stop("skipped")
		}
		info.Stored = true
		now := time.Now()
		info.Generated = &now
	} else if !d.StaticEnabled {
		key := s.ssrCacheKey(req, current, path, d)
		if entry, ok, err := s.readPageCache(ctx, key); err == nil && ok {
			header, _, _ := strings.Cut(entry, " -->\n")
			var stamp pageStamp
			if json.Unmarshal([]byte(strings.TrimPrefix(header, "<!-- deps ")), &stamp) == nil {
				info.Generated = stamp.Generated
			}
		}
	}
	return info, nil
}
