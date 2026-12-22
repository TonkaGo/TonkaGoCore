package bundlehost

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/internal/bundleaccess"
	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
	"github.com/TonkaGo/TonkaGoCore/internal/store"
	"github.com/TonkaGo/TonkaGoCore/internal/store/dbtest"
)

const setupSchema = `{
	"classes": [{"key": "demo_order", "name": "DemoOrder", "group_name": "Demo", "icon": "sell", "definition": {"fields": [
		{"name": "title", "type": "input"},
		{"name": "status", "type": "select", "options_provider": "demo_states"},
		{"name": "lines", "type": "fieldcollection", "options": ["demo_line"]}]}}],
	"fieldcollections": [{"key": "demo_line", "title": "Line", "group_name": "Demo", "fields": {"fields": [{"name": "product", "type": "input"}]}}],
	"selectoptions": [{"key": "demo_states", "title": "States", "group_name": "Demo", "options": [{"value": "open", "label": "Open"}]}]
}`

func TestBundleSchemaInstallAndRemove(t *testing.T) {
	db := dbtest.New(t)
	queries := db.Queries()
	classes := service.NewClassServiceWithMigration(store.NewObjectClasses(queries), store.NewObjects(db.Pool, queries))
	host := &Host{
		classes: classes, collections: service.NewFieldCollectionService(store.NewFieldCollections(queries)),
		options: service.NewSelectOptionService(store.NewSelectOptions(queries)),
		objects: service.NewObjectService(store.NewObjects(db.Pool, queries), store.NewVersions(queries), store.NewObjectClasses(queries)),
	}
	var schema bundle.Schema
	if err := json.Unmarshal([]byte(setupSchema), &schema); err != nil {
		t.Fatal(err)
	}
	system := bundleaccess.System("setup")
	editor := bundleaccess.FromUser(core.UserAccess{UserID: 7})
	if err := host.InstallSchema(t.Context(), editor, schema); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("install without the right: %v", err)
	}
	for range 2 { // the second run changes nothing
		if err := host.InstallSchema(t.Context(), system, schema); err != nil {
			t.Fatal(err)
		}
	}
	class, err := classes.ByKey(t.Context(), "demo_order")
	if err != nil || class == nil || class.GroupName != "Demo" {
		t.Fatalf("class = %+v, %v", class, err)
	}

	// The operator adds a field; a later version of the bundle, too.
	admin := core.UserAccess{IsAdmin: true}
	own := `{"fields": [{"name": "title", "type": "input", "required": true}, {"name": "own", "type": "input"}]}`
	if _, err := classes.Update(t.Context(), admin, class.ID, []byte(own), true); err != nil {
		t.Fatal(err)
	}
	if err := host.InstallSchema(t.Context(), system, schema); err != nil {
		t.Fatal(err)
	}
	class, _ = classes.ByKey(t.Context(), "demo_order")
	definition := string(class.Definition)
	for _, want := range []string{`"own"`, `"status"`, `"lines"`, `"required": true`} {
		if !strings.Contains(definition, want) {
			t.Errorf("definition lacks %s: %s", want, definition)
		}
	}

	object, err := host.CreateObject(t.Context(), system, bundle.NewObject{Key: "one", ClassKey: "demo_order", Data: map[string]any{"title": "One"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := host.RemoveSchema(t.Context(), editor, schema); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("remove without the right: %v", err)
	}
	if err := host.RemoveSchema(t.Context(), system, schema); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("remove with objects: %v", err)
	}
	if err := host.DeleteObject(t.Context(), system, object.ID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := host.RemoveSchema(t.Context(), system, schema); err != nil {
			t.Fatal(err)
		}
	}
	if class, _ := classes.ByKey(t.Context(), "demo_order"); class != nil {
		t.Error("class still there")
	}
}
