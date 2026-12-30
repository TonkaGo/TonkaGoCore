package bundlehost

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

func TestBundleHostEachObject(t *testing.T) {
	db := dbtest.New(t)
	queries := db.Queries()
	classes := service.NewClassServiceWithMigration(store.NewObjectClasses(queries), store.NewObjects(db.Pool, queries))
	host := &Host{
		objects:     service.NewObjectService(store.NewObjects(db.Pool, queries), store.NewVersions(queries), store.NewObjectClasses(queries)),
		classes:     classes,
		objectQuery: store.NewObjectQuery(queries),
	}
	system := bundleaccess.System("test")
	ctx := t.Context()
	if _, err := classes.Create(ctx, core.UserAccess{IsAdmin: true}, "Contact", "Contact", []byte(`{"name":"Contact","fields":[
		{"name":"email","type":"email"},{"name":"active","type":"checkbox"},{"name":"secret","type":"password"}]}`)); err != nil {
		t.Fatal(err)
	}
	// More than one page, every second one active.
	if _, err := db.Pool.Exec(ctx, `INSERT INTO objects (key, path, type, class_id, published, data)
		SELECT 'c' || n, '/c' || n, 'object', (SELECT id FROM object_classes WHERE name = 'Contact'), n % 2 = 0,
			jsonb_build_object('email', 'c' || n || '@example.test', 'active', n % 2 = 0, 'secret', 'hash') FROM generate_series(1, $1) AS n`, objectQueryPage+2); err != nil {
		t.Fatal(err)
	}
	collect := func(access bundle.Access, query bundle.ObjectQuery) []bundle.Object {
		t.Helper()
		var list []bundle.Object
		if err := host.EachObject(ctx, access, query, func(object bundle.Object) bool {
			list = append(list, object)
			return true
		}); err != nil {
			t.Fatal(err)
		}
		return list
	}
	all := collect(system, bundle.ObjectQuery{})
	if len(all) != objectQueryPage+2 || all[0].Data["email"] != "c1@example.test" {
		t.Fatalf("all = %d", len(all))
	}
	if secret, ok := all[0].Data["secret"]; ok && secret == "hash" {
		t.Fatal("password hash reached the bundle")
	}
	published := true
	half := (objectQueryPage + 2) / 2
	if got := len(collect(system, bundle.ObjectQuery{Published: &published})); got != half {
		t.Errorf("published = %d, want %d", got, half)
	}
	if got := len(collect(system, bundle.ObjectQuery{Data: json.RawMessage(`{"active": true}`)})); got != half {
		t.Errorf("active = %d, want %d", got, half)
	}
	if got := collect(system, bundle.ObjectQuery{IDs: []int64{all[4].ID}, WithoutData: true}); len(got) != 1 || got[0].Path != "/c5" || got[0].Data != nil {
		t.Errorf("by id = %+v", got)
	}
	if got := len(collect(bundleaccess.FromUser(core.UserAccess{UserID: 7}), bundle.ObjectQuery{})); got != 0 {
		t.Errorf("a user without rights sees %d objects", got)
	}
	if err := host.EachObject(ctx, system, bundle.ObjectQuery{Data: json.RawMessage(`[1]`)}, nil); !errors.Is(err, core.ErrInvalid) {
		t.Errorf("bad filter = %v", err)
	}

	class, err := classes.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range class {
		if item.Name != "Contact" {
			continue
		}
		detail, err := host.ClassDetail(ctx, system, item.ID)
		if err != nil || len(detail.Fields) != 3 || detail.Fields[0].Type != "email" {
			t.Errorf("class = %+v, %v", detail, err)
		}
		limited := bundleaccess.FromUser(core.UserAccess{UserID: 7, AllowedClasses: []string{"other"}})
		if _, err := host.ClassDetail(ctx, limited, item.ID); !errors.Is(err, bundle.ErrForbidden) {
			t.Errorf("class outside the whitelist = %v", err)
		}
	}
}

func TestAllowClientLimitsPerAddress(t *testing.T) {
	db := dbtest.New(t)
	state := &service.AppState{
		Config:     service.Config{SessionSecret: strings.Repeat("a", 64), FormRateLimit: 2, FormRateWindow: 60},
		FormLimits: store.NewFormRateLimits(db.Queries()),
	}
	wait := func(address string) time.Duration {
		t.Helper()
		request := httptest.NewRequest("POST", "/", nil).WithContext(t.Context())
		request.RemoteAddr = address
		until, err := state.AllowClient(request)
		if err != nil {
			t.Fatal(err)
		}
		return until
	}
	if wait("192.0.2.1:1") != 0 || wait("192.0.2.1:2") != 0 {
		t.Fatal("limited too early")
	}
	if wait("192.0.2.1:3") <= 0 {
		t.Fatal("third request was not limited")
	}
	if wait("192.0.2.2:1") != 0 {
		t.Fatal("another client was limited")
	}
}

// Only a trusted proxy may name the visitor.
func TestClientAddressTrustsOnlyTheProxy(t *testing.T) {
	state := &service.AppState{Config: service.Config{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}}
	host := New(state, nil, nil, nil, nil)
	for _, test := range []struct{ remote, forwarded, want string }{
		{"10.0.0.2:1", "192.0.2.7", "192.0.2.7"},
		{"10.0.0.2:1", "203.0.113.1, 192.0.2.7", "192.0.2.7"},
		{"10.0.0.2:1", "", "10.0.0.2"},
		{"192.0.2.9:1", "203.0.113.1", "192.0.2.9"},
		{"10.0.0.2:1", "nonsense", ""},
	} {
		request := httptest.NewRequest("GET", "/", nil)
		request.RemoteAddr = test.remote
		if test.forwarded != "" {
			request.Header.Set("X-Forwarded-For", test.forwarded)
		}
		address, err := host.ClientAddress(request)
		if test.want == "" {
			if err == nil {
				t.Errorf("%+v = %s, want an error", test, address)
			}
			continue
		}
		if err != nil || address.String() != test.want {
			t.Errorf("%+v = %s, %v", test, address, err)
		}
	}
}

func TestBundleHostAcceptsGoValues(t *testing.T) {
	host, system, _ := bundleHostFixtures(t)
	ctx := t.Context()
	if _, err := host.classes.Create(ctx, core.UserAccess{IsAdmin: true}, "Numbers", "Numbers", []byte(`{"name":"Numbers","fields":[
		{"name":"count","type":"number"},{"name":"items","type":"relations","allowed":["object"]}]}`)); err != nil {
		t.Fatal(err)
	}
	data := map[string]any{"count": 3, "items": []map[string]any{}}
	created, err := host.CreateObject(ctx, system, bundle.NewObject{Key: "n", ClassKey: "Numbers", Data: data})
	if err != nil {
		t.Fatal(err)
	}
	data["count"] = int64(4)
	data["items"] = []map[string]any{{"type": bundle.KindObject, "id": created.ID}}
	if err := host.UpdateObject(ctx, system, created.ID, data); err != nil {
		t.Fatal(err)
	}
	object, err := host.GetObject(ctx, system, created.ID)
	if err != nil || fmt.Sprint(object.Data["count"]) != "4" {
		t.Fatalf("object = %+v, %v", object, err)
	}
}
