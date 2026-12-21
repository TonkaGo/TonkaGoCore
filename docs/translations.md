# Translations

Page, layout, e-mail and brick templates (`html/template`) can translate texts:

```html
{{ .Doc.Translation.Translate "No images selected." }}
{{ .Doc.Translation.Translate "Cart" "shop" }}
{{ .Doc.Translation.Translate "Field title" "studio" }}
```

The optional second parameter is the domain. `messages` is the default for the
website. `studio` contains the texts of the studio. Bundles can use further
lowercase domains. Domain names may contain digits, underscores and dots. Keys
are case-sensitive.

The document language and its configured fallback chain decide the output (see
below). When the key is missing completely, the given text is the output.

Missing keys are created automatically in the default language when a
**signed-in user opens the studio preview**. Public requests do not write
anything, with one exception: texts in **embedded snippets** are also recorded
on public requests. Existing translations are never overwritten. An error while
saving stops the rendering. One render creates at most 128 missing keys.

Only texts passed to `Translate` are recorded. They are stored permanently, so
never pass personal data, search terms or other values a visitor can influence
as a key. Use fixed keys for dynamic content and print the content separately.

The studio shows the domains separately under **Translations**; you can select
additional bundle domains there. A CSV or XLIFF export covers the selected
domain and names it in the file. An import with a different domain is rejected.
Older files without a domain are imported into the selected domain. Changes
invalidate the SSR cache.

`.Doc.Translation.T "technical.key"` uses `messages` and does not record missing
keys. The former flat calls `.Doc.T` and `.Doc.Translate` no longer exist;
change existing templates to the namespace. Translations that were once shared
between website and studio exist in `messages` and, for existing studio labels,
also in `studio`. Both domains are independent of each other.

## Studio interface

The studio interface uses clean English keys (dot-case identifiers such as
`common.cancel` or `documents.publish`). The studio code uses `t("key")` or
`useT()` (`studio/src/studio/i18n`) with placeholders such as
`t("objects.count", { count })`. English is the fallback language: the build
generates `studio/src/studio/i18n/catalog.ts` with the English texts from
`translations/studio-en.csv` (`bun scripts/build-catalog.mjs`). When a key is
missing everywhere, the key itself stays visible.

The texts in the language of the signed-in user come from the `studio` domain of
the database and take precedence over the English fallback. Changing the
language in the profile reloads the texts. The studio languages are independent
of the page languages. English, German, French, Italian and Spanish are
included; further language codes are created when needed.

`bun scripts/extract-i18n.mjs > studio-keys.csv` (in the `studio/` folder) lists
all used keys as a CSV skeleton. `bun run build` generates the English fallback
again.

## Page languages and fallback chains

There are two separate kinds of languages:

- **Page languages** (studio: **Localization → Languages**; the system settings
  show the same records under **Localization & internationalization**): the
  languages of the website (codes such as `de`, `en`, `fr`, `de_CH`). Each
  language has a name, an active flag, a default flag, a mandatory flag and an
  **ordered fallback chain** (e.g. `fr → de → en`). The code is fixed after
  creation, because pages, localized fields and translation rows refer to it.
  You can change the name, the flags and the chain.
- **Studio language**: the interface language of the signed-in user (profile
  setting, one of the five studio languages from the catalogs). It is
  independent of the configured page languages.

When rendering, `Translate`/`T` and localized object fields use this chain:
**language of the page → its configured fallbacks → default language**
(duplicates removed, texts are loaded once per request). When a text is missing
in the whole chain, the given key text is the output of `Translate`.

New documents inherit their language automatically: an explicitly chosen
language wins, then the language of the parent document, then the default
language of the site. There is no global system setting for this. The studio
language remains a profile setting of each user.

## Catalogs

The command `tonkago translations install` installs the shipped catalogs. The
server process does not install catalogs at startup. There are three sources:

- **Core:** `translations/studio-<language>.csv` for the five CMS languages
  (embedded in the binary, like `MigrationsFS`).
- **Bricks:** the texts of the manifests (brick, fields, settings, options) get
  stable keys such as `brick.<key>.label`, `brick.<key>.fields.<field>.label`
  and `brick.<key>.settings.<field>.options.<value>.label` (values are URL
  encoded). The source language is English. Without a translation the studio
  shows the manifest text.
- **Bundles:** compiled bundles can implement the interface
  `bundle.TranslationProvider` and provide their own catalogs.

You can install and update them in two ways:

- **Command line:** `tonkago translations install` adds missing keys;
  `tonkago translations install --overwrite` replaces existing catalog texts
  with the shipped values.
- **Studio:** under **Translations**, domain `studio`, the button **Update
  catalogs** replaces existing catalog texts with the shipped values (with a
  confirmation dialog, right `settings.manage`). Your own keys stay untouched.
  Over the API, `POST /admin/api/v1/translations/catalogs` without
  `?overwrite=true` only adds missing keys.

Catalog keys can be translated but not deleted. For empty cells the studio shows
the shipped catalog text as a fallback. Catalog rows for page languages that are
not configured are skipped.

## Bundle translations

Run `tonkago translations install` after installing or updating bundles. This adds missing entries and keeps saved edits. In Studio, open **Translations**, select `studio`, then choose **Bundle · <name>**. Edit a cell, save and reload the affected view. The explicit `--overwrite` option resets existing catalog entries across bundles and Core.
