package bundleaccess

import "context"

type translatorKey struct{}

func WithTranslator(ctx context.Context, t func(string) string) context.Context {
	return context.WithValue(ctx, translatorKey{}, t)
}
func Translator(ctx context.Context) func(string) string {
	t, _ := ctx.Value(translatorKey{}).(func(string) string)
	return t
}
