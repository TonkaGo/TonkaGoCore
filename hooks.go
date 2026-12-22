package tonkago

import "github.com/TonkaGo/TonkaGoCore/internal/hooks"

// Hook kinds (same values as the studio event hub element kinds).
const (
	HookKindDocument = hooks.KindDocument
	HookKindObject   = hooks.KindObject
	HookKindAsset    = hooks.KindAsset
)

// Hook actions: the mutation a hook runs around. Restoring a version is
// reported as a save; a recycle-bin restore as a create.
const (
	HookActionCreate    = hooks.ActionCreate
	HookActionSave      = hooks.ActionSave
	HookActionPublish   = hooks.ActionPublish
	HookActionUnpublish = hooks.ActionUnpublish
	HookActionDelete    = hooks.ActionDelete
	HookActionMove      = hooks.ActionMove
	HookActionRename    = hooks.ActionRename
)

// HookEvent describes one element mutation for a lifecycle hook.
type HookEvent = hooks.Event

// HookFunc is one lifecycle hook: it receives the element context and
// returns an error to veto (before hooks) or only to report (after
// hooks).
type HookFunc = hooks.Func

// HookRegistration names one lifecycle hook. Default is a before hook
// with veto right; Observe turns it into an after hook (errors are
// logged, the mutation is never affected).
type HookRegistration struct {
	Name    string
	Hook    HookFunc
	Observe bool
}

// HookProvider is an optional Bundle extension point: bundles
// implementing it contribute lifecycle hooks at startup.
type HookProvider interface {
	Hooks() []HookRegistration
}

// WithHook registers lifecycle hooks on the host. Hooks run in
// registration order; duplicate names are refused.
func WithHook(registrations ...HookRegistration) RunOption {
	return func(options *runOptions) {
		options.hooks = append(options.hooks, registrations...)
	}
}
