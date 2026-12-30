# What is connected to what

![Requests enter through app.go and reach internal/web, internal/admin or a bundle. Your code uses site, bundles use bundle.Host. Everything meets in internal/service.](images/tonkago-connections.png)

This page is for developers. It shows the connections as they are in the code of
Core v1.0.0-rc.14 and in the bundles on 30 December 2026. For an introduction,
read [How TonkaGo works](how-it-works.md).

## Which address leads where

| Address | Handled by | Code |
|---|---|---|
| `/` and everything not listed below | `internal/web` | [app.go:1222](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app.go#L1222) |
| `/admin` | the Studio, as static files | [internal/admin/router.go:283](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/internal/admin/router.go#L283) |
| `/admin/api/v1` | `internal/admin`, the API of the Studio | [internal/admin/router.go:189](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/internal/admin/router.go#L189) |
| `/admin/plugins/<key>` | `internal/admin` checks, then the `AdminHandler()` of the bundle | [internal/admin/router.go:194](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/internal/admin/router.go#L194) |
| `/b/<key>/…` | the `PublicRoutes()` of the bundle | [app_bundles.go:22](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app_bundles.go#L22) |
| `/_tonkago/share/…`, preview links | `internal/admin` | [app.go:1221](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app.go#L1221) |

Before a bundle gets a request under `/admin/plugins/<key>`, the Core checks the
session, the rights of the user and, for changes, the CSRF token. Requests under
`/b/<key>/…` are public. There the bundle does its own checks, for example the
API key in Headless.

## Your code

The project passes its controllers, actions, events and jobs to the Core at
start. They work with the public package `site`. Its interfaces for data
objects, e-mails and files are built in `internal/service`
([internal/service/page_objects.go:26](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/internal/service/page_objects.go#L26)).

Forms on the website also take this path: the project registers the `Page` or
`Brick` controller of the Forms bundle, so Forms has no public address of its own.

## What a bundle gives the Core

At start the Core checks which of these interfaces a bundle has, and connects it.

| Interface | The Core | Code | Forms | Shop | SEO | PIM | Newsletter | AI | Headless |
|---|---|---|:-:|:-:|:-:|:-:|:-:|:-:|:-:|
| `bundle.HostAware` | hands over the Host | [app.go:1020](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app.go#L1020) | ● | ● | ● | ● | ● | ● | ● |
| `tonkago.LabelProvider` | translates the texts of the bundle | [bundle_labels.go:10](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/bundle_labels.go#L10) | ● | ● | ● | ● | ● | ● | ● |
| `bundle.MigrationProvider` | creates its own tables | [app_bundles.go:207](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app_bundles.go#L207) |  |  | ● | ● | ● | ● | ● |
| `bundle.PublicRouteProvider` | serves `/b/<key>/…` | [app.go:1198](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app.go#L1198) |  | ● |  |  | ● | ● | ● |
| `bundle.CronJobProvider` | runs jobs at fixed times | [app.go:1185](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app.go#L1185) |  | ● |  |  | ● | ● |  |
| `bundle.WorkerProvider` | starts background work | [app.go:1176](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app.go#L1176) |  |  |  |  |  | ● |  |
| `tonkago.EventSubscriber` | delivers events | [app_events.go:103](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app_events.go#L103) |  |  |  |  |  | ● | ● |
| `tonkago.HookProvider` | runs checks before and after a save | [app.go:481](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app.go#L481) |  | ● |  |  |  |  |  |
| `bundle.BrickProvider` | loads its bricks | [app_bundles.go:83](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app_bundles.go#L83) |  | ● |  |  | ● |  |  |
| `bundle.BrickControllerProvider` | runs the code of its bricks | [app_bundles.go:181](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app_bundles.go#L181) |  | ● |  |  | ● |  |  |
| `bundle.PageControllerProvider` | runs the code of its pages | [app_bundles.go:134](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app_bundles.go#L134) |  | ● |  |  |  |  |  |
| `bundle.TemplateProvider` | loads its templates | [app_bundles.go:110](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app_bundles.go#L110) |  | ● |  |  |  |  |  |
| `bundle.TranslationProvider` | installs its website texts | [app_bundles.go:158](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app_bundles.go#L158) |  | ● |  |  |  |  |  |
| `tonkago.HeadProvider` | adds HTML to the page head | [app.go:1179](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app.go#L1179) |  |  | ● |  |  |  |  |
| `bundle.NewsletterProvider` | offers sign-up to forms | [app.go:1036](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app.go#L1036) |  |  |  |  | ● |  |  |
| `tonkago.IntegrationProvider` | adds actions to the Studio | [app.go:1129](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app.go#L1129) |  |  |  |  |  | ● |  |
| `bundle.NavigationFilter` | hides menu entries | [app.go:1152](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/app.go#L1152) |  | ● |  |  |  |  |  |

## What a bundle calls in the Core

Every bundle gets a `bundle.Host`
([bundle/bundle.go](https://github.com/TonkaGo/TonkaGoCore/blob/v1.0.0-rc.14/bundle/bundle.go#L218)).
`internal/bundlehost` implements it with `internal/service`. No bundle imports an
`internal` package of the Core.

### Methods of `Host`

| Method | Forms | Shop | SEO | PIM | Newsletter | AI | Headless |
|---|:-:|:-:|:-:|:-:|:-:|:-:|:-:|
| `AccessFromRequest` | ● |  | ● | ● | ● | ● | ● |
| `UserAccess` |  |  |  |  |  | ● | ● |
| `SystemAccess` | ● | ● |  |  | ● | ● |  |
| `Can` | ● |  |  |  | ● | ● | ● |
| `ListObjects` | ● |  |  |  |  | ● | ● |
| `GetObject` | ● | ● |  | ● | ● | ● | ● |
| `CreateObject` | ● | ● |  |  | ● | ● |  |
| `UpdateObject` |  | ● |  |  | ● | ● |  |
| `PublishObject` | ● | ● |  |  |  | ● |  |
| `UnpublishObject` |  |  |  |  |  | ● |  |
| `DeleteObject` |  |  |  |  |  | ● |  |
| `EnsureFolder` | ● | ● |  |  | ● | ● |  |
| `ListDocuments` |  |  |  |  | ● | ● |  |
| `GetDocument` | ● |  |  |  |  | ● |  |
| `DocumentEditables` |  |  |  |  |  | ● | ● |
| `CreateDocument` |  | ● |  |  |  | ● |  |
| `SaveDocumentEditables` |  |  |  |  |  | ● |  |
| `UpdateDocumentSettings` |  |  |  |  |  | ● |  |
| `PublishDocument` |  | ● |  |  |  | ● |  |
| `UnpublishDocument` |  |  |  |  |  | ● |  |
| `DeleteDocument` |  | ● |  |  |  | ● |  |
| `GetAsset` |  |  |  | ● |  | ● | ● |
| `Classes` | ● | ● |  | ● |  | ● | ● |
| `Languages` | ● | ● |  | ● |  | ● |  |
| `SendMail` |  | ● |  |  | ● | ● | ● |
| `DB` |  | ● | ● | ● | ● | ● | ● |

### Further interfaces

A bundle asks for these only when it needs them.

| Interface | Methods in use | Forms | Shop | SEO | PIM | Newsletter | AI | Headless |
|---|---|:-:|:-:|:-:|:-:|:-:|:-:|:-:|
| `ActionHost` | `BeforeAction`, `EmitAction` |  |  |  |  |  | ● |  |
| `AssetCheckHost` | `AssetAvailability` |  |  |  |  |  | ● |  |
| `CaptchaHost` | `Captcha`, `SaveCaptcha` | ● |  |  |  |  |  |  |
| `DirectoryHost` | `Directory`, `UserRoleIDs` |  |  |  |  |  | ● |  |
| `DocumentDraftHost` | `DraftEditables`, `SaveDraftEditables` |  |  |  |  |  | ● |  |
| `DocumentIterator` | `EachDocument` |  |  |  |  |  |  | ● |
| `DocumentLinkHost` | `LinkTranslation` |  | ● |  |  |  |  |  |
| `DocumentSettingsHost` | `PatchDocumentSettings` |  | ● |  |  |  | ● |  |
| `DocumentThemeHost` | `ReadThemeSource`, `ThemeAccess` |  |  |  |  |  | ● |  |
| `DocumentTranslationHost` | `TranslateDocumentBranch` |  |  |  |  |  | ● |  |
| `DocumentURLHost` | `DocumentURL` | ● | ● |  |  |  |  |  |
| `EditableBatchHost` | `DocumentEditablesBatch` |  |  |  |  |  | ● |  |
| `EventHost` | `EmitEvent` |  |  |  |  | ● |  |  |
| `ImageAssetHost` | `ImageForEdit`, `SaveImageVersion` |  |  |  |  |  | ● |  |
| `ImageImportHost` | `ImportImage` |  |  |  |  |  | ● | ● |
| `MailHost` | `MailDocument`, `MailStatus`, `SendRenderedMail` |  |  |  |  | ● | ● | ● |
| `MailProfileHost` | `MailProfile`, `MailProfiles`, `UserAccess` |  |  |  |  | ● | ● | ● |
| `ObjectImportHost` | `ImportObject`, `ObjectID` | ● |  |  | ● |  | ● | ● |
| `ObjectQueryHost` | `ClassDetail`, `EachObject` | ● | ● |  | ● | ● | ● | ● |
| `ObjectStateHost` | `ChildStates`, `ObjectState` | ● |  |  | ● |  | ● |  |
| `ProjectFilesHost` | `ApplyProjectFiles`, `ProjectFiles`, `ReadProjectFile` |  |  |  |  |  | ● |  |
| `PublishedContentHost` | `PublishedDocument` |  |  |  |  |  |  | ● |
| `RateLimitHost` | `AllowClient` |  |  |  |  | ● | ● |  |
| `SchemaHost` | `InstallSchema` | ● | ● |  |  |  |  |  |
| `SiteHost` | `Site` |  |  |  |  | ● |  |  |
| `TranslationHost` | `RegisterTranslations` | ● |  |  |  |  |  |  |
| `VideoImportHost` | `ImportVideo` |  |  |  |  |  | ● |  |

### Tables and outside connections

| Bundle | Own tables | Connects to |
|---|---|---|
| Forms | none, entries are data objects | |
| Shop | none, orders are data objects; `DB()` is only used for locks | |
| SEO | `seo_settings` | |
| PIM | `pim_channels` | |
| Newsletter | 9 tables `newsletter_*` | |
| AI | 12 tables `ai_*` | AI providers, image sources, addresses called by automations |
| Headless | `headless_apps`, `headless_keys` | webhooks configured in the project |

E-mails from bundles go through the Core.

## Packages inside the Core

An entry means that the package on the left imports the ones on the right. The
picture shows the main paths, this table shows all of them.

| Package | Imports |
|---|---|
| `bundle` | `internal/bundleaccess`, `internal/core`, `internal/jobs`, `site` |
| `internal/admin` | `bundle`, `internal/bundleaccess`, `internal/core`, `internal/core/fields`, `internal/core/htmlsan`, `internal/core/versioning`, `internal/errorlog`, `internal/eventbus`, `internal/events`, `internal/formview`, `internal/httpsec`, `internal/jobs`, `internal/mail`, `internal/messages`, `internal/render`, `internal/search`, `internal/service`, `internal/store`, `internal/store/sqlc`, `internal/web`, `site`, `site/form` |
| `internal/bootstrap` | `internal/core`, `internal/eventbus`, `internal/jobs`, `internal/search`, `internal/service`, `internal/store`, `internal/store/sqlc` |
| `internal/bundleaccess` | `internal/core` |
| `internal/bundlehost` | `bundle`, `internal/bundleaccess`, `internal/core`, `internal/core/fields`, `internal/editables`, `internal/eventbus`, `internal/hooks`, `internal/jobs`, `internal/mail`, `internal/render`, `internal/service`, `internal/store`, `site` |
| `internal/cli` | `internal/core`, `internal/service`, `internal/store`, `internal/store/sqlc` |
| `internal/core/fields` | `internal/core/htmlsan` |
| `internal/core/versioning` | `internal/core` |
| `internal/editables` | `internal/core`, `internal/core/htmlsan` |
| `internal/errorlog` | `internal/store/sqlc` |
| `internal/eventbus` | `internal/store/sqlc` |
| `internal/formview` | `site`, `site/form` |
| `internal/imaging` | `internal/core` |
| `internal/jobs` | `internal/events` |
| `internal/render` | `i18n`, `internal/core`, `internal/editables`, `internal/formview`, `internal/imaging`, `site`, `site/pager` |
| `internal/search` | `bundle/outbound` |
| `internal/service` | `bundle/outbound`, `bundle/secret`, `internal/cache`, `internal/core`, `internal/core/fields`, `internal/core/htmlsan`, `internal/core/versioning`, `internal/editables`, `internal/errorlog`, `internal/eventbus`, `internal/events`, `internal/hooks`, `internal/imaging`, `internal/jobs`, `internal/mail`, `internal/messages`, `internal/render`, `internal/search`, `internal/staticroute`, `internal/storage`, `internal/store`, `internal/store/sqlc`, `site`, `site/form` |
| `internal/store` | `internal/core`, `internal/core/fields`, `internal/core/versioning`, `internal/store/sqlc`, `migration` |
| `internal/web` | `internal/core`, `internal/editables`, `internal/formview`, `internal/httpsec`, `internal/messages`, `internal/render`, `internal/search`, `internal/service`, `internal/store`, `site`, `site/form` |
| `site` | `i18n`, `site/form`, `site/pager` |
| `site/form` | `i18n` |

`app.go` creates all parts and connects them. `internal/service` holds the rules,
`internal/store` the SQL. In a few places `internal/admin` and `internal/web` use
the database directly, for example to lock a page while it is saved, to clear the
page cache and in the check `/readyz`.
