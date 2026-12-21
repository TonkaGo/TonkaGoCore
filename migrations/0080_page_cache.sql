-- +goose Up
-- One marker per dependency, independent of the HTML storage backend.
CREATE TABLE public.page_cache_changes (
    scope text NOT NULL,
    writer integer NOT NULL,
    changed xid8 NOT NULL,
    PRIMARY KEY (scope, writer)
);

-- +goose StatementBegin
CREATE FUNCTION public.touch_page_cache(dependency text) RETURNS void LANGUAGE sql AS $$
    -- Spread shared markers across a bounded set of writers. Individual
    -- element keys need only one row because the element is already locked.
    INSERT INTO public.page_cache_changes(scope,writer,changed)
    VALUES (dependency,CASE WHEN dependency LIKE 'site:%' OR strpos(dependency, ':')=0
        THEN pg_backend_pid() % 64 ELSE 0 END,pg_current_xact_id())
    ON CONFLICT (scope,writer) DO UPDATE SET changed=excluded.changed
    WHERE page_cache_changes.changed <> excluded.changed;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION public.page_cache_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    CASE TG_TABLE_NAME
    WHEN 'documents' THEN
        IF TG_OP='UPDATE' AND NEW.static_generated_at IS DISTINCT FROM OLD.static_generated_at
           AND (to_jsonb(NEW)-'static_generated_at')=(to_jsonb(OLD)-'static_generated_at') THEN
            RETURN NULL;
        END IF;
        IF TG_OP='UPDATE' AND NEW IS NOT DISTINCT FROM OLD THEN RETURN NULL; END IF;
        PERFORM public.touch_page_cache('documents');
        PERFORM public.touch_page_cache('doc:'||COALESCE(NEW.id,OLD.id));
        IF TG_OP='UPDATE' AND
           (NEW.site_id,NEW.parent_id,NEW.path,NEW.key,NEW.type,NEW.published,NEW.sort_index,
            NEW.nav_name,NEW.nav_title,NEW.nav_hidden,NEW.nav_target,NEW.link_target,NEW.link_document_id,NEW.link_asset_id)
           IS NOT DISTINCT FROM
           (OLD.site_id,OLD.parent_id,OLD.path,OLD.key,OLD.type,OLD.published,OLD.sort_index,
            OLD.nav_name,OLD.nav_title,OLD.nav_hidden,OLD.nav_target,OLD.link_target,OLD.link_document_id,OLD.link_asset_id)
        THEN RETURN NULL; END IF;
        IF TG_OP <> 'INSERT' THEN PERFORM public.touch_page_cache('site:'||OLD.site_id); END IF;
        IF TG_OP <> 'DELETE' THEN PERFORM public.touch_page_cache('site:'||NEW.site_id); END IF;
    WHEN 'assets','objects' THEN
        PERFORM public.touch_page_cache(TG_TABLE_NAME);
        PERFORM public.touch_page_cache(TG_TABLE_NAME||':'||COALESCE(NEW.id,OLD.id));
    WHEN 'document_editables' THEN
        PERFORM public.touch_page_cache('doc:'||COALESCE(NEW.document_id,OLD.document_id));
    WHEN 'element_properties' THEN
        IF TG_OP <> 'INSERT' THEN
            PERFORM public.touch_page_cache('property:'||OLD.element_kind||':'||OLD.element_id);
        END IF;
        IF TG_OP <> 'DELETE' THEN
            PERFORM public.touch_page_cache('property:'||NEW.element_kind||':'||NEW.element_id);
        END IF;
    WHEN 'content_references' THEN
        IF COALESCE(NEW.scope,OLD.scope)='live' THEN PERFORM public.touch_page_cache('references'); END IF;
    ELSE
        PERFORM public.touch_page_cache('shared');
    END CASE;
    RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER page_cache_change AFTER INSERT OR UPDATE OR DELETE ON public.documents FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();
CREATE TRIGGER page_cache_change AFTER INSERT OR UPDATE OR DELETE ON public.assets FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();
CREATE TRIGGER page_cache_change AFTER INSERT OR UPDATE OR DELETE ON public.objects FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();
CREATE TRIGGER page_cache_change AFTER INSERT OR UPDATE OR DELETE ON public.document_editables FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();
CREATE TRIGGER page_cache_change AFTER INSERT OR UPDATE OR DELETE ON public.element_properties FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();
CREATE TRIGGER page_cache_change AFTER INSERT OR UPDATE OR DELETE ON public.translations FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();
CREATE TRIGGER page_cache_change AFTER INSERT OR UPDATE OR DELETE ON public.languages FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();
CREATE TRIGGER page_cache_change AFTER INSERT OR UPDATE OR DELETE ON public.website_settings FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();
CREATE TRIGGER page_cache_change AFTER INSERT OR UPDATE OR DELETE ON public.sites FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();
CREATE TRIGGER page_cache_change AFTER INSERT OR UPDATE OR DELETE ON public.object_classes FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();
CREATE TRIGGER page_cache_change AFTER INSERT OR UPDATE OR DELETE ON public.settings FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();
CREATE TRIGGER page_cache_change AFTER INSERT OR UPDATE OR DELETE ON public.content_references FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR UPDATE OR DELETE ON public.thumbnail_configs FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR UPDATE OR DELETE ON public.video_thumbnail_configs FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

-- +goose Down
DROP TRIGGER page_cache_change ON public.video_thumbnail_configs;
DROP TRIGGER page_cache_change ON public.thumbnail_configs;
DROP TRIGGER page_cache_change ON public.documents;
DROP TRIGGER page_cache_change ON public.assets;
DROP TRIGGER page_cache_change ON public.objects;
DROP TRIGGER page_cache_change ON public.document_editables;
DROP TRIGGER page_cache_change ON public.element_properties;
DROP TRIGGER page_cache_change ON public.translations;
DROP TRIGGER page_cache_change ON public.languages;
DROP TRIGGER page_cache_change ON public.website_settings;
DROP TRIGGER page_cache_change ON public.sites;
DROP TRIGGER page_cache_change ON public.object_classes;
DROP TRIGGER page_cache_change ON public.settings;
DROP TRIGGER page_cache_change ON public.content_references;
DROP FUNCTION public.page_cache_changed();
DROP FUNCTION public.touch_page_cache(text);
DROP TABLE public.page_cache_changes;
