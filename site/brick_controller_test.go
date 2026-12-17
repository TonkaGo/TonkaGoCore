package site

import (
	"context"
	"encoding/json"
	"net/url"
	"testing"
)

func TestRunBrickSubmit(t *testing.T) {
	brick := BrickInstance{ID: "b1", Type: "signup", Data: map[string]any{
		"consent_text": "Ja",
		"confirmation": map[string]any{"type": "document", "id": json.Number("12")},
	}}
	request := DocumentFormRequest{Values: url.Values{"email": {" a@b.ch "}}}
	result, err := RunBrickSubmit(context.Background(), request, brick, func(c *BrickFormContext) error {
		if c.Field("email") != "a@b.ch" || c.Setting("consent_text") != "Ja" || c.Brick.ID != "b1" {
			t.Errorf("context values wrong: %q %q", c.Field("email"), c.Setting("consent_text"))
		}
		if kind, id, ok := c.SettingElement("confirmation"); !ok || kind != "document" || id != 12 {
			t.Errorf("element setting: %s %d %v", kind, id, ok)
		}
		c.Fail("consent", "fehlt")
		return nil
	})
	if err != nil || result.Errors["consent"] != "fehlt" {
		t.Fatalf("result: %+v %v", result, err)
	}
	if _, err := RunBrickSubmit(context.Background(), request, brick, nil); err == nil {
		t.Fatal("missing handler accepted")
	}
	if ValidBrickID("b1\"><script>") || !ValidBrickID("b1797522017376919") {
		t.Fatal("brick id check")
	}
}
