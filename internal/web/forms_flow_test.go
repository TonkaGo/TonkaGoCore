package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

// A cookie saved before the end of a flow must not continue it.
func TestFinishedFlowCannotBeReplayed(t *testing.T) {
	db := dbtest.New(t)
	renderer := &SiteRenderer{State: &service.AppState{
		Config: service.Config{SessionSecret: webFlashSecret}, FormLimits: store.NewFormRateLimits(db.Queries()),
	}}
	security, err := renderer.formSecurity()
	if err != nil {
		t.Fatal(err)
	}
	read := func(flows map[string]int64, signed time.Time) map[string]int64 {
		value, err := security.SignFlows(flows, signed)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, "/", nil)
		request.AddCookie(&http.Cookie{Name: renderer.flowCookieName(), Value: value})
		return renderer.readFlowIDs(request)
	}
	flows, now := map[string]int64{"lead": 7, "other": 8}, time.Now()
	if got := read(flows, now); len(got) != 2 {
		t.Fatalf("running flows = %v", got)
	}
	renderer.writeFlows(db.Ctx, httptest.NewRecorder(), flows, map[string]int64{"lead": 0})
	if got := read(flows, now); len(got) != 1 || got["other"] != 8 {
		t.Fatalf("replayed flow = %v, want only the other one", got)
	}
	if got := read(map[string]int64{"lead": 9}, now); got["lead"] != 9 {
		t.Fatalf("new object of the same flow = %v", got)
	}
	if got := read(flows, now.Add(5*time.Second)); len(got) != 2 {
		t.Fatalf("flow started again = %v", got)
	}
}
