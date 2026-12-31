package editables

// Brick manifest css/scripts: declared assets are part of the loaded
// type; invalid file names reject the brick (ARCHITECTURE.md
// §Erweiterbarkeit).

import (
	"testing"
)

func TestLoadAreaBricksReadsCSSAndScripts(t *testing.T) {
	dir := t.TempDir()
	writeBrick(t, dir, "teaser", `{"key":"teaser","label":"Teaser","css":["teaser.css"],"scripts":["teaser.js"],"fields":[{"name":"text","type":"input"}]}`, `<h3>{{ .text }}</h3>`)

	registry, err := LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	definition, ok := registry.Type("teaser")
	if !ok {
		t.Fatal("teaser not loaded")
	}
	if len(definition.CSS) != 1 || definition.CSS[0] != "teaser.css" {
		t.Fatalf("css %v", definition.CSS)
	}
	if len(definition.Scripts) != 1 || definition.Scripts[0] != "teaser.js" {
		t.Fatalf("scripts %v", definition.Scripts)
	}
}

func TestLoadAreaBricksRejectsInvalidAssetNames(t *testing.T) {
	dir := t.TempDir()
	writeBrick(t, dir, "evil", `{"key":"evil","label":"Evil","css":["../evil.css"],"fields":[{"name":"text","type":"input"}]}`, `<h3>{{ .text }}</h3>`)

	registry, err := LoadAreaBricks(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := registry.Type("evil"); ok {
		t.Fatal("brick with path traversal css accepted")
	}
}
