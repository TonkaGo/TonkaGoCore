package admin

// Preview language resolution (§5.2): the editmode preview resolves
// translation texts and localized object values with the configured
// fallback chains, like the public render.
import (
	"context"

	"github.com/tonkago/tonkago/internal/core"
	"github.com/tonkago/tonkago/internal/render"
	"github.com/tonkago/tonkago/internal/service"
)

func languageSupportForPreview(ctx context.Context, state *service.AppState, language string) render.LanguageSupport {
	languages, err := state.Languages.List(ctx)
	if err != nil {
		languages = nil
	}
	return render.BuildLanguageSupport(languages,
		func(code string) ([]core.Translation, error) {
			return state.Settings.TranslationsByLanguage(ctx, code)
		},
		func(key string) string { return state.Settings.ValueOf(ctx, key) },
		language,
	)
}
