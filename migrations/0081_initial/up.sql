-- +goose Up
-- TonkaGo Core baseline through version 81, PostgreSQL 16.
-- Existing installations must already have applied migration 81.

CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;

CREATE TABLE public.asset_versions (
    id bigint NOT NULL,
    asset_id bigint NOT NULL,
    version integer NOT NULL,
    kind text NOT NULL,
    user_id bigint,
    storage_key text NOT NULL,
    checksum text NOT NULL,
    size_bytes bigint,
    width integer,
    height integer,
    metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT asset_versions_kind_check CHECK ((kind = ANY (ARRAY['upload'::text, 'edit'::text, 'metadata'::text, 'replace'::text, 'restore'::text])))
);

ALTER TABLE public.asset_versions ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.asset_versions_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.assets (
    id bigint NOT NULL,
    parent_id bigint,
    filename text NOT NULL,
    path text NOT NULL,
    type text NOT NULL,
    mime_type text,
    size_bytes bigint,
    checksum text,
    storage_key text,
    width integer,
    height integer,
    metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    locked boolean DEFAULT false NOT NULL,
    sort_index integer DEFAULT 0 NOT NULL,
    CONSTRAINT assets_type_check CHECK ((type = ANY (ARRAY['folder'::text, 'image'::text, 'document'::text, 'video'::text, 'audio'::text, 'other'::text])))
);

ALTER TABLE public.assets ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.assets_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.auth_identities (
    id bigint NOT NULL,
    user_id bigint NOT NULL,
    provider text NOT NULL,
    subject text NOT NULL,
    email text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE public.auth_identities ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.auth_identities_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.content_references (
    document_id bigint NOT NULL,
    scope text NOT NULL,
    field_name text NOT NULL,
    target_type text NOT NULL,
    target_id bigint NOT NULL,
    CONSTRAINT content_references_scope_check CHECK ((scope = ANY (ARRAY['live'::text, 'draft'::text]))),
    CONSTRAINT content_references_target_id_check CHECK ((target_id > 0)),
    CONSTRAINT content_references_target_type_check CHECK ((target_type = ANY (ARRAY['document'::text, 'asset'::text])))
);

CREATE TABLE public.document_editable_draft_states (
    document_id bigint NOT NULL
);

CREATE TABLE public.document_editables (
    document_id bigint NOT NULL,
    name text NOT NULL,
    type text NOT NULL,
    data jsonb NOT NULL
);

CREATE TABLE public.document_editables_draft (
    document_id bigint NOT NULL,
    name text NOT NULL,
    type text NOT NULL,
    data jsonb NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.documents (
    id bigint NOT NULL,
    site_id bigint NOT NULL,
    parent_id bigint,
    key text NOT NULL,
    path text NOT NULL,
    type text NOT NULL,
    template text,
    language text,
    translation_group_id bigint,
    published boolean DEFAULT false NOT NULL,
    locked boolean DEFAULT false NOT NULL,
    sort_index integer DEFAULT 0 NOT NULL,
    seo_title text,
    seo_description text,
    seo_canonical text,
    seo_robots text,
    og_image_asset_id bigint,
    nav_name text,
    nav_title text,
    nav_hidden boolean DEFAULT false NOT NULL,
    nav_target text,
    link_target text,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    link_document_id bigint,
    link_asset_id bigint,
    email_subject text DEFAULT ''::text NOT NULL,
    email_from text DEFAULT ''::text NOT NULL,
    email_to text DEFAULT ''::text NOT NULL,
    email_reply_to text DEFAULT ''::text NOT NULL,
    controller text DEFAULT ''::text NOT NULL,
    static_enabled boolean DEFAULT false NOT NULL,
    static_lifetime_minutes integer DEFAULT 0 NOT NULL,
    static_generated_at timestamp with time zone,
    email_cc text DEFAULT ''::text NOT NULL,
    email_bcc text DEFAULT ''::text NOT NULL,
    CONSTRAINT documents_type_check CHECK ((type = ANY (ARRAY['document'::text, 'snippet'::text, 'link'::text, 'folder'::text, 'email'::text])))
);

ALTER TABLE public.documents ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.documents_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.element_locks (
    element_kind text NOT NULL,
    element_id bigint NOT NULL,
    user_id bigint NOT NULL,
    locked_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    CONSTRAINT element_locks_element_kind_check CHECK ((element_kind = ANY (ARRAY['document'::text, 'asset'::text, 'object'::text])))
);

CREATE TABLE public.element_notes (
    id bigint NOT NULL,
    element_kind text NOT NULL,
    element_id bigint NOT NULL,
    type text DEFAULT 'note'::text NOT NULL,
    title text DEFAULT ''::text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    user_id bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE SEQUENCE public.element_notes_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.element_notes_id_seq OWNED BY public.element_notes.id;

CREATE TABLE public.element_properties (
    element_kind text NOT NULL,
    element_id bigint NOT NULL,
    key text NOT NULL,
    type text NOT NULL,
    data text DEFAULT ''::text NOT NULL,
    inheritable boolean DEFAULT false NOT NULL
);

CREATE TABLE public.element_schedules (
    id bigint NOT NULL,
    element_kind text NOT NULL,
    element_id bigint NOT NULL,
    action text NOT NULL,
    scheduled_at timestamp with time zone NOT NULL,
    user_id bigint,
    executed_at timestamp with time zone,
    error text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    version_number integer,
    CONSTRAINT element_schedules_action_check CHECK ((action = ANY (ARRAY['publish'::text, 'unpublish'::text, 'delete'::text, 'publish_version'::text]))),
    CONSTRAINT element_schedules_element_kind_check CHECK ((element_kind = ANY (ARRAY['document'::text, 'object'::text])))
);

ALTER TABLE public.element_schedules ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.element_schedules_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.element_tags (
    element_kind text NOT NULL,
    element_id bigint NOT NULL,
    tag_id bigint NOT NULL
);

CREATE TABLE public.element_workflow_states (
    element_kind text NOT NULL,
    element_id bigint NOT NULL,
    workflow text NOT NULL,
    place text NOT NULL,
    updated_by bigint,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.email_log (
    id bigint NOT NULL,
    document_id bigint,
    subject text DEFAULT ''::text NOT NULL,
    recipients text[] DEFAULT '{}'::text[] NOT NULL,
    status text NOT NULL,
    error text,
    sent_by bigint,
    sent_at timestamp with time zone DEFAULT now() NOT NULL,
    actor_kind text,
    sender text DEFAULT ''::text NOT NULL,
    reply_to text[] DEFAULT '{}'::text[] NOT NULL,
    cc text[] DEFAULT '{}'::text[] NOT NULL,
    bcc text[] DEFAULT '{}'::text[] NOT NULL,
    params jsonb DEFAULT '{}'::jsonb NOT NULL,
    attachments jsonb DEFAULT '[]'::jsonb NOT NULL,
    html text DEFAULT ''::text NOT NULL,
    CONSTRAINT email_log_check CHECK (((actor_kind IS NULL) OR ((actor_kind = 'system'::text) AND (sent_by IS NULL)))),
    CONSTRAINT email_log_status_check CHECK ((status = ANY (ARRAY['sent'::text, 'error'::text, 'unknown'::text])))
);

ALTER TABLE public.email_log ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.email_log_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.event_cursors (
    subscriber text NOT NULL,
    last_id bigint DEFAULT 0 NOT NULL,
    failures integer DEFAULT 0 NOT NULL,
    last_error text DEFAULT ''::text NOT NULL,
    retry_at timestamp with time zone,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.event_log (
    id bigint NOT NULL,
    name text NOT NULL,
    kind text DEFAULT ''::text NOT NULL,
    element_id bigint DEFAULT 0 NOT NULL,
    path text DEFAULT ''::text NOT NULL,
    user_id bigint DEFAULT 0 NOT NULL,
    source text DEFAULT 'core'::text NOT NULL,
    origin text DEFAULT ''::text NOT NULL,
    depth integer DEFAULT 0 NOT NULL,
    security boolean DEFAULT false NOT NULL,
    data jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT event_log_name_check CHECK ((name ~ '^[a-z][a-z0-9_]*(\.[a-z0-9_-]+){1,5}$'::text))
);

ALTER TABLE public.event_log ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.event_log_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.field_collections (
    key text NOT NULL,
    title text DEFAULT ''::text NOT NULL,
    fields jsonb NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    group_name text DEFAULT ''::text NOT NULL,
    icon text DEFAULT ''::text NOT NULL
);

CREATE TABLE public.form_rate_limits (
    key text NOT NULL,
    attempts integer NOT NULL,
    expires_at timestamp with time zone NOT NULL
);

CREATE TABLE public.languages (
    code text NOT NULL,
    name text NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    active boolean DEFAULT true NOT NULL,
    fallbacks jsonb DEFAULT '[]'::jsonb NOT NULL,
    is_mandatory boolean DEFAULT false NOT NULL,
    CONSTRAINT languages_fallbacks_check CHECK ((jsonb_typeof(fallbacks) = 'array'::text))
);

CREATE TABLE public.login_attempts (
    key text NOT NULL,
    failures integer DEFAULT 0 NOT NULL,
    last_failure timestamp with time zone DEFAULT now() NOT NULL,
    locked_until timestamp with time zone
);

CREATE TABLE public.login_challenges (
    id bigint NOT NULL,
    user_id bigint NOT NULL,
    kind text NOT NULL,
    payload text DEFAULT ''::text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

ALTER TABLE public.login_challenges ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.login_challenges_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.newsletter_campaigns (
    id bigint NOT NULL,
    site_id bigint NOT NULL,
    document_id bigint,
    created_by bigint,
    status text NOT NULL,
    pause_reason text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT newsletter_campaigns_status_check CHECK ((status = ANY (ARRAY['draft'::text, 'running'::text, 'paused'::text, 'completed'::text])))
);

ALTER TABLE public.newsletter_campaigns ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.newsletter_campaigns_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.newsletter_consent_events (
    id bigint NOT NULL,
    consent_id bigint NOT NULL,
    event text NOT NULL,
    consent_text text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT newsletter_consent_events_event_check CHECK ((event = ANY (ARRAY['requested'::text, 'confirmed'::text, 'unsubscribed'::text])))
);

ALTER TABLE public.newsletter_consent_events ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.newsletter_consent_events_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.newsletter_consents (
    id bigint NOT NULL,
    site_id bigint NOT NULL,
    email text NOT NULL,
    status text NOT NULL,
    consent_text text NOT NULL,
    confirmation_digest bytea,
    confirmation_expires_at timestamp with time zone,
    confirmed_at timestamp with time zone,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT newsletter_consents_check CHECK ((((status = 'pending'::text) AND (confirmation_digest IS NOT NULL) AND (octet_length(confirmation_digest) = 32) AND (confirmation_expires_at IS NOT NULL)) OR ((status <> 'pending'::text) AND (confirmation_digest IS NULL) AND (confirmation_expires_at IS NULL)))),
    CONSTRAINT newsletter_consents_check1 CHECK (((status <> 'confirmed'::text) OR (confirmed_at IS NOT NULL))),
    CONSTRAINT newsletter_consents_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'confirmed'::text, 'unsubscribed'::text])))
);

ALTER TABLE public.newsletter_consents ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.newsletter_consents_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.newsletter_deliveries (
    id bigint NOT NULL,
    campaign_id bigint NOT NULL,
    consent_id bigint NOT NULL,
    object_id bigint,
    recipient text NOT NULL,
    sender text NOT NULL,
    reply_to text[] NOT NULL,
    subject text NOT NULL,
    html_body text NOT NULL,
    unsubscribe_placeholder text NOT NULL,
    status text NOT NULL,
    attempt_token bytea,
    lease_expires_at timestamp with time zone,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT newsletter_deliveries_check CHECK (((length(unsubscribe_placeholder) = 43) AND (POSITION((unsubscribe_placeholder) IN (html_body)) > 0))),
    CONSTRAINT newsletter_deliveries_check1 CHECK ((((status = 'sending'::text) AND (attempt_token IS NOT NULL) AND (octet_length(attempt_token) = 32) AND (lease_expires_at IS NOT NULL)) OR ((status <> 'sending'::text) AND (attempt_token IS NULL) AND (lease_expires_at IS NULL)))),
    CONSTRAINT newsletter_deliveries_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'sending'::text, 'sent'::text, 'failed'::text, 'unknown'::text, 'skipped'::text])))
);

ALTER TABLE public.newsletter_deliveries ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.newsletter_deliveries_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.newsletter_delivery_attempts (
    id bigint NOT NULL,
    delivery_id bigint NOT NULL,
    token bytea NOT NULL,
    status text NOT NULL,
    email_log_id bigint,
    error text DEFAULT ''::text NOT NULL,
    started_at timestamp with time zone DEFAULT now() NOT NULL,
    completed_at timestamp with time zone,
    CONSTRAINT newsletter_delivery_attempts_check CHECK ((((status = 'sending'::text) AND (completed_at IS NULL)) OR ((status <> 'sending'::text) AND (completed_at IS NOT NULL)))),
    CONSTRAINT newsletter_delivery_attempts_status_check CHECK ((status = ANY (ARRAY['sending'::text, 'sent'::text, 'failed'::text, 'unknown'::text, 'skipped'::text]))),
    CONSTRAINT newsletter_delivery_attempts_token_check CHECK ((octet_length(token) = 32))
);

ALTER TABLE public.newsletter_delivery_attempts ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.newsletter_delivery_attempts_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.newsletter_throttle (
    singleton boolean DEFAULT true NOT NULL,
    next_send_at timestamp with time zone DEFAULT '-infinity'::timestamp with time zone NOT NULL,
    CONSTRAINT newsletter_throttle_singleton_check CHECK (singleton)
);

CREATE TABLE public.newsletter_unsubscribe_tokens (
    digest bytea NOT NULL,
    consent_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT newsletter_unsubscribe_tokens_digest_check CHECK ((octet_length(digest) = 32))
);

CREATE TABLE public.notifications (
    id bigint NOT NULL,
    user_id bigint,
    title text NOT NULL,
    body text DEFAULT ''::text NOT NULL,
    kind text DEFAULT 'system'::text NOT NULL,
    read_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE SEQUENCE public.notifications_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.notifications_id_seq OWNED BY public.notifications.id;

CREATE TABLE public.object_classes (
    id bigint NOT NULL,
    name text NOT NULL,
    definition jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    key text NOT NULL,
    group_name text DEFAULT ''::text NOT NULL,
    icon text DEFAULT ''::text NOT NULL
);

ALTER TABLE public.object_classes ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.object_classes_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.object_live_relations (
    source_id bigint NOT NULL,
    field_name text NOT NULL,
    target_type text NOT NULL,
    target_id bigint NOT NULL,
    "position" integer DEFAULT 0 NOT NULL
);

CREATE TABLE public.objects (
    id bigint NOT NULL,
    parent_id bigint,
    key text NOT NULL,
    path text NOT NULL,
    type text NOT NULL,
    class_id bigint,
    published boolean DEFAULT false NOT NULL,
    data jsonb DEFAULT '{}'::jsonb NOT NULL,
    sort_index integer DEFAULT 0 NOT NULL,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    locked boolean DEFAULT false NOT NULL,
    inherit_parent boolean DEFAULT false NOT NULL,
    CONSTRAINT objects_inherit_parent_check CHECK (((NOT inherit_parent) OR ((type = 'object'::text) AND (parent_id IS NOT NULL) AND (class_id IS NOT NULL)))),
    CONSTRAINT objects_type_check CHECK ((type = ANY (ARRAY['folder'::text, 'object'::text])))
);

ALTER TABLE public.objects ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.objects_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.page_cache_changes (
    scope text NOT NULL,
    writer integer NOT NULL,
    changed xid8 NOT NULL
);

CREATE TABLE public.passkeys (
    id bytea NOT NULL,
    user_id bigint NOT NULL,
    public_key bytea NOT NULL,
    sign_count bigint DEFAULT 0 NOT NULL,
    name text DEFAULT ''::text NOT NULL,
    transports text[] DEFAULT '{}'::text[] NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    last_used_at timestamp with time zone
);

CREATE TABLE public.predefined_properties (
    id bigint NOT NULL,
    name text NOT NULL,
    key text NOT NULL,
    type text NOT NULL,
    data text DEFAULT ''::text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    inheritable boolean DEFAULT false NOT NULL,
    element_types text[] DEFAULT '{}'::text[] NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE SEQUENCE public.predefined_properties_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.predefined_properties_id_seq OWNED BY public.predefined_properties.id;

CREATE TABLE public.quantity_values (
    id text NOT NULL,
    abbreviation text DEFAULT ''::text NOT NULL,
    name text DEFAULT ''::text NOT NULL,
    base_unit text DEFAULT ''::text NOT NULL,
    factor double precision DEFAULT 1 NOT NULL,
    "offset" double precision DEFAULT 0 NOT NULL,
    converter text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.recycle_bin (
    id bigint NOT NULL,
    element_kind text NOT NULL,
    element_id bigint NOT NULL,
    path text NOT NULL,
    key_name text NOT NULL,
    element_type text DEFAULT ''::text NOT NULL,
    payload jsonb NOT NULL,
    deleted_by bigint,
    deleted_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE SEQUENCE public.recycle_bin_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.recycle_bin_id_seq OWNED BY public.recycle_bin.id;

CREATE TABLE public.redirects (
    id bigint NOT NULL,
    site_id bigint,
    source text NOT NULL,
    target text NOT NULL,
    status_code smallint DEFAULT 301 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    source_type text DEFAULT 'path'::text NOT NULL,
    target_site_id bigint,
    priority integer DEFAULT 1 NOT NULL,
    is_regex boolean DEFAULT false NOT NULL,
    passthrough boolean DEFAULT false NOT NULL,
    active boolean DEFAULT true NOT NULL,
    expires_at timestamp with time zone,
    CONSTRAINT redirects_source_type_check CHECK ((source_type = ANY (ARRAY['path'::text, 'uri'::text, 'auto'::text]))),
    CONSTRAINT redirects_status_code_check CHECK ((status_code = ANY (ARRAY[301, 302, 303, 307, 308])))
);

ALTER TABLE public.redirects ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.redirects_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.relations (
    source_type text NOT NULL,
    source_id bigint NOT NULL,
    field_name text NOT NULL,
    target_type text NOT NULL,
    target_id bigint NOT NULL,
    "position" integer DEFAULT 0 NOT NULL
);

CREATE TABLE public.role_permissions (
    role_id bigint NOT NULL,
    permission text NOT NULL
);

CREATE TABLE public.role_workspaces (
    id bigint NOT NULL,
    role_id bigint NOT NULL,
    element_type text NOT NULL,
    path_prefix text NOT NULL,
    can_list boolean DEFAULT false NOT NULL,
    can_view boolean DEFAULT false NOT NULL,
    can_create boolean DEFAULT false NOT NULL,
    can_save boolean DEFAULT false NOT NULL,
    can_publish boolean DEFAULT false NOT NULL,
    can_rename boolean DEFAULT false NOT NULL,
    can_delete boolean DEFAULT false NOT NULL,
    CONSTRAINT role_workspaces_element_type_check CHECK ((element_type = ANY (ARRAY['document'::text, 'asset'::text, 'object'::text]))),
    CONSTRAINT role_workspaces_path_prefix_check CHECK ((path_prefix ~~ '/%'::text))
);

ALTER TABLE public.role_workspaces ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.role_workspaces_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.roles (
    id bigint NOT NULL,
    name text NOT NULL,
    description text,
    allowed_classes text[] DEFAULT '{}'::text[] NOT NULL
);

ALTER TABLE public.roles ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.roles_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.select_options (
    key text NOT NULL,
    title text DEFAULT ''::text NOT NULL,
    options jsonb DEFAULT '[]'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    group_name text DEFAULT ''::text NOT NULL,
    admin_only boolean DEFAULT false NOT NULL,
    source_class_key text DEFAULT ''::text NOT NULL,
    source_field text DEFAULT ''::text NOT NULL,
    source_filter jsonb DEFAULT '{}'::jsonb NOT NULL
);

CREATE TABLE public.sessions (
    token text NOT NULL,
    data bytea NOT NULL,
    expiry timestamp with time zone NOT NULL
);

CREATE TABLE public.settings (
    key text NOT NULL,
    value jsonb NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.site_domains (
    domain text NOT NULL,
    site_id bigint NOT NULL
);

CREATE TABLE public.sites (
    id bigint NOT NULL,
    key text NOT NULL,
    name text NOT NULL,
    default_language text,
    root_document_id bigint,
    domains text[] DEFAULT '{}'::text[] NOT NULL,
    error_document_id bigint,
    redirect_to_main_domain boolean DEFAULT false NOT NULL,
    error_documents jsonb DEFAULT '{}'::jsonb NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    revision bigint DEFAULT 0 NOT NULL,
    redirect_unknown_domains boolean DEFAULT false NOT NULL,
    mail_from text DEFAULT ''::text NOT NULL
);

ALTER TABLE public.sites ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.sites_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.static_routes (
    id bigint NOT NULL,
    site_id bigint,
    name text NOT NULL,
    pattern text NOT NULL,
    variables text DEFAULT ''::text NOT NULL,
    reverse text DEFAULT ''::text NOT NULL,
    document_id bigint,
    controller text DEFAULT ''::text NOT NULL,
    view text DEFAULT ''::text NOT NULL,
    priority integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT static_routes_name_check CHECK ((name ~ '^[a-z0-9][a-z0-9_.-]{0,63}$'::text)),
    CONSTRAINT static_routes_pattern_check CHECK (((variables <> ''::text) OR ("left"(pattern, 1) = '/'::text))),
    CONSTRAINT static_routes_target_check CHECK (((document_id IS NOT NULL) OR (controller <> ''::text) OR (view <> ''::text)))
);

ALTER TABLE public.static_routes ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.static_routes_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.studio_languages (
    code text NOT NULL
);

CREATE TABLE public.studio_translations (
    key text NOT NULL,
    language text NOT NULL,
    text text NOT NULL
);

CREATE TABLE public.tags (
    id bigint NOT NULL,
    name text NOT NULL,
    parent_id bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE SEQUENCE public.tags_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.tags_id_seq OWNED BY public.tags.id;

CREATE TABLE public.thumbnail_configs (
    id bigint NOT NULL,
    name text NOT NULL,
    width integer NOT NULL,
    height integer NOT NULL,
    mode text DEFAULT 'focus'::text NOT NULL,
    format text DEFAULT 'jpeg'::text NOT NULL,
    quality integer DEFAULT 82 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    high_resolution real DEFAULT 1 NOT NULL,
    transformations jsonb DEFAULT '[]'::jsonb NOT NULL,
    responsive jsonb DEFAULT '[]'::jsonb NOT NULL,
    preserve_color boolean DEFAULT false NOT NULL,
    force_icc boolean DEFAULT false NOT NULL,
    preserve_metadata boolean DEFAULT false NOT NULL,
    use_cropbox boolean DEFAULT false NOT NULL,
    preserve_animation boolean DEFAULT true NOT NULL,
    downloadable boolean DEFAULT false NOT NULL,
    rasterize_svg boolean DEFAULT false NOT NULL,
    group_name text DEFAULT ''::text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    pipeline_only boolean DEFAULT false NOT NULL,
    CONSTRAINT thumbnail_configs_format_check CHECK ((format = ANY (ARRAY['jpeg'::text, 'png'::text, 'webp'::text, 'auto'::text, 'gif'::text, 'tiff'::text, 'avif'::text, 'original'::text]))),
    CONSTRAINT thumbnail_configs_high_resolution_check CHECK ((high_resolution = ANY (ARRAY[(0.5)::real, (1)::real, (1.5)::real, (2)::real, (3)::real]))),
    CONSTRAINT thumbnail_configs_mode_check CHECK ((mode = ANY (ARRAY['focus'::text, 'fit'::text, 'stretch'::text]))),
    CONSTRAINT thumbnail_configs_responsive_check CHECK ((jsonb_typeof(responsive) = 'array'::text)),
    CONSTRAINT thumbnail_configs_transformations_check CHECK ((jsonb_typeof(transformations) = 'array'::text))
);

ALTER TABLE public.thumbnail_configs ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.thumbnail_configs_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.translations (
    key text NOT NULL,
    language text NOT NULL,
    text text NOT NULL,
    domain text DEFAULT 'messages'::text NOT NULL
);

CREATE TABLE public.user_grid_prefs (
    user_id bigint NOT NULL,
    grid_key text NOT NULL,
    columns jsonb DEFAULT '[]'::jsonb NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT user_grid_prefs_key_check CHECK (((length(grid_key) >= 1) AND (length(grid_key) <= 64)))
);

CREATE TABLE public.user_notifications (
    user_id bigint NOT NULL,
    notification_id bigint NOT NULL,
    read_at timestamp with time zone,
    dismissed_at timestamp with time zone
);

CREATE TABLE public.user_roles (
    user_id bigint NOT NULL,
    role_id bigint NOT NULL
);

CREATE TABLE public.users (
    id bigint NOT NULL,
    username text NOT NULL,
    email text NOT NULL,
    password_hash text NOT NULL,
    display_name text NOT NULL,
    language text DEFAULT 'en'::text NOT NULL,
    is_admin boolean DEFAULT false NOT NULL,
    active boolean DEFAULT true NOT NULL,
    last_login_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    perspective text DEFAULT 'content'::text NOT NULL,
    rail_pinned jsonb DEFAULT '[]'::jsonb NOT NULL,
    twofa_email_enabled boolean DEFAULT false NOT NULL,
    password_login_disabled boolean DEFAULT false NOT NULL,
    open_tabs jsonb DEFAULT '{"tabs": [], "active": ""}'::jsonb NOT NULL,
    persist_tabs boolean DEFAULT true NOT NULL,
    CONSTRAINT users_perspective_check CHECK ((perspective = ANY (ARRAY['content'::text, 'admin'::text])))
);

ALTER TABLE public.users ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.users_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.version_drafts (
    element_type text NOT NULL,
    element_id bigint NOT NULL,
    user_id bigint NOT NULL,
    base_version integer,
    snapshot jsonb NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT version_drafts_element_type_check CHECK ((element_type = ANY (ARRAY['document'::text, 'object'::text, 'asset'::text])))
);

CREATE TABLE public.versions (
    id bigint NOT NULL,
    element_type text NOT NULL,
    element_id bigint NOT NULL,
    version_number integer NOT NULL,
    kind text NOT NULL,
    user_id bigint,
    note text,
    restored_from integer,
    schema_version integer NOT NULL,
    content_hash text NOT NULL,
    snapshot jsonb NOT NULL,
    pinned boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    actor_kind text,
    CONSTRAINT versions_check CHECK (((actor_kind IS NULL) OR ((actor_kind = 'system'::text) AND (user_id IS NULL)))),
    CONSTRAINT versions_element_type_check CHECK ((element_type = ANY (ARRAY['document'::text, 'object'::text, 'asset'::text]))),
    CONSTRAINT versions_kind_check CHECK ((kind = ANY (ARRAY['save'::text, 'publish'::text, 'unpublish'::text])))
);

ALTER TABLE public.versions ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.versions_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

CREATE TABLE public.video_renditions (
    id bigint NOT NULL,
    asset_id bigint NOT NULL,
    config_name text NOT NULL,
    variant integer DEFAULT '-1'::integer NOT NULL,
    media text DEFAULT ''::text NOT NULL,
    format text DEFAULT 'mp4'::text NOT NULL,
    width integer DEFAULT 0 NOT NULL,
    height integer DEFAULT 0 NOT NULL,
    storage_key text DEFAULT ''::text NOT NULL,
    poster_key text DEFAULT ''::text NOT NULL,
    checksum text DEFAULT ''::text NOT NULL,
    size_bytes bigint DEFAULT 0 NOT NULL,
    status text DEFAULT 'queued'::text NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    attempts integer DEFAULT 0 NOT NULL
);

CREATE SEQUENCE public.video_renditions_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.video_renditions_id_seq OWNED BY public.video_renditions.id;

CREATE TABLE public.video_thumbnail_configs (
    id bigint NOT NULL,
    name text NOT NULL,
    group_name text DEFAULT ''::text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    width integer DEFAULT 0 NOT NULL,
    height integer DEFAULT 0 NOT NULL,
    mode text DEFAULT 'fit'::text NOT NULL,
    format text DEFAULT 'auto'::text NOT NULL,
    quality integer DEFAULT 82 NOT NULL,
    high_resolution double precision DEFAULT 1 NOT NULL,
    frame_time double precision DEFAULT 1 NOT NULL,
    poster_format text DEFAULT 'jpeg'::text NOT NULL,
    responsive boolean DEFAULT false NOT NULL,
    responsive_variants jsonb DEFAULT '[]'::jsonb NOT NULL,
    preserve_color boolean DEFAULT false NOT NULL,
    preserve_metadata boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE SEQUENCE public.video_thumbnail_configs_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.video_thumbnail_configs_id_seq OWNED BY public.video_thumbnail_configs.id;

CREATE TABLE public.website_settings (
    id bigint NOT NULL,
    site_id bigint,
    name text NOT NULL,
    type text DEFAULT 'text'::text NOT NULL,
    language text,
    value text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT website_settings_name_check CHECK ((length(btrim(name)) > 0)),
    CONSTRAINT website_settings_type_check CHECK ((type = ANY (ARRAY['text'::text, 'document'::text, 'asset'::text, 'object'::text])))
);

ALTER TABLE public.website_settings ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.website_settings_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);

ALTER TABLE ONLY public.element_notes ALTER COLUMN id SET DEFAULT nextval('public.element_notes_id_seq'::regclass);

ALTER TABLE ONLY public.notifications ALTER COLUMN id SET DEFAULT nextval('public.notifications_id_seq'::regclass);

ALTER TABLE ONLY public.predefined_properties ALTER COLUMN id SET DEFAULT nextval('public.predefined_properties_id_seq'::regclass);

ALTER TABLE ONLY public.recycle_bin ALTER COLUMN id SET DEFAULT nextval('public.recycle_bin_id_seq'::regclass);

ALTER TABLE ONLY public.tags ALTER COLUMN id SET DEFAULT nextval('public.tags_id_seq'::regclass);

ALTER TABLE ONLY public.video_renditions ALTER COLUMN id SET DEFAULT nextval('public.video_renditions_id_seq'::regclass);

ALTER TABLE ONLY public.video_thumbnail_configs ALTER COLUMN id SET DEFAULT nextval('public.video_thumbnail_configs_id_seq'::regclass);

ALTER TABLE ONLY public.asset_versions
    ADD CONSTRAINT asset_versions_asset_id_version_key UNIQUE (asset_id, version);

ALTER TABLE ONLY public.asset_versions
    ADD CONSTRAINT asset_versions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.assets
    ADD CONSTRAINT assets_parent_id_filename_key UNIQUE (parent_id, filename);

ALTER TABLE ONLY public.assets
    ADD CONSTRAINT assets_path_key UNIQUE (path);

ALTER TABLE ONLY public.assets
    ADD CONSTRAINT assets_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.auth_identities
    ADD CONSTRAINT auth_identities_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.auth_identities
    ADD CONSTRAINT auth_identities_provider_subject_key UNIQUE (provider, subject);

ALTER TABLE ONLY public.content_references
    ADD CONSTRAINT content_references_pkey PRIMARY KEY (document_id, scope, field_name, target_type, target_id);

ALTER TABLE ONLY public.document_editable_draft_states
    ADD CONSTRAINT document_editable_draft_states_pkey PRIMARY KEY (document_id);

ALTER TABLE ONLY public.document_editables_draft
    ADD CONSTRAINT document_editables_draft_pkey PRIMARY KEY (document_id, name);

ALTER TABLE ONLY public.document_editables
    ADD CONSTRAINT document_editables_pkey PRIMARY KEY (document_id, name);

ALTER TABLE ONLY public.documents
    ADD CONSTRAINT documents_parent_id_key_key UNIQUE (parent_id, key);

ALTER TABLE ONLY public.documents
    ADD CONSTRAINT documents_path_key UNIQUE (path);

ALTER TABLE ONLY public.documents
    ADD CONSTRAINT documents_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.element_locks
    ADD CONSTRAINT element_locks_pkey PRIMARY KEY (element_kind, element_id);

ALTER TABLE ONLY public.element_notes
    ADD CONSTRAINT element_notes_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.element_properties
    ADD CONSTRAINT element_properties_pkey PRIMARY KEY (element_kind, element_id, key);

ALTER TABLE ONLY public.element_schedules
    ADD CONSTRAINT element_schedules_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.element_tags
    ADD CONSTRAINT element_tags_pkey PRIMARY KEY (element_kind, element_id, tag_id);

ALTER TABLE ONLY public.element_workflow_states
    ADD CONSTRAINT element_workflow_states_pkey PRIMARY KEY (element_kind, element_id, workflow);

ALTER TABLE ONLY public.email_log
    ADD CONSTRAINT email_log_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.event_cursors
    ADD CONSTRAINT event_cursors_pkey PRIMARY KEY (subscriber);

ALTER TABLE ONLY public.event_log
    ADD CONSTRAINT event_log_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.field_collections
    ADD CONSTRAINT field_collections_pkey PRIMARY KEY (key);

ALTER TABLE ONLY public.form_rate_limits
    ADD CONSTRAINT form_rate_limits_pkey PRIMARY KEY (key);

ALTER TABLE ONLY public.languages
    ADD CONSTRAINT languages_pkey PRIMARY KEY (code);

ALTER TABLE ONLY public.login_attempts
    ADD CONSTRAINT login_attempts_pkey PRIMARY KEY (key);

ALTER TABLE ONLY public.login_challenges
    ADD CONSTRAINT login_challenges_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.newsletter_campaigns
    ADD CONSTRAINT newsletter_campaigns_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.newsletter_consent_events
    ADD CONSTRAINT newsletter_consent_events_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.newsletter_consents
    ADD CONSTRAINT newsletter_consents_confirmation_digest_key UNIQUE (confirmation_digest);

ALTER TABLE ONLY public.newsletter_consents
    ADD CONSTRAINT newsletter_consents_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.newsletter_consents
    ADD CONSTRAINT newsletter_consents_site_id_email_key UNIQUE (site_id, email);

ALTER TABLE ONLY public.newsletter_deliveries
    ADD CONSTRAINT newsletter_deliveries_campaign_id_consent_id_key UNIQUE (campaign_id, consent_id);

ALTER TABLE ONLY public.newsletter_deliveries
    ADD CONSTRAINT newsletter_deliveries_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.newsletter_delivery_attempts
    ADD CONSTRAINT newsletter_delivery_attempts_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.newsletter_delivery_attempts
    ADD CONSTRAINT newsletter_delivery_attempts_token_key UNIQUE (token);

ALTER TABLE ONLY public.newsletter_throttle
    ADD CONSTRAINT newsletter_throttle_pkey PRIMARY KEY (singleton);

ALTER TABLE ONLY public.newsletter_unsubscribe_tokens
    ADD CONSTRAINT newsletter_unsubscribe_tokens_pkey PRIMARY KEY (digest);

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.object_classes
    ADD CONSTRAINT object_classes_key_key UNIQUE (key);

ALTER TABLE ONLY public.object_classes
    ADD CONSTRAINT object_classes_name_key UNIQUE (name);

ALTER TABLE ONLY public.object_classes
    ADD CONSTRAINT object_classes_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.object_live_relations
    ADD CONSTRAINT object_live_relations_pkey PRIMARY KEY (source_id, field_name, target_type, target_id);

ALTER TABLE ONLY public.objects
    ADD CONSTRAINT objects_parent_id_key_key UNIQUE (parent_id, key);

ALTER TABLE ONLY public.objects
    ADD CONSTRAINT objects_path_key UNIQUE (path);

ALTER TABLE ONLY public.objects
    ADD CONSTRAINT objects_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.page_cache_changes
    ADD CONSTRAINT page_cache_changes_pkey PRIMARY KEY (scope, writer);

ALTER TABLE ONLY public.passkeys
    ADD CONSTRAINT passkeys_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.predefined_properties
    ADD CONSTRAINT predefined_properties_key_type_key UNIQUE (key, type);

ALTER TABLE ONLY public.predefined_properties
    ADD CONSTRAINT predefined_properties_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.quantity_values
    ADD CONSTRAINT quantity_values_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.recycle_bin
    ADD CONSTRAINT recycle_bin_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.redirects
    ADD CONSTRAINT redirects_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.redirects
    ADD CONSTRAINT redirects_site_id_source_key UNIQUE (site_id, source);

ALTER TABLE ONLY public.relations
    ADD CONSTRAINT relations_pkey PRIMARY KEY (source_type, source_id, field_name, target_type, target_id);

ALTER TABLE ONLY public.role_permissions
    ADD CONSTRAINT role_permissions_pkey PRIMARY KEY (role_id, permission);

ALTER TABLE ONLY public.role_workspaces
    ADD CONSTRAINT role_workspaces_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.role_workspaces
    ADD CONSTRAINT role_workspaces_role_id_element_type_path_prefix_key UNIQUE (role_id, element_type, path_prefix);

ALTER TABLE ONLY public.roles
    ADD CONSTRAINT roles_name_key UNIQUE (name);

ALTER TABLE ONLY public.roles
    ADD CONSTRAINT roles_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.select_options
    ADD CONSTRAINT select_options_pkey PRIMARY KEY (key);

ALTER TABLE ONLY public.sessions
    ADD CONSTRAINT sessions_pkey PRIMARY KEY (token);

ALTER TABLE ONLY public.settings
    ADD CONSTRAINT settings_pkey PRIMARY KEY (key);

ALTER TABLE ONLY public.site_domains
    ADD CONSTRAINT site_domains_pkey PRIMARY KEY (domain);

ALTER TABLE ONLY public.sites
    ADD CONSTRAINT sites_key_key UNIQUE (key);

ALTER TABLE ONLY public.sites
    ADD CONSTRAINT sites_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.static_routes
    ADD CONSTRAINT static_routes_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.studio_languages
    ADD CONSTRAINT studio_languages_pkey PRIMARY KEY (code);

ALTER TABLE ONLY public.studio_translations
    ADD CONSTRAINT studio_translations_pkey PRIMARY KEY (key, language);

ALTER TABLE ONLY public.tags
    ADD CONSTRAINT tags_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.thumbnail_configs
    ADD CONSTRAINT thumbnail_configs_name_key UNIQUE (name);

ALTER TABLE ONLY public.thumbnail_configs
    ADD CONSTRAINT thumbnail_configs_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.translations
    ADD CONSTRAINT translations_pkey PRIMARY KEY (domain, key, language);

ALTER TABLE ONLY public.user_grid_prefs
    ADD CONSTRAINT user_grid_prefs_pkey PRIMARY KEY (user_id, grid_key);

ALTER TABLE ONLY public.user_notifications
    ADD CONSTRAINT user_notifications_pkey PRIMARY KEY (user_id, notification_id);

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_pkey PRIMARY KEY (user_id, role_id);

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_email_key UNIQUE (email);

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_username_key UNIQUE (username);

ALTER TABLE ONLY public.version_drafts
    ADD CONSTRAINT version_drafts_pkey PRIMARY KEY (element_type, element_id, user_id);

ALTER TABLE ONLY public.versions
    ADD CONSTRAINT versions_element_type_element_id_version_number_key UNIQUE (element_type, element_id, version_number);

ALTER TABLE ONLY public.versions
    ADD CONSTRAINT versions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.video_renditions
    ADD CONSTRAINT video_renditions_asset_id_config_name_variant_key UNIQUE (asset_id, config_name, variant);

ALTER TABLE ONLY public.video_renditions
    ADD CONSTRAINT video_renditions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.video_thumbnail_configs
    ADD CONSTRAINT video_thumbnail_configs_name_key UNIQUE (name);

ALTER TABLE ONLY public.video_thumbnail_configs
    ADD CONSTRAINT video_thumbnail_configs_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.website_settings
    ADD CONSTRAINT website_settings_pkey PRIMARY KEY (id);

CREATE INDEX asset_versions_asset ON public.asset_versions USING btree (asset_id, version DESC);

CREATE INDEX assets_parent ON public.assets USING btree (parent_id);

CREATE INDEX assets_path_prefix ON public.assets USING btree (path text_pattern_ops);

CREATE INDEX assets_path_trgm ON public.assets USING gin (path public.gin_trgm_ops);

CREATE INDEX auth_identities_user_idx ON public.auth_identities USING btree (user_id);

CREATE INDEX content_references_target ON public.content_references USING btree (target_type, target_id);

CREATE INDEX documents_link_asset ON public.documents USING btree (link_asset_id);

CREATE INDEX documents_link_document ON public.documents USING btree (link_document_id);

CREATE INDEX documents_og_image ON public.documents USING btree (og_image_asset_id);

CREATE INDEX documents_parent ON public.documents USING btree (site_id, parent_id, published, sort_index);

CREATE INDEX documents_path_prefix ON public.documents USING btree (path text_pattern_ops);

CREATE INDEX documents_path_trgm ON public.documents USING gin (path public.gin_trgm_ops);

CREATE INDEX documents_site ON public.documents USING btree (site_id);

CREATE INDEX documents_translation ON public.documents USING btree (translation_group_id);

CREATE INDEX element_schedules_due ON public.element_schedules USING btree (scheduled_at) WHERE (executed_at IS NULL);

CREATE INDEX email_log_recent ON public.email_log USING btree (sent_at DESC);

CREATE INDEX event_log_created_idx ON public.event_log USING btree (created_at);

CREATE INDEX event_log_element_idx ON public.event_log USING btree (kind, element_id, id DESC) WHERE (element_id > 0);

CREATE INDEX event_log_name_idx ON public.event_log USING btree (name, id DESC);

CREATE INDEX form_rate_limits_expiry ON public.form_rate_limits USING btree (expires_at);

CREATE INDEX idx_element_notes_element ON public.element_notes USING btree (element_kind, element_id);

CREATE INDEX idx_element_properties_element ON public.element_properties USING btree (element_kind, element_id);

CREATE INDEX idx_element_tags_element ON public.element_tags USING btree (element_kind, element_id);

CREATE INDEX idx_element_tags_tag ON public.element_tags USING btree (tag_id);

CREATE INDEX login_attempts_expiry ON public.login_attempts USING btree (last_failure);

CREATE INDEX login_challenges_user_exp_idx ON public.login_challenges USING btree (user_id, kind, expires_at);

CREATE INDEX newsletter_consent_events_consent_id ON public.newsletter_consent_events USING btree (consent_id);

CREATE INDEX newsletter_deliveries_lease ON public.newsletter_deliveries USING btree (lease_expires_at) WHERE (status = 'sending'::text);

CREATE INDEX newsletter_deliveries_pending ON public.newsletter_deliveries USING btree (campaign_id, id) WHERE (status = 'pending'::text);

CREATE INDEX newsletter_delivery_attempts_delivery ON public.newsletter_delivery_attempts USING btree (delivery_id, id);

CREATE UNIQUE INDEX newsletter_delivery_attempts_one_sending ON public.newsletter_delivery_attempts USING btree (delivery_id) WHERE (status = 'sending'::text);

CREATE INDEX newsletter_unsubscribe_tokens_consent_id ON public.newsletter_unsubscribe_tokens USING btree (consent_id);

CREATE INDEX notifications_user ON public.notifications USING btree (user_id, created_at DESC);

CREATE INDEX object_live_relations_target ON public.object_live_relations USING btree (target_type, target_id);

CREATE INDEX object_versions_snapshot_trgm ON public.versions USING gin (((snapshot)::text) public.gin_trgm_ops) WHERE (element_type = 'object'::text);

CREATE INDEX objects_class_id ON public.objects USING btree (class_id);

CREATE INDEX objects_data_gin ON public.objects USING gin (data jsonb_path_ops);

CREATE INDEX objects_data_text_trgm ON public.objects USING gin (((data)::text) public.gin_trgm_ops);

CREATE INDEX objects_key_trgm ON public.objects USING gin (key public.gin_trgm_ops);

CREATE INDEX objects_parent ON public.objects USING btree (parent_id);

CREATE INDEX objects_path_prefix ON public.objects USING btree (path text_pattern_ops);

CREATE INDEX objects_path_trgm ON public.objects USING gin (path public.gin_trgm_ops);

CREATE INDEX objects_updated ON public.objects USING btree (updated_at DESC);

CREATE INDEX passkeys_user_idx ON public.passkeys USING btree (user_id);

CREATE INDEX recycle_bin_kind ON public.recycle_bin USING btree (element_kind, deleted_at DESC);

CREATE INDEX redirects_lookup_idx ON public.redirects USING btree (site_id, active, priority DESC);

CREATE INDEX relations_target ON public.relations USING btree (target_type, target_id);

CREATE INDEX role_workspaces_lookup ON public.role_workspaces USING btree (role_id, element_type, path_prefix text_pattern_ops);

CREATE INDEX sessions_expiry_idx ON public.sessions USING btree (expiry);

CREATE UNIQUE INDEX sites_one_default ON public.sites USING btree (is_default) WHERE is_default;

CREATE UNIQUE INDEX sites_unique_root ON public.sites USING btree (root_document_id) WHERE (root_document_id IS NOT NULL);

CREATE UNIQUE INDEX static_routes_name_idx ON public.static_routes USING btree (COALESCE(site_id, (0)::bigint), name);

CREATE INDEX studio_translations_language_key ON public.studio_translations USING btree (language, key);

CREATE INDEX translations_language_domain_key ON public.translations USING btree (language, domain, key);

CREATE INDEX user_notifications_notification ON public.user_notifications USING btree (notification_id);

CREATE INDEX versions_created ON public.versions USING btree (created_at);

CREATE INDEX versions_element ON public.versions USING btree (element_type, element_id, version_number DESC);

CREATE INDEX video_renditions_asset_idx ON public.video_renditions USING btree (asset_id, config_name);

CREATE UNIQUE INDEX website_settings_unique ON public.website_settings USING btree (site_id, name, COALESCE(language, ''::text)) NULLS NOT DISTINCT;

ALTER TABLE ONLY public.asset_versions
    ADD CONSTRAINT asset_versions_asset_id_fkey FOREIGN KEY (asset_id) REFERENCES public.assets(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.asset_versions
    ADD CONSTRAINT asset_versions_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.assets
    ADD CONSTRAINT assets_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.assets
    ADD CONSTRAINT assets_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES public.assets(id);

ALTER TABLE ONLY public.auth_identities
    ADD CONSTRAINT auth_identities_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.content_references
    ADD CONSTRAINT content_references_document_id_fkey FOREIGN KEY (document_id) REFERENCES public.documents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.document_editable_draft_states
    ADD CONSTRAINT document_editable_draft_states_document_id_fkey FOREIGN KEY (document_id) REFERENCES public.documents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.document_editables
    ADD CONSTRAINT document_editables_document_id_fkey FOREIGN KEY (document_id) REFERENCES public.documents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.document_editables_draft
    ADD CONSTRAINT document_editables_draft_document_id_fkey FOREIGN KEY (document_id) REFERENCES public.documents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.documents
    ADD CONSTRAINT documents_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.documents
    ADD CONSTRAINT documents_language_fkey FOREIGN KEY (language) REFERENCES public.languages(code);

ALTER TABLE ONLY public.documents
    ADD CONSTRAINT documents_link_asset_id_fkey FOREIGN KEY (link_asset_id) REFERENCES public.assets(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.documents
    ADD CONSTRAINT documents_link_document_id_fkey FOREIGN KEY (link_document_id) REFERENCES public.documents(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.documents
    ADD CONSTRAINT documents_og_image_fkey FOREIGN KEY (og_image_asset_id) REFERENCES public.assets(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.documents
    ADD CONSTRAINT documents_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES public.documents(id);

ALTER TABLE ONLY public.documents
    ADD CONSTRAINT documents_site_id_fkey FOREIGN KEY (site_id) REFERENCES public.sites(id);

ALTER TABLE ONLY public.element_locks
    ADD CONSTRAINT element_locks_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.element_notes
    ADD CONSTRAINT element_notes_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.element_schedules
    ADD CONSTRAINT element_schedules_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.element_tags
    ADD CONSTRAINT element_tags_tag_id_fkey FOREIGN KEY (tag_id) REFERENCES public.tags(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.element_workflow_states
    ADD CONSTRAINT element_workflow_states_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.email_log
    ADD CONSTRAINT email_log_document_id_fkey FOREIGN KEY (document_id) REFERENCES public.documents(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.email_log
    ADD CONSTRAINT email_log_sent_by_fkey FOREIGN KEY (sent_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.login_challenges
    ADD CONSTRAINT login_challenges_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.newsletter_campaigns
    ADD CONSTRAINT newsletter_campaigns_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.newsletter_campaigns
    ADD CONSTRAINT newsletter_campaigns_document_id_fkey FOREIGN KEY (document_id) REFERENCES public.documents(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.newsletter_campaigns
    ADD CONSTRAINT newsletter_campaigns_site_id_fkey FOREIGN KEY (site_id) REFERENCES public.sites(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.newsletter_consent_events
    ADD CONSTRAINT newsletter_consent_events_consent_id_fkey FOREIGN KEY (consent_id) REFERENCES public.newsletter_consents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.newsletter_consents
    ADD CONSTRAINT newsletter_consents_site_id_fkey FOREIGN KEY (site_id) REFERENCES public.sites(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.newsletter_deliveries
    ADD CONSTRAINT newsletter_deliveries_campaign_id_fkey FOREIGN KEY (campaign_id) REFERENCES public.newsletter_campaigns(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.newsletter_deliveries
    ADD CONSTRAINT newsletter_deliveries_consent_id_fkey FOREIGN KEY (consent_id) REFERENCES public.newsletter_consents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.newsletter_deliveries
    ADD CONSTRAINT newsletter_deliveries_object_id_fkey FOREIGN KEY (object_id) REFERENCES public.objects(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.newsletter_delivery_attempts
    ADD CONSTRAINT newsletter_delivery_attempts_delivery_id_fkey FOREIGN KEY (delivery_id) REFERENCES public.newsletter_deliveries(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.newsletter_delivery_attempts
    ADD CONSTRAINT newsletter_delivery_attempts_email_log_id_fkey FOREIGN KEY (email_log_id) REFERENCES public.email_log(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.newsletter_unsubscribe_tokens
    ADD CONSTRAINT newsletter_unsubscribe_tokens_consent_id_fkey FOREIGN KEY (consent_id) REFERENCES public.newsletter_consents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.object_live_relations
    ADD CONSTRAINT object_live_relations_source_id_fkey FOREIGN KEY (source_id) REFERENCES public.objects(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.objects
    ADD CONSTRAINT objects_class_id_fkey FOREIGN KEY (class_id) REFERENCES public.object_classes(id);

ALTER TABLE ONLY public.objects
    ADD CONSTRAINT objects_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.objects
    ADD CONSTRAINT objects_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES public.objects(id);

ALTER TABLE ONLY public.passkeys
    ADD CONSTRAINT passkeys_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.recycle_bin
    ADD CONSTRAINT recycle_bin_deleted_by_fkey FOREIGN KEY (deleted_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.redirects
    ADD CONSTRAINT redirects_site_id_fkey FOREIGN KEY (site_id) REFERENCES public.sites(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.role_permissions
    ADD CONSTRAINT role_permissions_role_id_fkey FOREIGN KEY (role_id) REFERENCES public.roles(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.role_workspaces
    ADD CONSTRAINT role_workspaces_role_id_fkey FOREIGN KEY (role_id) REFERENCES public.roles(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.site_domains
    ADD CONSTRAINT site_domains_site_id_fkey FOREIGN KEY (site_id) REFERENCES public.sites(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.sites
    ADD CONSTRAINT sites_default_language_fkey FOREIGN KEY (default_language) REFERENCES public.languages(code);

ALTER TABLE ONLY public.sites
    ADD CONSTRAINT sites_error_document_id_fkey FOREIGN KEY (error_document_id) REFERENCES public.documents(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sites
    ADD CONSTRAINT sites_root_document_id_fkey FOREIGN KEY (root_document_id) REFERENCES public.documents(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.static_routes
    ADD CONSTRAINT static_routes_document_id_fkey FOREIGN KEY (document_id) REFERENCES public.documents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.static_routes
    ADD CONSTRAINT static_routes_site_id_fkey FOREIGN KEY (site_id) REFERENCES public.sites(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.studio_translations
    ADD CONSTRAINT studio_translations_language_fkey FOREIGN KEY (language) REFERENCES public.studio_languages(code) ON DELETE CASCADE;

ALTER TABLE ONLY public.tags
    ADD CONSTRAINT tags_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES public.tags(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.translations
    ADD CONSTRAINT translations_language_fkey FOREIGN KEY (language) REFERENCES public.languages(code) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_grid_prefs
    ADD CONSTRAINT user_grid_prefs_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_notifications
    ADD CONSTRAINT user_notifications_notification_id_fkey FOREIGN KEY (notification_id) REFERENCES public.notifications(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_notifications
    ADD CONSTRAINT user_notifications_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_role_id_fkey FOREIGN KEY (role_id) REFERENCES public.roles(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.version_drafts
    ADD CONSTRAINT version_drafts_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.versions
    ADD CONSTRAINT versions_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.video_renditions
    ADD CONSTRAINT video_renditions_asset_id_fkey FOREIGN KEY (asset_id) REFERENCES public.assets(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.website_settings
    ADD CONSTRAINT website_settings_site_id_fkey FOREIGN KEY (site_id) REFERENCES public.sites(id) ON DELETE CASCADE;

-- Installation defaults

INSERT INTO public.languages (code, name, is_default, active) VALUES ('de', 'Deutsch', TRUE, TRUE);

INSERT INTO public.settings (key, value) VALUES
  ('date_format', '"d.m.Y"'),
  ('site_name', '"TonkaGo"'),
  ('versions.keep_steps_documents', '10'),
  ('versions.keep_steps_assets', '10'),
  ('versions.keep_steps_objects', '10');

INSERT INTO public.sites (key, name, default_language) VALUES ('default', 'Standard', 'de');

-- Default homepage (root page of the default site): created firmly
-- at first installation with fixed ID 1, published and locked, so a
-- fresh database always starts with a usable "/" document.
-- Existing databases are already past this migration and unaffected.
INSERT INTO public.documents (id, site_id, key, path, type, language, published, locked, sort_index)
OVERRIDING SYSTEM VALUE
VALUES (
    1,
    (SELECT id FROM public.sites WHERE key = 'default'),
    'start',
    '/',
    'document',
    'de',
    true,
    true,
    0
);

UPDATE public.sites
SET root_document_id = 1
WHERE key = 'default';

SELECT setval(pg_get_serial_sequence('public.documents', 'id'), 1, true);

INSERT INTO public.thumbnail_configs (name, width, height, mode, format, quality) VALUES
  ('thumb', 400, 300, 'focus', 'jpeg', 82),
  ('teaser', 800, 600, 'focus', 'jpeg', 85);

INSERT INTO public.newsletter_throttle (singleton) VALUES (true);

INSERT INTO public.studio_languages (code) VALUES ('en'), ('de'), ('fr'), ('it'), ('es');

INSERT INTO public.video_thumbnail_configs (name, width, height, mode, format, quality, high_resolution, frame_time, poster_format)
SELECT 'poster', 1280, 0, 'fit', 'auto', 82, 1, 1, 'jpeg'
WHERE NOT EXISTS (SELECT 1 FROM public.video_thumbnail_configs WHERE name = 'poster');

INSERT INTO public.object_classes (name, definition, key, group_name)
SELECT 'NewsletterCampaign', '{
  "name": "NewsletterCampaign",
  "fields": [
    {"name": "campaign_id", "type": "number", "required": true, "title": "Kampagne-ID"},
    {"name": "status", "type": "select", "required": true, "options": ["queued", "running", "paused", "completed", "error"], "title": "Status"},
    {"name": "subject", "type": "input", "title": "Betreff"},
    {"name": "sender", "type": "input", "title": "Absender"},
    {"name": "email_document", "type": "relation", "title": "E-Mail-Vorlage", "allowed": ["document"], "allowed_document_types": ["email"]},
    {"name": "recipients", "type": "relations", "title": "Empfänger", "allowed": ["object"]},
    {"name": "recipient_count", "type": "number", "title": "Empfängeranzahl"},
    {"name": "sent_count", "type": "number", "title": "Versendet"},
    {"name": "failed_count", "type": "number", "title": "Fehlgeschlagen"}
  ]
}'::jsonb, 'newsletter_campaign', 'Newsletter'
WHERE NOT EXISTS (SELECT 1 FROM public.object_classes WHERE key = 'newsletter_campaign');

-- Invalidate cached pages only after initialization.

-- +goose StatementBegin
CREATE FUNCTION public.touch_page_cache(dependency text) RETURNS void
    LANGUAGE sql
    AS $$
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
CREATE FUNCTION public.page_cache_changed() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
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

CREATE TRIGGER page_cache_change AFTER INSERT OR DELETE OR UPDATE ON public.assets FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR DELETE OR UPDATE ON public.content_references FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR DELETE OR UPDATE ON public.document_editables FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR DELETE OR UPDATE ON public.documents FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR DELETE OR UPDATE ON public.element_properties FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR DELETE OR UPDATE ON public.languages FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR DELETE OR UPDATE ON public.object_classes FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR DELETE OR UPDATE ON public.objects FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR DELETE OR UPDATE ON public.settings FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR DELETE OR UPDATE ON public.sites FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR DELETE OR UPDATE OR TRUNCATE ON public.studio_translations FOR EACH STATEMENT EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR DELETE OR UPDATE ON public.thumbnail_configs FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR DELETE OR UPDATE ON public.translations FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR DELETE OR UPDATE ON public.video_thumbnail_configs FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();

CREATE TRIGGER page_cache_change AFTER INSERT OR DELETE OR UPDATE ON public.website_settings FOR EACH ROW EXECUTE FUNCTION public.page_cache_changed();
