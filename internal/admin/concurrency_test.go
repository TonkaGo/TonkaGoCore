package admin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/cache"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/web"
)

// This fixture has no configurable target: it only uses the local test handler
// and the private database created by testState.
func TestConcurrentEditors(t *testing.T) {
	h, auth, db, state := testState(t)
	large := os.Getenv("TONKAGO_TEST_LOAD") == "1"
	users := 2
	if large {
		users = 50
	}
	cookies, tokens := make([]string, users), make([]string, users)
	const password = "Local-Editors-Only-42!"
	for i := range users {
		name := fmt.Sprintf("writer%d", i)
		if _, err := auth.CreateUser(db.Ctx, name, name+"@example.test", password, name, true); err != nil {
			t.Fatal(err)
		}
		cookies[i], tokens[i] = loginAs(t, h, name, password)
	}
	call := func(i int, method, path string, data any) int {
		code, _ := apiRequest(t, h, cookies[i], method, "/admin/api/v1/"+path, tokens[i], data)
		return code
	}
	code, body := apiRequest(t, h, cookies[0], "POST", "/admin/api/v1/documents", tokens[0], map[string]any{"parent_id": 1, "site_id": 1, "key": "overlap", "type": "document", "language": "de"})
	if code != 201 {
		t.Fatal(code, body)
	}
	id := int(apiMap(t, body)["id"].(float64))
	doc := "documents/" + itoa(id)
	lock := "elements/document/" + itoa(id) + "/editlock"
	compete := func(label string, write func(int) int) int {
		codes := make([]int, users)
		burst(t, label, users, func(i int) error { codes[i] = write(i); return nil })
		winner := -1
		for i, c := range codes {
			if c == 200 && winner < 0 {
				winner = i
			} else if c != 409 {
				t.Fatalf("%s: expected one success and conflicts, got %v", label, codes)
			}
		}
		if winner < 0 {
			t.Fatal(label, codes)
		}
		return winner
	}
	winner := compete("acquire", func(i int) int { return call(i, "POST", lock, nil) })
	data := func(i int) any {
		return map[string]any{"editables": []any{map[string]any{"type": "input", "name": "title", "data": map[string]any{"text": itoa(i)}}}}
	}
	for _, op := range []string{"/save", "/publish"} {
		if w := compete(op, func(i int) int { return call(i, "POST", doc+op, data(i)) }); w != winner {
			t.Fatal("wrong writer", w)
		}
	}
	if _, err := db.Pool.Exec(db.Ctx, "UPDATE element_locks SET expires_at=now()-interval '1 second' WHERE element_id=$1", id); err != nil {
		t.Fatal(err)
	}
	if c := call((winner+1)%users, "POST", lock, nil); c != 200 {
		t.Fatal("expired lock", c)
	}
	if c := call(winner, "POST", doc+"/save", data(winner)); c != 409 {
		t.Fatal("old tab", c)
	}
	rows, err := state.Documents.ListEditablesPublished(db.Ctx, int64(id))
	var title struct {
		Text string `json:"text"`
	}
	if err != nil || len(rows) != 1 || json.Unmarshal(rows[0].Data, &title) != nil || title.Text != itoa(winner) {
		t.Fatalf("published content after handover: %v, %v", rows, err)
	}
	classes := service.NewClassService(store.NewObjectClasses(db.Queries()))
	if _, err := classes.Create(db.Ctx, core.UserAccess{IsAdmin: true}, "entry", "Entry", []byte(`{"fields":[{"name":"title","type":"input"}]}`)); err != nil {
		t.Fatal(err)
	}
	code, body = apiRequest(t, h, cookies[0], "POST", "/admin/api/v1/objects", tokens[0], map[string]any{"kind": "object", "key": "item", "class": "Entry", "data": map[string]any{"title": "first"}})
	if code != 201 {
		t.Fatal(code, body)
	}
	obj := "objects/" + itoa(int(apiMap(t, body)["id"].(float64)))
	objectWinner := compete("object", func(i int) int {
		return call(i, "PUT", obj, map[string]any{"base_version": 1, "data": map[string]any{"title": itoa(i)}})
	})
	objectLock := "elements/object/" + itoa(int(apiMap(t, body)["id"].(float64))) + "/editlock"
	if c := call(0, "POST", objectLock, nil); c != 200 {
		t.Fatal("object lock", c)
	}
	if c := call(1, "DELETE", obj, nil); c != 409 {
		t.Fatal("delete during edit", c)
	}
	// Read the persisted draft from another session after all writers finish.
	reader := (objectWinner + 1) % users
	code, body = apiRequest(t, h, cookies[reader], "GET", "/admin/api/v1/"+obj, tokens[reader], nil)
	if code != 200 {
		t.Fatal("object missing", code)
	}
	if got := apiMap(t, apiMap(t, body)["working_data"])["title"]; got != itoa(objectWinner) {
		t.Fatalf("stored object title = %v, want winning writer %d", got, objectWinner)
	}
	// Two different folders with the same name cannot both occupy one destination.
	var left, right, destination int
	for i, key := range []string{"left", "right", "destination"} {
		var parent int
		if err := db.Pool.QueryRow(db.Ctx, "INSERT INTO documents(site_id,parent_id,key,path,type) VALUES(1,1,$1,$2,'folder') RETURNING id", key, "/"+key).Scan(&parent); err != nil {
			t.Fatal(err)
		}
		if i == 2 {
			destination = parent
			continue
		}
		var child int
		if err := db.Pool.QueryRow(db.Ctx, "INSERT INTO documents(site_id,parent_id,key,path,type) VALUES(1,$1,'same',$2,'folder') RETURNING id", parent, "/"+key+"/same").Scan(&child); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			left = child
		} else {
			right = child
		}
	}
	var results [2]int
	burst(t, "move", 2, func(i int) error {
		results[i] = call(i, "POST", "documents/"+itoa([]int{left, right}[i])+"/move", map[string]int{"parent_id": destination})
		return nil
	})
	slices.Sort(results[:])
	if results != [2]int{200, 409} {
		t.Fatalf("move results: %v", results)
	}
	var intact int
	if err := db.Pool.QueryRow(db.Ctx, "SELECT count(*) FROM documents c JOIN documents p ON p.id=c.parent_id WHERE c.id IN ($1,$2) AND c.path=p.path||'/same'", left, right).Scan(&intact); err != nil || intact != 2 {
		t.Fatal("moved tree", intact, err)
	}
	if c := call(0, "POST", "elements/document/"+itoa(left)+"/editlock", nil); c != 200 {
		t.Fatal(c)
	}
	if c := call(1, "DELETE", "documents/"+itoa(left), nil); c != 409 {
		t.Fatal("delete edited document", c)
	}
	if !large {
		return
	}
	if _, err := db.Pool.Exec(db.Ctx, `
 INSERT INTO documents(site_id,key,path,type,published) SELECT 1,'d'||i,'/d'||i,'document',true FROM generate_series(1,10000)i;
 INSERT INTO assets(filename,path,type) SELECT 'a'||i,'/a'||i,'image' FROM generate_series(1,20000)i;
 INSERT INTO objects(key,path,type,class_id,published) SELECT 'o'||i,'/o'||i,'object',c.id,true FROM object_classes c CROSS JOIN generate_series(1,50000)i WHERE c.key='entry';
 INSERT INTO studio_translations(key,language,text) SELECT 'qa.'||i,code,'example' FROM studio_languages CROSS JOIN generate_series(1,20000)i;
 `); err != nil {
		t.Fatal(err)
	}
	if c := call(0, "PUT", "sites/1", map[string]any{"root_document_id": id, "domains": []string{"load.example"}}); c != 200 {
		t.Fatal(c)
	}
	for _, check := range []struct {
		query string
		want  int
	}{
		{"SELECT count(*) FROM documents WHERE path ~ '^/d[0-9]+$'", 10000},
		{"SELECT count(*) FROM assets WHERE type='image'", 20000},
		{"SELECT count(*) FROM objects WHERE path ~ '^/o[0-9]+$'", 50000},
		{"SELECT count(*) FROM studio_translations WHERE key LIKE 'qa.%'", 100000},
	} {
		var count int
		if err := db.Pool.QueryRow(db.Ctx, check.query).Scan(&count); err != nil || count != check.want {
			t.Fatal(check.query, count, err)
		}
	}
	for _, n := range []int{5, 20, 50} {
		burst(t, "studio", n, func(i int) error {
			if c := call(i, "GET", doc, nil); c != 200 {
				return fmt.Errorf("document %d", c)
			}
			return nil
		})
	}
	engine, err := render.LoadTemplateEngine(fstest.MapFS{
		"site/layout.html":            &fstest.MapFile{Data: []byte(`{{ template "content" . }}`)},
		"site/documents/default.html": &fstest.MapFile{Data: []byte(`{{define "content"}}ready{{end}}`)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	state.Cache = cache.NewMemory()
	defer func() { _ = state.Cache.Close() }()
	state.Config.SSRCacheTTL = 60
	public := web.Router(state, render.NewThemeResolverFromEngine(engine))
	get := func(i int) error {
		rec := httptest.NewRecorder()
		public.ServeHTTP(rec, httptest.NewRequest("GET", "http://load.example/", nil))
		if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte("ready")) || i >= 0 && rec.Header().Get("X-Tonkago-Cache") != "hit" {
			return fmt.Errorf("page %d %q %s", rec.Code, rec.Header().Get("X-Tonkago-Cache"), rec.Body.String())
		}
		return nil
	}
	if err := get(-1); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{10, 50, 100, 250, 500} {
		burst(t, "frontend", n, get)
	}
	burst(t, "dynamic", 20, func(i int) error {
		rec := httptest.NewRecorder()
		public.ServeHTTP(rec, httptest.NewRequest("GET", "http://load.example/?dynamic=1", nil))
		if rec.Code != 200 || !bytes.Contains(rec.Body.Bytes(), []byte("ready")) || rec.Header().Get("X-Tonkago-Cache") == "hit" {
			return fmt.Errorf("dynamic status %d", rec.Code)
		}
		return nil
	})
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1200, 800))); err != nil {
		t.Fatal(err)
	}
	access := core.UserAccess{IsAdmin: true}
	asset, err := state.Assets.Upload(db.Ctx, access, 1, nil, "load.png", bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	burst(t, "thumbnails", 20, func(i int) error {
		_, _, reader, err := state.Assets.Thumbnail(db.Ctx, access, asset.ID, core.ThumbnailConfig{Name: "load", Width: 300 + i, Height: 200, Mode: "focus", Format: "jpeg", Quality: 82})
		if err != nil {
			return err
		}
		defer func() { _ = reader.Close() }()
		cfg, _, err := image.DecodeConfig(reader)
		if err != nil || cfg.Width != 300+i {
			return fmt.Errorf("invalid thumbnail %d: %v", i, err)
		}
		return nil
	})
	ctx, cancel := context.WithCancel(db.Ctx)
	cancel()
	if _, err := state.Documents.GetPublishedByPath(ctx, "/overlap"); err == nil {
		t.Fatal("cancelled read")
	}
	if err := get(0); err != nil {
		t.Fatal(err)
	}
	t.Logf("pool max=%d waits=%d", db.Pool.Stat().MaxConns(), db.Pool.Stat().EmptyAcquireCount())
}

func burst(t *testing.T, label string, n int, run func(int) error) {
	t.Helper()
	var wg sync.WaitGroup
	gate := make(chan struct{})
	durations := make([]time.Duration, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-gate
			start := time.Now()
			if err := run(i); err != nil {
				t.Errorf("%s: %v", label, err)
			}
			durations[i] = time.Since(start)
		}()
	}
	close(gate)
	wg.Wait()
	slices.Sort(durations)
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	t.Logf("%s n=%d p50=%s p95=%s max=%s heapMiB=%d", label, n, durations[(n-1)/2], durations[(95*n+99)/100-1], durations[n-1], mem.HeapAlloc>>20)
	if t.Failed() {
		t.FailNow()
	}
}

func TestSameAccountDocumentTabs(t *testing.T) {
	h, auth, db, _ := testState(t)
	const password = "Local-Editors-Only-42!"
	if _, err := auth.CreateUser(db.Ctx, "tabs", "tabs@example.test", password, "Tabs", true); err != nil {
		t.Fatal(err)
	}
	cookie, token := loginAs(t, h, "tabs", password)
	call := func(method, path string, data any) (int, any) {
		return apiRequest(t, h, cookie, method, "/admin/api/v1/documents"+path, token, data)
	}
	c, b := call("POST", "", map[string]any{"parent_id": 1, "site_id": 1, "key": "tabs", "type": "document", "language": "de"})
	if c != 201 {
		t.Fatal(c, b)
	}
	path := "/" + itoa(int(apiMap(t, b)["id"].(float64)))
	read := func() map[string]any {
		c, b := call("GET", path+"?editables=working", nil)
		if c != 200 {
			t.Fatal(c, b)
		}
		return apiMap(t, b)
	}
	base := read()["base_version"]
	if base == nil || read()["base_version"] != base {
		t.Fatal(base)
	}
	payload := func(i int) map[string]any {
		return map[string]any{"base_version": base, "editables": []any{map[string]any{"type": "input", "name": "title", "data": map[string]any{"text": itoa(i)}}}}
	}
	codes := [2]int{}
	burst(t, "two tabs", 2, func(i int) error { codes[i], _ = call("POST", path+"/save", payload(i)); return nil })
	winner := slices.Index(codes[:], 200)
	if winner < 0 || codes[1-winner] != 409 {
		t.Fatal(codes)
	}
	for _, op := range []string{"save", "publish", "draft", "settings", "restore"} {
		method := "POST"
		if op == "draft" || op == "settings" {
			method = "PUT"
		}
		data := payload(1 - winner)
		if op == "restore" || op == "settings" {
			delete(data, "editables")
		}
		if op == "restore" {
			data["version"] = 1
		}
		if c, b := call(method, path+"/"+op, data); c != 409 {
			t.Fatal(op, c, b)
		}
	}
	current := read()
	if current["base_version"] == base || current["editables"].([]any)[0].(map[string]any)["data"].(map[string]any)["text"] != itoa(winner) {
		t.Fatal(current)
	}
	base = current["base_version"]
	if c, b := call("POST", path+"/publish", payload(winner)); c != 200 {
		t.Fatal(c, b)
	}
}

// Simultaneous requests through the same handler must keep account permissions
// and logout state separate. All sessions belong to this in-process fixture.
func TestConcurrentSessionPermissions(t *testing.T) {
	h, auth, db := testHandler(t)
	password := "Fixture-" + t.Name() + "-42!"
	login := func(name string, admin bool) (string, string) {
		t.Helper()
		if _, err := auth.CreateUser(db.Ctx, name, name+"@example.test", password, name, admin); err != nil {
			t.Fatal(err)
		}
		return loginAs(t, h, name, password)
	}
	admin, token := login("owner", true)
	editor, _ := login("editor", false)
	const base = "/admin/api/v1/"
	check := func(adminStatus int) {
		t.Helper()
		burst(t, "session permissions", 12, func(i int) error {
			cookie, want := editor, 403
			if i%2 == 0 {
				cookie, want = admin, adminStatus
			}
			code, _ := apiRequest(t, h, cookie, "GET", base+"users", "", nil)
			if code != want {
				return fmt.Errorf("request %d returned %d, want %d", i, code, want)
			}
			return nil
		})
	}
	check(200)
	if code, _ := apiRequest(t, h, admin, "POST", base+"auth/logout", token, nil); code != 204 {
		t.Fatalf("logout returned %d", code)
	}
	check(401)
	if code, _ := apiRequest(t, h, editor, "GET", base+"auth/me", "", nil); code != 200 {
		t.Fatalf("independent editor session returned %d", code)
	}
}
