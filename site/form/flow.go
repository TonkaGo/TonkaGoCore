package form

import "fmt"

// FlowConfig links several forms (pages) to one object: the first
// step creates it (SaveObject), later steps of the same flow update
// it, the last one may publish it. The object id never travels in
// the page or a form field; the host keeps it in a signed,
// HttpOnly cookie of the visitor (valid for FlowLifetime).
type FlowConfig struct {
	// Name identifies the flow ("anfrage"); every step uses the same.
	Name string
	// Start is the first step's page: later steps without a running
	// flow (expired, opened directly) redirect there. Empty: the step
	// is shown without object and creates one if it has SaveObject.
	Start string
	// Finish ends the flow after this step (the cookie entry is
	// removed); Publish publishes the object at the end.
	Finish  bool
	Publish bool
}

// FlowOption configures Flow.
type FlowOption func(*FlowConfig)

// RequireFlow sends visitors without a running flow to the first
// step (local path).
func RequireFlow(start string) FlowOption {
	return func(c *FlowConfig) { c.Start = start }
}

// FinishFlow ends the flow after this step.
func FinishFlow() FlowOption { return func(c *FlowConfig) { c.Finish = true } }

// PublishOnFinish publishes the flow object when the flow ends
// (implies FinishFlow).
func PublishOnFinish() FlowOption {
	return func(c *FlowConfig) { c.Finish, c.Publish = true, true }
}

// Flow makes this form one step of a multi-page flow. Typical:
//
//	step 1: form.New("lead-1").Flow("lead").SaveObject("lead", "/Leads/{year}").Redirect("/anfrage/2")
//	step 2: form.New("lead-2").Flow("lead", form.RequireFlow("/anfrage/1")).Redirect("/anfrage/3")
//	step 3: form.New("lead-3").Flow("lead", form.RequireFlow("/anfrage/1"), form.PublishOnFinish()).
//	            Mail(form.Mail{Document: "/emails/lead", To: []string{"office@example.com"}}).Redirect("/danke")
//
// Later steps prefill their fields from the object and merge their
// values into it (fields mapped with MapTo like in SaveObject).
func (d *Definition) Flow(name string, options ...FlowOption) *Definition {
	config := &FlowConfig{Name: name}
	for _, option := range options {
		option(config)
	}
	d.flow = config
	return d
}

// FlowSettings returns the flow configuration (nil: no flow).
func (d *Definition) FlowSettings() *FlowConfig { return d.flow }

// OnError sends the visitor to a local page when the submission fails
// (field errors, bot checks, processing errors) instead of showing
// the form again; the error text arrives as flash message. Entered
// values are not kept, so use it for steps where an error page fits
// better than a redisplay (e.g. in a generated flow).
func (d *Definition) OnError(path string) *Definition { d.errorRedirect = path; return d }

// ErrorRedirect returns the OnError page ("" = redisplay the form).
func (d *Definition) ErrorRedirect() string { return d.errorRedirect }

func (d *Definition) checkFlow() error {
	if d.errorRedirect != "" && !localPath(d.errorRedirect) {
		return fmt.Errorf("form %s: OnError must be a local path", d.name)
	}
	if d.flow == nil {
		return nil
	}
	if !namePattern.MatchString(d.flow.Name) {
		return fmt.Errorf("form %s: invalid flow name %q", d.name, d.flow.Name)
	}
	if d.flow.Start != "" && !localPath(d.flow.Start) {
		return fmt.Errorf("form %s: RequireFlow must be a local path", d.name)
	}
	return nil
}
