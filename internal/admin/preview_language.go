package admin

// Preview language resolution (§5.2): the editmode preview resolves
// translation texts and localized object values with the configured
// fallback chains, like the public render.
import (
	"context"
	"fmt"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/render"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func languageSupportForPreview(ctx context.Context, state *service.AppState, language string) render.LanguageSupport {
	languages, err := state.Languages.List(ctx)
	if err != nil {
		return render.LanguageSupport{Language: language, LoadError: fmt.Errorf("load languages: %w", err)}
	}
	return render.BuildLanguageSupport(languages,
		func(code string) ([]core.Translation, error) {
			return state.Settings.TranslationsByLanguage(ctx, code)
		},
		func(key string) string { return state.Settings.ValueOf(ctx, key) },
		language,
	)
}
