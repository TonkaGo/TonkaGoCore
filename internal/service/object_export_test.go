package service_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func TestObjectMassExportCSV(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "ExportProbe", `{"fields":[{"name":"title","type":"input"},{"name":"weight","type":"number"}]}`)
	mustCreateObject(t, f, "exp-a", "ExportProbe", `{"title":"Alpha","weight":1.5}`)
	mustCreateObject(t, f, "exp-b", "ExportProbe", `{"title":"Beta","weight":2}`)

	csv, err := f.objects.ExportObjectsCSV(ctx, adminAccess(), core.ObjectGridFilter{ClassKey: "exportprobe"}, []string{"key", "title", "weight"})
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(csv), "\n")
	if len(lines) != 3 || lines[0] != "key,title,weight" {
		t.Fatalf("export lines = %q", lines)
	}
	if !strings.Contains(csv, "exp-a,Alpha,1.5") || !strings.Contains(csv, "exp-b,Beta,2") {
		t.Fatalf("export content:\n%s", csv)
	}
	if _, err := f.objects.ExportObjectsCSV(ctx, adminAccess(), core.ObjectGridFilter{ClassKey: "exportprobe"}, []string{"nope"}); err == nil {
		t.Fatal("unknown column must fail")
	}
	if _, err := f.objects.ExportObjectsCSV(ctx, noAccess(), core.ObjectGridFilter{}, []string{"key"}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("export without list right = %v, want forbidden", err)
	}
}

func TestObjectImportUpdateByID(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "ImportUpdate", `{"fields":[{"name":"title","type":"input"},{"name":"sku","type":"input"}]}`)
	existing := mustCreateObject(t, f, "upd-1", "ImportUpdate", `{"title":"Old","sku":"A1"}`)

	csv := "id,title\n" + strings.TrimSpace(json.Number(strconvInt(existing.ID)).String()) + ",New\n999999,Ghost\n"
	rows, err := service.ParseObjectImportCSV([]byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	results, err := f.objects.ImportObjects(ctx, adminAccess(), f.userID, "importupdate", nil, rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].Action != "updated" || results[0].Error != "" {
		t.Fatalf("update results = %+v", results)
	}
	if results[1].Error == "" {
		t.Fatalf("unknown id row must fail: %+v", results[1])
	}
	obj, err := f.objects.GetByPath(ctx, adminAccess(), "/upd-1")
	if err != nil || obj == nil {
		t.Fatalf("updated object missing: %v", err)
	}
	var data map[string]any
	if err := json.Unmarshal(obj.Data, &data); err != nil {
		t.Fatal(err)
	}
	if data["title"] != "New" || data["sku"] != "A1" {
		t.Fatalf("merged data = %#v, want title=New sku preserved", data)
	}
}

func strconvInt(id int64) json.Number {
	return json.Number(strings.TrimSpace(strings.Repeat("", 0) + formatInt(id)))
}

func formatInt(id int64) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.TrimSpace(" "+intToString(id)+" "), " ", ""))
}

func intToString(id int64) string {
	if id == 0 {
		return "0"
	}
	neg := id < 0
	if neg {
		id = -id
	}
	digits := []byte{}
	for id > 0 {
		digits = append([]byte{byte('0' + id%10)}, digits...)
		id /= 10
	}
	if neg {
		return "-" + string(digits)
	}
	return string(digits)
}
