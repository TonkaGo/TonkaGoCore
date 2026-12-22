package service_test

import (
	"encoding/json"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func TestParseObjectImportCSV(t *testing.T) {
	content := []byte("key;parent_path;published;sku;title.de;title.en;weight;active;tags\n" +
		"widget-a;;true;A-1;Widget;WidgetEN;2.5;yes;x|y\n" +
		"widget-b;;false;B-2;'=Ding;\"a;'=1+1\";3;no;\n")
	rows, err := service.ParseObjectImportCSV(content)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Key != "widget-a" || !rows[0].Published {
		t.Fatalf("parsed rows = %+v", rows)
	}
	title, _ := rows[0].Data["title"].(map[string]any)
	if title["de"] != "Widget" || title["en"] != "WidgetEN" {
		t.Fatalf("localized title = %#v", rows[0].Data["title"])
	}
	if protected, _ := rows[1].Data["title"].(map[string]any); protected["de"] != "=Ding" || protected["en"] != "a;=1+1" {
		t.Fatalf("texts of the export = %#v", protected)
	}
	if rows[0].Data["weight"] != "2.5" {
		t.Fatalf("weight stays a string before coercion: %#v", rows[0].Data["weight"])
	}
	if _, err := service.ParseObjectImportCSV([]byte("sku;title\nA-1;X\n")); err == nil {
		t.Fatal("missing key column must fail")
	}
}

func TestImportObjectsCreatesAndReportsPerRow(t *testing.T) {
	f := newFixtures(t)
	ctx := t.Context()
	mustClass(t, f, "ImportProduct", `{"fields":[
		{"name":"sku","type":"input","required":true},
		{"name":"weight","type":"number"},
		{"name":"active","type":"checkbox"},
		{"name":"tags","type":"multiselect","options":["x","y"]}
	]}`)
	content := []byte("key,published,sku,weight,active,tags\n" +
		"widget-a,true,A-1,2.5,yes,x|y\n" +
		"widget-b,false,B-2,3,no,\n" +
		"widget-a,false,A-3,1,true,x\n")
	rows, err := service.ParseObjectImportCSV(content)
	if err != nil {
		t.Fatal(err)
	}
	results, err := f.objects.ImportObjects(ctx, adminAccess(), f.userID, "importproduct", nil, rows)
	if err != nil {
		t.Fatal(err)
	}
	created, failed := 0, 0
	for _, result := range results {
		if result.Error != "" {
			failed++
		} else {
			created++
		}
	}
	if created != 2 || failed != 1 {
		t.Fatalf("import results created=%d failed=%d: %+v", created, failed, results)
	}
	obj, err := f.objects.GetByPath(ctx, adminAccess(), "/widget-a")
	if err != nil || obj == nil {
		t.Fatalf("imported object missing: %v", err)
	}
	if !obj.Published {
		t.Fatal("published=true row must be published")
	}
	var data map[string]any
	if err := json.Unmarshal(obj.Data, &data); err != nil {
		t.Fatal(err)
	}
	if data["weight"] != float64(2.5) || data["active"] != true {
		t.Fatalf("coerced import data = %#v", data)
	}
}
