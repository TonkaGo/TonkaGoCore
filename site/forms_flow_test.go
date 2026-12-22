package site

import (
	"context"
	"net/url"
	"testing"

	"github.com/TonkaGo/TonkaGoCore/site/form"
)

type publishingObjects struct {
	fakeFormObjects
	published []int64
}

func (p *publishingObjects) Publish(_ context.Context, id int64) error {
	p.published = append(p.published, id)
	return nil
}

var (
	flowStep1 = form.New("lead-1").Flow("lead").
			Text("name", form.Required()).
			SaveObject("lead", "/Leads").Redirect("/anfrage/2")
	flowStep2 = form.New("lead-2").Flow("lead", form.RequireFlow("/anfrage/1")).
			Text("budget", form.Required()).Redirect("/anfrage/3")
	flowStep3 = form.New("lead-3").Flow("lead", form.RequireFlow("/anfrage/1"), form.PublishOnFinish()).
			Text("note").Redirect("/danke")
)

func flowRequest(values url.Values, objects FormObjects, flows map[string]FlowObject) *FormContext {
	return NewFormContext(context.Background(), DocumentFormRequest{
		DocumentID: 1, Path: "/anfrage", Language: "de", Values: values,
		Objects: objects, Guard: fakeGuard{}, Flows: flows,
	})
}

func TestFlowSteps(t *testing.T) {
	objects := &publishingObjects{}
	// Step 1 creates the object and starts the flow.
	c := flowRequest(url.Values{form.FieldForm: {"lead-1"}, "name": {"Ada"}}, objects, nil)
	if err := c.Handle(flowStep1); err != nil {
		t.Fatal(err)
	}
	result := c.Result()
	if len(objects.created) != 1 || result.Flows["lead"] != 99 || result.Redirect != "/anfrage/2" {
		t.Fatalf("step 1: %+v created=%d", result, len(objects.created))
	}

	// Step 2 updates the same (unpublished) object and keeps the flow.
	running := map[string]FlowObject{"lead": {ID: 99, Path: "/Leads/x", Data: map[string]any{"name": "Ada"}}}
	c = flowRequest(url.Values{form.FieldForm: {"lead-2"}, "budget": {"5000"}}, objects, running)
	if err := c.Handle(flowStep2); err != nil {
		t.Fatal(err)
	}
	result = c.Result()
	if objects.updated[99]["name"] != "Ada" || objects.updated[99]["budget"] != "5000" || result.Flows["lead"] != 99 {
		t.Fatalf("step 2: %+v updated=%v", result, objects.updated)
	}
	if len(objects.created) != 1 {
		t.Fatal("step 2 must not create another object")
	}

	// Step 3 publishes and ends the flow.
	c = flowRequest(url.Values{form.FieldForm: {"lead-3"}, "note": {"bis Freitag"}}, objects, running)
	if err := c.Handle(flowStep3); err != nil {
		t.Fatal(err)
	}
	result = c.Result()
	if id, ok := result.Flows["lead"]; !ok || id != 0 || len(objects.published) != 1 || objects.published[0] != 99 || result.Redirect != "/danke" {
		t.Fatalf("step 3: %+v published=%v", result, objects.published)
	}
}

func TestFlowRequiredWithoutRunningFlow(t *testing.T) {
	objects := &publishingObjects{}
	c := flowRequest(url.Values{form.FieldForm: {"lead-2"}, "budget": {"5000"}}, objects, nil)
	if err := c.Handle(flowStep2); err != nil {
		t.Fatal(err)
	}
	result := c.Result()
	if result.Redirect != "/anfrage/1" || result.Flash == "" || len(objects.updated) != 0 || len(objects.created) != 0 {
		t.Fatalf("expired flow: %+v", result)
	}

	page := NewContext(context.Background(), DocumentRequest{Path: "/anfrage/2"})
	if err := page.Form(flowStep2); err != nil {
		t.Fatal(err)
	}
	if target, _, ok := page.Response.RedirectTarget(); !ok || target != "/anfrage/1" {
		t.Fatalf("GET without flow must redirect to the start, got %q", target)
	}
	preview := NewContext(context.Background(), DocumentRequest{Path: "/anfrage/2", Preview: true})
	if err := preview.Form(flowStep2); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := preview.Response.RedirectTarget(); ok {
		t.Fatal("preview must not redirect")
	}

	running := map[string]FlowObject{"lead": {ID: 99, Data: map[string]any{"budget": "5000", "name": map[string]any{"de": "x"}}}}
	page = NewContext(context.Background(), DocumentRequest{Path: "/anfrage/2", Flows: running})
	if err := page.Form(flowStep2); err != nil {
		t.Fatal(err)
	}
	if uses := page.Response.Forms(); len(uses) != 1 || uses[0].Prefill["budget"] != "5000" {
		t.Fatalf("prefill from flow: %+v", uses)
	}
}

func TestOnErrorRedirects(t *testing.T) {
	definition := form.New("quiz").Text("answer", form.Required()).OnError("/fehler").Redirect("/ok")
	c := flowRequest(url.Values{form.FieldForm: {"quiz"}}, &publishingObjects{}, nil)
	if err := c.Handle(definition); err != nil {
		t.Fatal(err)
	}
	result := c.Result()
	if len(result.Errors) != 0 || result.Redirect != "/fehler" || result.Flash == "" {
		t.Fatalf("OnError: %+v", result)
	}
	if err := form.New("bad").OnError("https://evil.example").Check(); err == nil {
		t.Fatal("external OnError must be rejected")
	}
	if err := form.New("bad").Flow("Lead!").Check(); err == nil {
		t.Fatal("invalid flow name must be rejected")
	}
}
