package tonkago

import (
	"strings"
	"testing"
)

func TestIntegrationValidateAcceptsSameOriginDeclaration(t *testing.T) {
	in := Integration{
		Tabs:           []TabSpec{{Kind: "ai-translate", Title: "Translate", Route: "/translate"}},
		ContextMenus:   []ElementActionSpec{{Key: "translate-page", Label: "Seite übersetzen", ActionEndpoint: "/actions/translate-page", OnlyKinds: []string{IntegrationKindDocument}}},
		WysiwygActions: []WysiwygActionSpec{{Key: "rewrite", Label: "Umschreiben", ActionEndpoint: "/actions/rewrite"}},
		FieldWidgets:   []FieldWidgetSpec{{FieldType: "demo_color", Widget: "select"}},
	}
	if err := in.Validate(); err != nil {
		t.Fatalf("valid integration rejected: %v", err)
	}
}

func TestIntegrationValidateRejectsForeignEndpoints(t *testing.T) {
	cases := []Integration{
		{Tabs: []TabSpec{{Kind: "x", Title: "X", Route: "https://evil.example/x"}}},
		{Tabs: []TabSpec{{Kind: "x", Title: "X", Route: "//evil.example/x"}}},
		{ContextMenus: []ElementActionSpec{{Key: "a", Label: "A", ActionEndpoint: "/../admin/users"}}},
		{WysiwygActions: []WysiwygActionSpec{{Key: "a", Label: "A", ActionEndpoint: "javascript:alert(1)"}}},
		{EditorActions: []ElementActionSpec{{Key: "a", Label: "A", ActionEndpoint: "/x#frag"}}},
	}
	for i, in := range cases {
		if err := in.Validate(); err == nil {
			t.Fatalf("case %d: foreign endpoint accepted", i)
		}
	}
}

func TestIntegrationValidateRejectsDuplicateKeysAndBadKinds(t *testing.T) {
	dup := Integration{ContextMenus: []ElementActionSpec{
		{Key: "a", Label: "A", ActionEndpoint: "/a"},
		{Key: "a", Label: "B", ActionEndpoint: "/b"},
	}}
	if err := dup.Validate(); err == nil {
		t.Fatal("duplicate action keys accepted")
	}
	badKind := Integration{ContextMenus: []ElementActionSpec{{Key: "a", Label: "A", ActionEndpoint: "/a", Kind: "user"}}}
	if err := badKind.Validate(); err == nil {
		t.Fatal("invalid element kind accepted")
	}
	badWidget := Integration{FieldWidgets: []FieldWidgetSpec{{FieldType: "x", Widget: "script"}}}
	if err := badWidget.Validate(); err == nil {
		t.Fatal("unknown widget kind accepted")
	}
}

func TestStudioModuleJSEscapesBundleKey(t *testing.T) {
	js := StudioModuleJS("ai</script><script>alert(1)", Integration{})
	if strings.Contains(js, "</script>") {
		t.Fatal("bundle key broke out of the script context")
	}
	if !strings.Contains(js, "invalid integration") {
		t.Fatalf("invalid key not refused: %q", js)
	}
}

func TestStudioModuleJSEscapesPayload(t *testing.T) {
	in := Integration{
		ContextMenus: []ElementActionSpec{{Key: "x", Label: "A </script>", ActionEndpoint: "/a"}},
	}
	js := StudioModuleJS("ai", in)
	if strings.Contains(js, "</script>") {
		t.Fatal("label broke out of the script context")
	}
	if !strings.Contains(js, "\\u003c/script\\u003e") {
		t.Fatalf("expected escaped payload, got: %s", js[:400])
	}
}

func TestSanitizeIntegrationHTMLStripsScripts(t *testing.T) {
	out := SanitizeIntegrationHTML(`<p onclick="alert(1)">Hi</p><script>alert(2)</script><a href="javascript:alert(3)">x</a>`)
	if strings.Contains(out, "script") || strings.Contains(out, "onclick") || strings.Contains(out, "javascript:") {
		t.Fatalf("unsafe HTML survived: %s", out)
	}
	if !strings.Contains(out, "<p>Hi</p>") {
		t.Fatalf("safe markup lost: %s", out)
	}
}

func TestIntegrationImageTools(t *testing.T) {
	valid := Integration{ImageTools: []ImageToolSpec{{
		Key: "ai-image", Label: "KI-Bearbeitung", ActionEndpoint: "/images/edit", Permission: "ai.manage",
		Presets: []ImageToolPreset{{Key: "remove-object", Label: "Objekt entfernen", NeedsMask: true}},
	}}}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid image tool refused: %v", err)
	}
	js := StudioModuleJS("ai", valid)
	if !strings.Contains(js, "registerImageTool") || !strings.Contains(js, `url.startsWith(base() + "/")`) {
		t.Fatalf("generated module lacks the image tool registration or preview check")
	}
	for name, tool := range map[string]ImageToolSpec{
		"foreign endpoint": {Key: "x", Label: "X", ActionEndpoint: "https://evil.example/edit"},
		"bad key":          {Key: "x y", Label: "X", ActionEndpoint: "/edit"},
		"bad preset":       {Key: "x", Label: "X", ActionEndpoint: "/edit", Presets: []ImageToolPreset{{Key: "", Label: "Y"}}},
		"bad permission":   {Key: "x", Label: "X", ActionEndpoint: "/edit", Permission: "a b"},
	} {
		if err := (Integration{ImageTools: []ImageToolSpec{tool}}).Validate(); err == nil {
			t.Errorf("%s: invalid image tool accepted", name)
		}
	}
}

func TestIntegrationAssetTextTools(t *testing.T) {
	valid := AssetTextToolSpec{Key: "ai-texts", Label: "Suggest texts", ActionEndpoint: "/assets/describe", Permission: "ai.content|ai.manage"}
	in := Integration{AssetTextTools: []AssetTextToolSpec{valid}}
	if err := in.Validate(); err != nil {
		t.Fatalf("valid tool refused: %v", err)
	}
	if js := StudioModuleJS("ai", in); !strings.Contains(js, "registerAssetTextTool") || !strings.Contains(js, "/assets/describe") {
		t.Error("the generated module lacks the tool")
	}
	if got := in.ForUser(func(key string) bool { return key == "ai.manage" }); len(got.AssetTextTools) != 1 {
		t.Error("an allowed tool was dropped")
	}
	if got := in.ForUser(func(string) bool { return false }); len(got.AssetTextTools) != 0 {
		t.Error("a tool without the right was kept")
	}
	for name, change := range map[string]func(*AssetTextToolSpec){
		"foreign endpoint": func(tool *AssetTextToolSpec) { tool.ActionEndpoint = "https://evil.example/x" },
		"bad key":          func(tool *AssetTextToolSpec) { tool.Key = "a b" },
		"no label":         func(tool *AssetTextToolSpec) { tool.Label = "" },
		"bad permission":   func(tool *AssetTextToolSpec) { tool.Permission = "a b" },
	} {
		tool := valid
		change(&tool)
		if (Integration{AssetTextTools: []AssetTextToolSpec{tool}}).Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestIntegrationForUserDropsForeignPermissions(t *testing.T) {
	in := Integration{
		ContextMenus:   []ElementActionSpec{{Key: "translate", Label: "Übersetzen", ActionEndpoint: "/t", Permission: "ai.translate"}},
		EditorActions:  []ElementActionSpec{{Key: "check", Label: "Prüfen", ActionEndpoint: "/c"}},
		WysiwygActions: []WysiwygActionSpec{{Key: "rewrite", Label: "Umschreiben", ActionEndpoint: "/r", Permission: "ai.content"}},
		DocumentPanels: []DocumentPanelSpec{{Key: "build", Label: "Bauen", ActionEndpoint: "/b", Permission: "ai.code"}},
		ImageTools:     []ImageToolSpec{{Key: "img", Label: "KI", ActionEndpoint: "/i", Permission: "ai.images"}},
		Nav:            []NavSpec{{Key: "n", Label: "N", Module: "m", Permission: "ai.providers"}},
	}
	if err := in.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	has := func(permission string) bool { return permission == "ai.images" || permission == "ai.content" }
	got := in.ForUser(has)
	if len(got.ContextMenus) != 0 || len(got.DocumentPanels) != 0 || len(got.Nav) != 0 {
		t.Fatalf("ForUser kept entries without permission: %+v", got)
	}
	if len(got.EditorActions) != 1 || len(got.WysiwygActions) != 1 || len(got.ImageTools) != 1 {
		t.Fatalf("ForUser dropped allowed entries: %+v", got)
	}
	js := StudioModuleJS("ai", got)
	if strings.Contains(js, "/b\"") || strings.Contains(js, "\"/t\"") {
		t.Fatalf("module still contains a hidden endpoint")
	}
	bad := Integration{Tabs: []TabSpec{{Kind: "x", Title: "X", Route: "/x", Permission: "bad key"}}}
	if bad.Validate() == nil {
		t.Fatal("invalid tab permission accepted")
	}
}

func TestIntegrationDocumentPanelGroups(t *testing.T) {
	in := Integration{DocumentPanels: []DocumentPanelSpec{
		{Key: "content", Label: "Inhalte", ActionEndpoint: "/a", Group: "ai-page", GroupLabel: "KI-Assistent", GroupIcon: "auto_awesome"},
		{Key: "code", Label: "Design & Code", ActionEndpoint: "/b", Mode: "page", Group: "ai-page"},
	}}
	if err := in.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	js := StudioModuleJS("ai", in)
	if !strings.Contains(js, "groupLabel: panel.group_label") || !strings.Contains(js, `"group":"ai-page"`) {
		t.Fatal("module misses the panel group")
	}
	bad := Integration{DocumentPanels: []DocumentPanelSpec{{Key: "x", Label: "X", ActionEndpoint: "/x", Group: "bad group"}}}
	if bad.Validate() == nil {
		t.Fatal("invalid group accepted")
	}
}
