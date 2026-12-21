-- +goose Up
-- Language-first access for a complete catalog, independent of its domain.
CREATE INDEX translations_language_domain_key ON public.translations (language, domain, key);
CREATE INDEX studio_translations_language_key ON public.studio_translations (language, key);

-- Public templates can explicitly select the studio domain too.
CREATE TRIGGER page_cache_change AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE
ON public.studio_translations FOR EACH STATEMENT EXECUTE FUNCTION public.page_cache_changed();

-- +goose Down
DROP TRIGGER page_cache_change ON public.studio_translations;
DROP INDEX public.studio_translations_language_key;
DROP INDEX public.translations_language_domain_key;
