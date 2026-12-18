# Bundles als Erweiterungen

Bundles sind **kompilierte Go-Bundles** (ARCHITECTURE.md
§Erweiterbarkeit): Sie werden in das Projekt-Binary eingebaut
(`WithBundle`), nicht aus Datenordnern geladen und nicht dynamisch
ausgeführt. Core und Studio liefern keine Projekt-Bundles —
wiederverwendbare Funktionalität gehört in eigene Repos
(TonkaGoShop, TonkaGoNewsletter, TonkaGoAI). Ein Bundle braucht **keine
Core-/Studio-Änderung**: alles läuft über die öffentliche API des
Root-Pakets `tonkago` und des Pakets `github.com/tonkago/tonkago/bundle`.

> **Bundle-Integration ins Studio:** Wie ein Bundle seine Funktionen
> deklarativ ins Studio einhängt (Tabs, Menüs, Aktionen, Widgets) —
> inklusive Endpunkt-Vertrag, Beispielen und Sicherheitsregeln —
> beschreibt die Entwickler-Anleitung
> [bundle-integration.md](bundle-integration.md).

## Registrierung

```go
func main() {
	if err := tonkago.Run(os.Args[1:], os.Stdout,
		tonkago.WithBundle(mybundle.Bundle()),
	); err != nil {
		os.Exit(1)
	}
}
```

## Manifest und Plugin-Bereich

`BundleManifest` beschreibt Key, Name, Version, Navigation
(`parent` bildet Gruppen), Routen (`/admin/plugins/<key><path>`), die
Klassen- und Brick-Whitelist sowie `permissions` — globale Rollenrechte
(z. B. `"demo.manage"`), die jeder Studio-Benutzer für den
Plugin-Bereich braucht.

Mit `Group` (z. B. `"seo"`) landet ein Navigationseintrag direkt in der
gleichnamigen Gruppe des Studio-Verwaltungsmenüs. Die Gruppe „Erweiterungen"
nimmt nur Einträge ohne gültige Zuweisung auf und ist ausgeblendet, solange
sie leer ist.

Ein Navigationseintrag mit `Sidebar: true` erscheint zusätzlich in der
Studio-Symbolleiste. Das gilt auch als Iframe-Fallback, wenn das native
Studio-Modul des Bundles nicht geladen werden kann.

Der Admin-Handler wird hinter einer harten Pipeline betrieben:
Session-Prüfung, CSRF-Pflicht für alle nicht-lesenden Methoden
(`X-CSRF-Token`) und die Manifest-Permissions vor jedem Aufruf.

### Feine Rechte (eigene Rechte-Gruppe)

Ein Bundle mit mehreren Funktionen kann seine Rechte einzeln vergeben
(z. B. das KI-Bundle: Übersetzen, Inhalte, Bilder, Code …).

- **`AnyPermissions`:** Mindestens eines dieser Rechte öffnet den
  Plugin-Bereich (zusätzlich zu allen `Permissions`). Jeder Endpunkt
  prüft sein eigenes Recht über `Access.Has`.
- **`PermissionGroup` und `PermissionCatalog`:** Der Rollen-Editor zeigt
  die Rechte als eigene Gruppe (z. B. „KI“), mit Bezeichnung und
  Beschreibung. Beim Speichern einer Rolle sind alle Schlüssel aus
  Katalog, `Permissions` und `AnyPermissions` erlaubt.
- **`Permission` an Navigationseinträgen und Integrations-Deklarationen:**
  - Gilt für `Tabs`, `Nav`, `ContextMenus`, `EditorActions`,
    `WysiwygActions`, `DocumentPanels` und `ImageTools`.
  - Der Eintrag erscheint nur bei Benutzern mit diesem Recht.
    Alternativen trennt `|`; eines genügt (`"ai.images|ai.manage"`).
  - `/plugins` filtert die Navigation pro Benutzer.
  - Der Host erzeugt das Studio-Modul pro Anfrage. Deklarationen hinter
    einem fehlenden Recht werden gar nicht ausgeliefert.
- **Rechte an einzelne Personen:** Eine Rolle anlegen und der Person
  zuweisen.

### Übersetzte Bezeichnungen

Bezeichnungen in Manifest, Rechte-Katalog und Integration schreibt ein Bundle
auf Englisch. Mit `tonkago.LabelProvider` liefert es die Übersetzungen dazu:

```go
func (b *myBundle) Labels() map[string]map[string]string {
	return map[string]map[string]string{"de": {"Providers": "Anbieter"}}
}
```

Das Studio zeigt sie in der Sprache des Benutzers; ohne Eintrag bleibt der
englische Text. Für eigene Admin-Seiten setzt der Host den Request-Header
`X-Tonkago-Language` (zum Beispiel `de`).

`PageLabel` an einem Navigationseintrag mit Unterpunkten benennt dessen eigene
Seite im Menü: Die Gruppe heisst „KI“, ihr erster Eintrag „KI Studio“.

**Achtung Routing:** Der Host mountet den Handler am Bundle-Prefix,
reicht aber den **vollen Request-Pfad** durch
(chi-`Mount`-Verhalten). Handler matchen volle Pfade
(`/admin/plugins/<key>/...`).

## Optionale Erweiterungspunkte (Interfaces)

| Interface | Wirkung |
|---|---|
| `bundle.HostAware` | `BindHost(bundle.Host)` einmalig vor dem ersten Handler-Aufruf |
| `tonkago.LabelProvider` | Übersetzungen der deklarierten Bezeichnungen (`Labels()`, siehe oben) |
| `tonkago.HookProvider` | Lifecycle-Hooks (`Hooks() []tonkago.HookRegistration`) |
| `tonkago.EventSubscriber` | Event-Bus-Abos (`EventSubscriptions() []tonkago.EventSubscription`; dauerhaft, in Reihenfolge, mit Wiederholung; docs/events.md) |
| `bundle.EventHost` (am Host) | Eigene Events senden (`EmitEvent(ctx, "shop.order.paid", data)`) |
| `tonkago.FieldTypeProvider` | Eigene Objekt-Feldtypen (`FieldTypes() []tonkago.FieldTypeSpec`) |
| `bundle.WorkerProvider` | Hintergrund-Worker (`Start(ctx)`/`Stop(ctx)`; Start mit Server-Kontext, Stop beim Shutdown) |
| `bundle.PublicRouteProvider` | Öffentliche Routen unter `/b/<key><path>` (ohne Session). `Aliases` hält alte Adressen unter `/_tonkago/<key>/` am Leben, zum Beispiel für Links in bereits verschickten Mails |
| `bundle.NewsletterProvider` | liefert `c.Newsletter` der Seiten- und Brick-Formulare (`NewsletterSubscriber(siteID)`); ohne Bundle ist es `nil` |
| `bundle.MailHost` | Host-Erweiterung für Versand an viele Empfänger: `MailStatus`, `MailDocument` (E-Mail-Dokument einmal laden, pro Empfänger rendern) und `SendRenderedMail` (fertige Mail senden, optional mit `ListUnsubscribe` und `Data` für die Parameter im E-Mail-Log). SMTP, Debug-Umleitung und Mail-Log bleiben im Core; Empfänger, Warteschlange und Tempo gehören dem Bundle |
| `bundle.ObjectQueryHost` | Host-Erweiterung: `EachObject` liest beliebig viele Objekte seitenweise mit den Rechten des Aufrufers (Filter nach Klasse, IDs, Status, Daten), `ClassDetail` liefert die Felder einer Klasse |
| `bundle.SiteHost` | Host-Erweiterung: `Site(id)` mit Domains und `BaseURL` (Protokoll aus `TONKAGO_PUBLIC_SCHEME`) für Links in Mails |
| `bundle.RateLimitHost` | Host-Erweiterung: `AllowClient(r)` zählt öffentliche Aufrufe einer IP gegen das Formular-Limit |
| `bundle.MigrationProvider` | goose-Migrations-FS, angewendet nach den Core-Migrationen in der eigenen Versionstabelle `goose_bundle_<key>` (eigener Nummernkreis, z. B. `930001`; Nummern des Core wie `0001` gelten beim ersten Start als bereits angewendet und werden übersprungen) |
| `bundle.BrickProvider` | Eigene Area-Bricks im Binary (`Bricks() BrickSource`); Projekt-`bricks/<key>`-Ordner überschreibt sie (siehe Abschnitt unten) |
| `bundle.ProjectFilesHost` | kein Provider, sondern eine Host-Erweiterung: Theme-Dateien lesen und schreiben (siehe Host-API) |
| `bundle.DocumentDraftHost` | Host-Erweiterung: privater Editor-Entwurf eines Benutzers lesen und schreiben, ohne Version |
| `bundle.ImageImportHost` | Host-Erweiterung: ein externes Bild mit Copyright und Quelle als Asset anlegen (siehe Host-API) |
| `bundle.VideoImportHost` | Host-Erweiterung: ein externes Video mit Copyright und Quelle als Asset anlegen (siehe Host-API) |
| `bundle.ImageAssetHost` | Host-Erweiterung: Bild-Assets für externe Bearbeitung lesen und als neue Version speichern (siehe Host-API) |
| `bundle.DocumentSettingsHost` | Host-Erweiterung: einzelne Dokumenteinstellungen ändern (`PatchDocumentSettings`: SEO-Titel, SEO-Beschreibung, Navigationsname und -titel); alle anderen Einstellungen bleiben. Nötig sind das Speichern-Recht und bei veröffentlichten Seiten das Veröffentlichen-Recht |
| `bundle.DirectoryHost` | Host-Erweiterung: Benutzer und Rollen auflisten (nur Admin-Zugriff, ohne E-Mail) und die Rollen-IDs des eigenen Benutzers, z. B. für Limits pro Person oder Rolle |
| `bundle.BrickControllerProvider` | Go-Logik pro Brick-Typ (`BrickControllers() map[string]site.BrickController`): `Action` vor dem Template, `Submit` für das Formular im Brick (siehe `docs/controllers.md`, Brick-Controller). Zwei Bundles mit demselben Key brechen den Start ab; `tonkago.WithBrickController` im Projekt überschreibt |
| `bundle.CronJobProvider` | Wiederkehrende Aufgaben (`CronJobs()` mit `Every` oder `DailyAt`); der Core registriert und führt sie über den Scheduler aus (siehe Abschnitt unten) |
| `tonkago.HeadProvider` | Markup für den `<head>` öffentlicher Seiten (`HeadHTML(ctx, page)`, z. B. Analytics-Snippet oder Verifizierungs-Tag); erscheint dort, wo das Layout `{{ .Doc.SeoHead }}` ausgibt, nie in der Editor-Vorschau |
| `tonkago.DashboardProvider` | Karten für das Studio-Dashboard (`DashboardWidgets(ctx, userID)`): deklarative Kennzahlen und kurze Listen ohne Bundle-JS; das Bundle prüft die Rechte selbst, ein Fehler blendet nur seine Karten aus |
| `tonkago.IntegrationProvider` | Deklarative Studio-Integration (`Integration()`): Tabs, Navigation, Kontextmenüs, Editor-/WYSIWYG-Aktionen, Feld-Widgets — der Host generiert das Studio-Modul (siehe Abschnitt unten) |

**Sicherheit der Bundles:** Bundles laufen ausschliesslich über die permission-gescopeten Host-APIs (Manifest-`Permissions` werden im Studio und an den Routen geprüft); sie importieren keine Core-Interna (`internal/store`, `internal/service`, `internal/admin`) und erhalten keine Session-, Passwort- oder Store-Zugriffe. Neue Login-Methoden (OIDC, Passkeys, E-Mail-Code) stehen Bundles nicht offen — Auth bleibt Kernverantwortung; Bundles dürfen sich per `bundle.Host.Can` auf Rechte prüfen, aber keine eigenen Auth-Flows bauen.

## Datenbankzugriff (über den Core)

Bundles haben **keinen direkten Zugriff auf Core-Tabellen** — und
das ist gewollt: Der Core bleibt die einzige Schreibstelle für
Dokumente, Objekte, Klassen, Nutzer, Mail und Jobs. Die
`internal/`-Pakete des Cores sind für Bundle-Module nicht
importierbar (Go-Internal-Regel), es gibt keinen Pool und kein
sqlc im Bundle.

- **Kerndaten über die Host-API:** `bundle.Host` bietet
  rechte-gescopede Objekt-, Dokument- und Asset-Zugriffe,
  Sprachen, Klassenliste, `Can`-Rechteprüfungen, Mailversand sowie
  `Scheduler()`/`Jobs()` für Hintergrundaufgaben (siehe Host-API).
  Bundle-Adminseiten rufen zusätzlich die Core-Admin-API mit der
  Studio-Session auf (wie die Newsletter-UI).
- **Eigene Tabellen nur für eigenen Zustand:** Braucht ein Bundle
  transaktionale oder relationale Eigendaten, deklariert es sie
  per `MigrationProvider` (eigene Goose-Dateien; die Versionen
  landen in `goose_bundle_<key>`, nicht in `goose_db_version`) und
  greift über **`Host.DB()`** darauf zu: Exec/Query/QueryRow/Begin
  auf dem Pool des Cores, kein eigener Pool, keine eigene
  Verbindungs-URL. Muster: TonkaGoAI (`ai_providers`, `ai_flows`,
  `ai_translation_cache`). Core-Tabellen werden darüber per
  Konvention nicht gelesen oder geschrieben — dafür ist die Host-API
  da. Beim ersten Start übernimmt der Core Versionen, die das Bundle
  früher in `goose_db_version` eingetragen hat, in die eigene Tabelle
  (einmalig, advisory-gelockt).
- **Hintergrundaufgaben** laufen über `CronJobProvider` bzw.
  `Host.Scheduler()` statt eigener Goroutinen/Worker-Loops,
  damit sie im Scheduler-Status (`GET /jobs/schedules`,
  Studio → Verwaltung → Wartung → Cron-Jobs) sichtbar sind.

## Host-API (`bundle.Host`)

Jede Host-Methode bekommt ein `bundle.Access`. Der Wert ist **nicht
fälschbar**: Ein Bundle kann ihn nicht als Struct-Literal mit fremder
User-ID oder Admin-Flag bauen. Es gibt genau drei Quellen:

| Quelle | Verwendung |
|---|---|
| `host.AccessFromRequest(r)` | in Plugin-Handlern: der angemeldete Studio-Nutzer mit seinen Rechten (`bundle.ErrNoAccess` ausserhalb einer Plugin-Route) |
| `host.UserAccess(ctx, userID)` | Hintergrundarbeit im Namen eines Nutzers, z. B. der Besitzer einer Automation; aktuelle Rechte aus der DB, deaktivierte Nutzer werden abgelehnt |
| `host.SystemAccess("grund")` | echte Systemaufgaben (Cron, Webhooks); jede Schreiboperation damit wird mit Grund protokolliert |

Ein leeres `bundle.Access{}` hat keinerlei Rechte.
Lesende Aufrufe filtern nach den Rechten des Access. Schreibende
Aufrufe werden gegen die Klassendefinition validiert.

- Objekte: `Can`, `ListObjects` (Filter inkl. `CreatedSince`),
  `GetObject`, `CreateObject`, `UpdateObject`, `PublishObject`,
  `UnpublishObject`, `DeleteObject`, `EnsureFolder`
- Dokumente: `GetDocument`, `ListDocuments` (`DocumentFilter`: Typ,
  Sprache, veröffentlicht, Pfad-Präfix, Suche, `UpdatedSince`,
  Seiten bis 500), `DocumentEditables`, `CreateDocument`,
  `SaveDocumentEditables`, `PublishDocument`, `UnpublishDocument`,
  `UpdateDocumentSettings`, `DeleteDocument` (Editables werden wie
  ein Studio-Save validiert und sanitisiert)
- Assets: `GetAsset` (Metadaten, keine Binärdaten)
- `Languages` (Standardsprache zuerst), `Classes`
- `SendMail` (veröffentlichtes E-Mail-Dokument mit `.Data` und
  expliziten Empfängern; Debug-Umleitung gilt)
- `DB()`: Zugriff auf die **eigenen** Bundle-Tabellen (siehe oben)
- Hintergrund: `Scheduler()` (Jobs registrieren, Status lesen,
  Einzellauf auslösen) und `Jobs()` (aktuelle Hintergrund-Jobs für
  Monitoring/Fortschritt)

Jedes Bundle erhält per `HostAware.BindHost` eine eigene Host-Instanz.
Damit sind Systemaktionen im Log dem Bundle zugeordnet.

`DeleteObject` verweigert im regulären Host auch bei Systemaktionen das
Löschen referenzierter Objekte. Im Admin ist erzwungenes Löschen weiterhin
ausdrücklich möglich.

### Theme-Dateien (`bundle.ProjectFilesHost`)

Der Core-Host implementiert zusätzlich `bundle.ProjectFilesHost`
(per Type-Assertion auf den Host): `ProjectFiles`, `ReadProjectFile`,
`ApplyProjectFiles`. Erreichbar sind nur Theme-Dateien:

| Pfad | Datei |
|---|---|
| `templates/site/layout.html` | Layout |
| `templates/site/documents/<name>.html` | Seiten-Templates |
| `templates/site/assets/<name>.css\|js` | Theme-Assets unter `/theme-assets/`; `theme.css` und `theme.js` laden automatisch nach dem Frontend-Build (`theme.js` nur auf der öffentlichen Seite, nie im Studio) |
| `bricks/<key>/brick.json\|render.html\|<name>.css\|<name>.js` | Projekt-Bricks |

Go-Code, Konfiguration, E-Mail-Templates, Core-, Studio- und Bundle-Dateien
sind nicht erreichbar, Symlinks aus den Verzeichnissen heraus werden
abgelehnt. Nötig ist ein Benutzer mit dem Recht `theme.files` („Theme-Dateien
bearbeiten“), Systemzugriff ist ausgeschlossen. `ApplyProjectFiles` prüft
alle Änderungen vorher (Templates parsen, Bricks laden), schreibt alles oder
nichts (max. 24 Dateien, je 256 KB) und lädt Templates und Bricks neu.
Die Inhaltsprüfung (z. B. kein Netzwerkzugriff in JS) bleibt Sache des
Bundles. Das KI-Bundle prüft statisch, lässt jeden Vorschlag zusätzlich
von einem festen Sicherheits-Prompt bewerten und schreibt erst nach
„Übernehmen“ durch den Benutzer.

### Bild-Assets bearbeiten (`bundle.ImageAssetHost`)

Für externe Bildbearbeitung, z. B. KI-Bildbearbeitung über `Integration.ImageTools`:

- **`ImageForEdit(ctx, access, id, maxSide)`** liefert die Pixel aufrecht, mit angewendeter
  EXIF-Ausrichtung und ohne Metadaten. Format ist PNG, die lange Seite ist höchstens `maxSide` lang
  (0 = 8192). Nötig ist das Ansehen-Recht.
- **`SaveImageVersion(ctx, access, id, data)`** speichert ein bearbeitetes Bild als neue Version.
  - Erlaubte Formate sind PNG, JPEG, GIF, WebP und TIFF, bis 40 MB und 8192 px pro Seite.
  - Der Core dekodiert das Bild und kodiert es im Format des Assets neu. Das Original bleibt im
    Versionsverlauf.
  - Nötig sind das Speichern-Recht des Benutzers und ein nicht gesperrtes Asset; Systemzugriff ist
    ausgeschlossen.
  - Hooks (`asset × save`) und Studio-Events laufen wie bei einer Bearbeitung im Editor.

### Bilder importieren (`bundle.ImageImportHost`)

**`ImportImage(ctx, access, bundle.ImageImport{...})`** legt ein von aussen geholtes Bild als Asset an,
mit Alt-Text, Titel, Copyright und Quelle (`source_url` in den Asset-Metadaten).

- Das Bundle lädt die Bytes selbst und ist dafür verantwortlich, keine internen Adressen abzurufen.
- Formate und Grenzen sind dieselben wie bei `SaveImageVersion`. Der Core kodiert das Bild neu und
  verkleinert die lange Seite auf höchstens 4096 px.
- Fehlende Ordner werden angelegt. Nötig sind `assets.upload` und das Erstellen-Recht des Benutzers im
  Ordner; Systemzugriff ist ausgeschlossen.
- Dieselbe `SourceURL` unter demselben Namen liefert das vorhandene Asset statt einer Kopie.

### Videos importieren (`bundle.VideoImportHost`)

**`ImportVideo(ctx, access, bundle.VideoImport{...})`** legt ein von aussen geholtes Video als Asset an,
mit Titel, Copyright und Quelle.

- `Content` ist ein Reader und wird direkt in den Speicher geschrieben, nicht in den RAM.
- Erlaubt sind MP4 und WebM bis 100 MB. Der Typ kommt aus dem Inhalt, nicht aus dem Dateinamen. Das
  Video wird nicht neu kodiert. Ein zu grosses Video wird abgelehnt und nicht abgeschnitten.
- Rechte, Ordner und doppelte Quellen wie bei `ImportImage`.

## Lebenszyklus-Hooks

After-Events landen zusätzlich im Event-Bus (`event_log`, docs/events.md). Wer nur reagieren will,
abonniert besser dort: Die Zustellung ist dauerhaft und wird wiederholt, Observe-Hooks dagegen sind
best-effort.

Events sind `Kind × Action` (document/object/asset ×
create/save/publish/unpublish/delete/move/rename). `Before`-Hooks
laufen synchron in Registrierungsreihenfolge; der erste Fehler bricht
die Mutation ab. Ein Veto wird als `&tonkago.HookVetoError{Message}`
gemeldet — die API antwortet dann mit 409 und der Hook-Nachricht.
`Observe: true` macht einen Hook zum `After`-Hook: best-effort, Fehler
werden nur geloggt. Versions-Wiederherstellung zählt als `save`,
Papierkorb-Restore als `create`, Systemaktionen tragen `UserID 0`.

## Deklarative Studio-Integration (`tonkago.Integration`)

Statt ein eigenes Studio-JS zu schreiben, deklariert ein Bundle in
Go, wie es im Studio erscheinen soll. Der Host generiert daraus das
native Studio-Modul (`StudioModuleJS`, vom Host unter
`/admin/plugins/<key>/integration-module.js` ausgeliefert — hinter
derselben Plugin-Guard-Pipeline) und lädt es wie jedes Bundle-Modul.
Ein handgeschriebenes `StudioModule` gewinnt weiterhin; beides darf
kombiniert werden.

```go
func (b *bundle) Integration() tonkago.Integration {
	return tonkago.Integration{
		Tabs: []tonkago.TabSpec{{
			Kind: "ai-translate", Title: "Übersetzung", Route: "/translate",
		}},
		ContextMenus: []tonkago.ElementActionSpec{{
			Key: "translate-page", Label: "Seite übersetzen",
			Icon: "translate", OnlyKinds: []string{tonkago.IntegrationKindDocument},
			ActionEndpoint: "/actions/translate-page",
		}},
		EditorActions: []tonkago.ElementActionSpec{{
			Key: "ai-check", Label: "KI-Prüfung",
			ActionEndpoint: "/actions/check",
		}},
		WysiwygActions: []tonkago.WysiwygActionSpec{{
			Key: "rewrite", Label: "Umschreiben", Icon: "auto_awesome",
			ActionEndpoint: "/actions/rewrite",
		}},
		FieldWidgets: []tonkago.FieldWidgetSpec{{
			FieldType: "demo_color", Widget: "select",
		}},
	}
}
```

Vertrag aller Aktionen: Das generierte Modul POSTet JSON an
`ActionEndpoint` (relativ zum Plugin-Prefix, also
`/admin/plugins/<key><endpoint>`) — mit Session-Cookie und
`X-CSRF-Token` wie die Studio-API. Kontextmenü/Editor erhalten
`{kind, id, key, path, type}`, die WYSIWYG-Leiste
`{text, selection, field}`. Geantwortet wird JSON:
`{message}` zeigt einen Toast (reiner Text, gekürzt), `{text}` ist
der WYSIWYG-Ersatz. Die Plugin-Guard prüft vor jedem Aufruf Session,
Passwort-Stempel, CSRF und Manifest-Permissions.

**Sicherheit der Schnittstelle:** `Integration.Validate()` läuft beim
Start und lehnt ungültige Deklarationen ab — Schlüssel nur als
Bezeichner, Endpunkte nur als same-origin relative Pfade innerhalb
des Plugin-Prefixes (keine fremden Hosts, keine `..`-Traversals),
Labels als begrenzter Klartext. Das generierte JS escapt
HTML-Zeichen im Payload (`</script>`-Ausbruch unmöglich), Feld-
Widgets sind eine geschlossene Menge (`select/text/textarea/
checkbox/number`), und WYSIWYG-Rückgaben des Bundles durchlaufen
vor dem Einfügen den serverseitigen Allowlist-Sanitizer
(`tonkago.SanitizeIntegrationHTML`) — Skripte, Event-Handler und
`javascript:`-URLs werden entfernt, auch wenn ein Bundle sie
liefert. Der Studio-Loader importiert zudem nur Module, deren Pfad
same-origin im Plugin-Prefix bleibt.

## Eigene Objekt-Feldtypen

```go
func FieldTypes() []tonkago.FieldTypeSpec {
	return []tonkago.FieldTypeSpec{{
		Name:            "demo_color",
		Label:           "Farbe (Demo)",
		Group:           "Demo",
		EditorKind:      tonkago.EditorKindSelect,
		RequiresOptions: true,
		Validate: func(field tonkago.FieldSpec, value any) (any, string) {
			// (Wert, "") oder (nil, "type"|"option")
		},
	}}
}
```

Der Deskriptor erscheint über `/admin/api/v1/fieldtypes`
(`{name, label, group, editor_kind, requires_options}`); das Studio
wählt das generische Widget nach `editor_kind` (unbekannte Arten
erhalten das Text-Widget und die Gruppe „Weitere").

## Bundle-Bricks (im Binary) und Projekt-Override

Ein Bundle kann seine Area-Bricks **im kompilierten Binary** mitliefern
(`bundle.BrickProvider`): `Bricks()` gibt ein FS zurück, das als
`<Root>/<key>/brick.json` + `render.html` aufgebaut ist (Root `"."` =
FS-Wurzel ist der Bricks-Ordner). Deklarierte `css`/`scripts` liegen als
Dateien daneben und werden über `/brick-assets/<key>/<file>` aus dem FS
ausgeliefert, solange kein Disk-Ordner den Brick überschreibt.

Die Lade-Reihenfolge beim Start (und beim Studio-Reload) ist:

1. Bundle-Bricks aller registrierten Bundles (Registrierungsreihenfolge).
2. Projekt-Bricks aus `TONKAGO_BRICKS_DIR` — ein Ordner mit demselben
   Schlüssel **überschreibt** den Bundle-Brick vollständig (Manifest,
   Template und Assets). So kann ein Projekt einen Bundle-Brick
   umgestalten oder ersetzen, ohne das Bundle zu forken; löscht man den
   Ordner, greift wieder der Bundle-Brick.

Jeder Override wird ins Log geschrieben (`brick type overridden by a
later source`). Die `BrickKeys` des Bundle-Manifests deklarieren die
mitgelieferten Schlüssel; die Studio-Palette zeigt die effektive
Registry (Disk gewinnt). Beispiel: Der Shop liefert
`shop-product-list`, `shop-cart` und `shop-add-to-cart` im Binary mit;
die TonkaGoBricks-Starter (`image`, `headline`, …) bleiben reine
Disk-Erweiterungen des Projekts.

## Bricks mit eigenem CSS/JS

Das Brick-Manifest (`brick.json`) akzeptiert `css` und `scripts`
(einfache Dateinamen neben `render.html`, Muster
`^[a-z0-9][a-z0-9_.-]*\.(css|js)$`). Die Site liefert nur deklarierte
Dateien registrierter Brick-Typen unter
`GET /brick-assets/<key>/<file>` (Whitelist, `nosniff`, kurze
Cache-Zeit). `.Doc.LayoutStyles` / `.Doc.LayoutScripts` binden die
Dateien der auf der Seite verwendeten Bricks automatisch ein; die
Brick-Styles stehen vor dem Site-Build. `.Doc.BrickCSS` und
`.Doc.BrickScripts` liefern die URLs weiterhin für Layouts ohne diese
Helfer.

**Brick-CSS und Theme (Multisite).** Brick-CSS wird im Cascade-Layer
`tonkago-bricks` ausgeliefert (`@layer tonkago-bricks { … }`). Jede
Regel des Site-Frontends ohne Layer gewinnt deshalb, unabhängig von
Spezifität und Reihenfolge, ohne `!important`. Weil die Brick-Styles
vor dem Site-Build eingebunden werden, ist der Layer auch gegenüber
eigenen Layern des Themes (z. B. Tailwind) der schwächste. Brick-CSS enthält nur
Struktur und Mechanik (Spalten, Scroll-Snap); Farben, Abstände und
Radien sind CSS-Variablen mit Fallback, die ein Theme pro Site setzt,
z. B. in `frontend/<site-key>/`:

```css
:root { --tonkago-button-primary-bg: #0a5; --tonkago-button-radius: 0; }
```

Eine Site, die Bricks ganz im eigenen Frontend stylt, lässt die
Brick-CSS im Layout weg, für alle oder für einzelne Bricks:

```html
{{ .Doc.LayoutStyles "main" "no-brick-css" }}
{{ .Doc.LayoutStyles "main" "no-brick-css:slider,grid" }}
```

Dateien mit eigenem `@import`, `@charset` oder `@layer` werden
unverändert ausgeliefert (lassen sich nicht verschachteln).
Manifest-Felder `icon`,
`category` und `translations` sowie Brick-Actions in Go
(`tonkago.WithBrickAction`) sind in `docs/controllers.md` beschrieben.

## Custom-Editables platzieren

Zusätzlich zu den festen Methoden (`.Input`, `.Textarea`, `.Wysiwyg`,
`.Image`, `.Link`, …) platziert `.Doc.Editable.Custom "<type>" "<name>"` jeden
Registry-Typ — auch Ordner-Erweiterungen aus
`TONKAGO_EDITABLES_DIR` (Beispiel im Skeleton:
`scripts/ext-demo-setup.sh` legt `demo_quote` an). Das Editable-Manifest
kann `editor_kind` setzen (`textarea`, `select`, …); der Renderer führt
es im Editmode-Marker als `data-tonkago-editor-kind` mit, und der
Studio-Iframe-Editor leitet daraus das generische Widget ab (unbekannte
Typen ohne Angabe erhalten ein Textfeld).

## Bundle-Seiten im Studio-Design

Plugin-Seiten (`/admin/plugins/<key>/...`) laufen in eigenen iframes und
erben deshalb kein CSS der Studio-Shell. Der Core liefert dafür ein
gemeinsames Stylesheet aus: **`/admin/plugin-ui.css`** (Go-Konstante
`bundle.StudioStylesheet`). Es wird beim Studio-Build aus denselben
SCSS-Tokens und Komponenten-Partials erzeugt wie das Studio selbst
(`studio/src/styles/plugin-ui.scss`, `studio/scripts/build-plugin-ui.mjs`).
Ändert sich das Studio-Design, ziehen die Bundle-Seiten nach dem
nächsten Deploy ohne eigene Änderung mit.

Einbinden:

```html
<link rel="stylesheet" href="/admin/plugin-ui.css">
<body class="plugin-page">
```

`plugin-ui.css` wird mit `Cache-Control: no-cache` ausgeliefert
(Revalidierung über `Last-Modified`), die Icon-Schrift unter
`/admin/plugin-ui/` mit einem Tag Cache. Fehlt die Datei, weil das
Studio nicht gebaut ist (z. B. im Vite-Dev-Modus), antwortet der Core
mit 404. Dann einmal `bun run build` im Studio ausführen. Ein Dark Mode
existiert im Studio nicht, deshalb auch nicht im Stylesheet.

Eigenes Bundle-CSS bleibt erlaubt, sollte aber nur noch
bundle-spezifische Regeln enthalten (z. B. Status-Farben, Canvas) und
die Studio-Tokens nutzen (`var(--tonkago-color-primary)`,
`var(--tonkago-space-3)`, `var(--tonkago-radius-md)` …), statt Farben
und Abstände zu kopieren.

**Klassen-Konventionen**

| Bereich | Markup |
|---|---|
| Seitenrahmen | `body.plugin-page` > `header.page-head` + `#notice.plugin-notice` + `main.plugin-body` > `.studio-page` |
| Kopf | `.page-head` mit `.page-head-icon` (Icon), `.page-head-titles` > `h1.page-head-title` + `.page-head-meta`, rechts `.page-head-actions` |
| Bereichs-Tabs | `nav.document-subnav.document-subnav-labels-all` > `a.document-subnav-item` (+ `.document-subnav-item-active`) > Icon + `span.document-subnav-label`, als letztes Kind von `.page-head` |
| Karten | `.studio-cards` (Raster) > `section.studio-card` (`.is-wide` = volle Breite) > `header` (Icon + `h2`) + Inhalt; `.studio-card-actions`, `.studio-card-fields` |
| Buttons | `button` (Standard), `.primary`, `.danger`, `.danger-solid`, `.ghost`, `.icon-button`, `.is-small`; Links als `a.button` |
| Formular | `.studio-field` > `label` + Eingabe + `small` (Hinweis); Zeilen mit `.plugin-inline`, Checkbox `label.checkbox`, Gruppen `.plugin-checks`, Schalter `.studio-switch` |
| Listen | Toolbar `.plugin-toolbar`; Tabellen ohne Klasse bekommen den Data-Grid-Look, `.data-grid-wrap` > `table.data-grid` für scrollbare Raster |
| Status | `.studio-pill` mit `.is-success`, `.is-danger`, `.is-warning`, `.is-primary`; Text `.hint`, `.muted`; Leerzustand `.studio-empty` |
| Meldungen | `.plugin-notice` mit `.is-info`, `.is-success`, `.is-error`, `.is-warning`; leer = unsichtbar |
| Dialoge | nativ: `dialog.studio-dialog` > `form` + `.plugin-actions`; oder wie im Studio: `.studio-modal-backdrop` > `.studio-modal` (`-header`, `-body`, `-footer`) |
| Aktionsleiste | `.studio-action-footer` > `.studio-action-info` + `.studio-toolbar-actions` (sticky am Seitenende) |
| Icons | `<span class="material-symbol" aria-hidden="true">settings</span>` (Material Symbols, Ligatur-Namen) |
| Sonstiges | `.plugin-progress > span[style=width:…]`, `.plugin-stack`, `.plugin-actions`, `.hidden` |

Beispiel:

```html
<!doctype html>
<html lang="de">
<head>
  <meta charset="utf-8">
  <title>Beispiel</title>
  <link rel="stylesheet" href="/admin/plugin-ui.css">
  <link rel="stylesheet" href="/admin/plugins/example/static/example.css">
</head>
<body class="plugin-page">
  <header class="page-head">
    <span class="page-head-icon"><span class="material-symbol" aria-hidden="true">extension</span></span>
    <div class="page-head-titles">
      <h1 class="page-head-title">Beispiel</h1>
      <span class="page-head-meta">v1.2.0</span>
    </div>
    <div class="page-head-actions"><button class="primary" id="create">Neu</button></div>
    <nav class="document-subnav document-subnav-labels-all" aria-label="Bereiche">
      <a class="document-subnav-item document-subnav-item-active" href="./" aria-current="page">
        <span class="material-symbol" aria-hidden="true">dashboard</span>
        <span class="document-subnav-label">Übersicht</span>
      </a>
      <a class="document-subnav-item" href="./settings">
        <span class="material-symbol" aria-hidden="true">settings</span>
        <span class="document-subnav-label">Einstellungen</span>
      </a>
    </nav>
  </header>
  <div id="notice" class="plugin-notice" role="status"></div>
  <main class="plugin-body">
    <div class="studio-page">
      <section class="studio-card">
        <header><span class="material-symbol" aria-hidden="true">list</span><h2>Einträge</h2></header>
        <div class="plugin-toolbar">
          <input type="search" id="q" placeholder="Suchen">
          <button id="reload" class="is-small">Neu laden</button>
        </div>
        <table>
          <thead><tr><th>Name</th><th>Status</th><th></th></tr></thead>
          <tbody>
            <tr><td>Erster</td><td><span class="studio-pill is-success">aktiv</span></td>
                <td><button class="is-small">Bearbeiten</button> <button class="is-small danger">Löschen</button></td></tr>
          </tbody>
        </table>
      </section>
    </div>
  </main>
  <dialog class="studio-dialog" id="edit-dialog">
    <form method="dialog">
      <h2>Eintrag</h2>
      <div class="studio-field"><label for="name">Name</label><input id="name" required><small>Pflichtfeld</small></div>
      <label class="checkbox"><input type="checkbox" id="active"> aktiv</label>
      <div class="plugin-actions"><button value="cancel">Abbrechen</button><button class="primary" value="save">Speichern</button></div>
    </form>
  </dialog>
</body>
</html>
```

Meldungen aus JavaScript: `notice.className = "plugin-notice is-" + kind`
und `notice.textContent = text`. Für Toasts in der Studio-Shell gibt es
zusätzlich die Bridge-Aktion `toast` (siehe unten).

## iframe-Bridge (Studio-Dienste für Plugin-Seiten)

Bundle-Admin-Seiten laufen in same-origin iframes
(`/admin/plugins/<key>/...`). Die Studio-Shell beantwortet
postMessage-Anfragen mit dem Protokoll-Umschlag
`{ "tonkago-bridge": true, version: 1, action, nonce, payload }` —
nur von derselben Origin, nur mit Umschlag. Aktionen:

| Action | Payload | Antwort |
|---|---|---|
| `ping` | – | `{ version: 1 }` |
| `session` | – | `{user_id, username, display_name, is_admin, perspective, permissions: []}` — das CSRF-Token wird nie über die Bridge übergeben |
| `toast` | `{message, kind?: "info"\|"success"\|"error"}` | zeigt einen Toast in der Studio-Shell |
| `confirm` | `{message, title?, confirm_label?, danger?}` | fragt im Studio-Dialog nach und liefert `true`/`false`; `window.confirm` ist im Plugin-iframe gesperrt (ohne Zeitlimit aufrufen) |
| `refresh` | – | aktualisiert die Bäume (dasselbe Signal wie der SSE-Hub) |
| `open` | `{kind: "document"\|"asset"\|"object", id}` | öffnet das Element als Workspace-Tab |
| `select` | `{kinds?: [...]}` | öffnet den Element-Selector und liefert `{kind, id, path}` oder `null` |

Hilfsfunktion für Plugin-Seiten (selbst in die Bundle-Seite kopieren):

```js
function bridge(action, payload, timeoutMs = 15000) {
  return new Promise((resolve, reject) => {
    const nonce = `${Date.now()}-${Math.random().toString(36).slice(2)}`;
    const onReply = (event) => {
      if (event.origin !== window.location.origin) return;
      const data = event.data;
      if (data?.["tonkago-bridge"] !== true || data.reply !== nonce) return;
      window.removeEventListener("message", onReply);
      data.ok ? resolve(data.payload) : reject(new Error(data.message));
    };
    window.addEventListener("message", onReply);
    window.parent.postMessage(
      { "tonkago-bridge": true, version: 1, action, nonce, payload },
      window.location.origin,
    );
    setTimeout(() => { window.removeEventListener("message", onReply); reject(new Error("bridge timeout")); }, timeoutMs);
  });
}
// bridge("toast", { message: "Gespeichert", kind: "success" });
// bridge("select", { kinds: ["object"] }).then((picked) => { ... });
```

Berechtigungen werden serverseitig über `bundle.Host.Can` geprüft, nicht
im Iframe; `session` dient nur der Anzeige.

## Native Studio-Module (Studio-SDK)

Bundles können zusätzlich zur Iframe-Seite ein **ES-Modul** ausliefern,
das die Studio-Shell beim Start dynamisch importiert
(`ARCHITECTURE.md §Erweiterbarkeit`, D4). Das Manifest zeigt den Pfad:
`BundleManifest.StudioModule = "/studio-module.js"`; das Bundle bedient
die Datei selbst (z. B. über seinen Admin-Handler). Die Studio-Shell
holt `/admin/api/v1/plugins` und ruft für jedes Plugin mit
`studio_module` dessen `init(sdk)` auf — ein kaputtes Modul wird mit
Log-Warnung übersprungen.

Das SDK bindet die Host-React-Instanz (`sdk.h`, `sdk.Fragment`,
`sdk.render`), damit Bundles kein zweites React bündeln; Module sind
plain ES-Module ohne Build-Schritt. Registries:

| SDK-Aufruf | Wirkung |
|---|---|
| `registerTab({kind, title, render})` | eigener Workspace-Tab (URL `/admin/module/<kind>`) |
| `registerNav({key, label, icon?, module, parent?, group?, replacesPlugin?})` | Eintrag im Verwaltungs-/Erweiterungsmenü; `group` ordnet ihn einer Studio-Gruppe zu (`media`, `communication`, `seo`, …, wie im Manifest), sonst steht er unter „Extensions“; `replacesPlugin` blendet die Iframe-Menüeinträge des angegebenen Bundle-Keys aus, solange der native Eintrag registriert ist |
| `registerContextMenu({kind: document\|asset\|object, label, action(node)})` | Eintrag im Baum-Kontextmenü |
| `registerFieldWidget(fieldType, (field, value, onChange) => vdom)` | natives Widget für einen Objekt-Feldtyp (schlägt die generischen `editor_kind`-Widgets) |

Dienste: `session()` (Benutzerinfo ohne CSRF-Token), `openTab({module,
title})`, `toast(message, kind)`, `refreshTrees()`. Beispiel im
Skeleton-Demo (`demobundle/bundle.go`, `studioModuleJS`): registriert
ein natives Tab, einen Menüeintrag, einen Kontextmenü-Eintrag und das
Widget für `demo_color`.

### Eigene Untertabs mit Studio-UI

Ein natives Modul definiert seine Unterseiten selbst und nutzt dafür
`sdk.SectionSubnav`, dieselbe Tab-Leiste wie die Studio-Editoren. Der
Zustand gehört dem Plugin; `sdk.useState` ist der React-Hook des Hosts
und darf nur innerhalb einer React-Komponente aufgerufen werden:

```js
export function init(sdk) {
  function ShopPage() {
    const [active, setActive] = sdk.useState("products");
    const items = [
      { key: "products", label: "Produkte" },
      { key: "orders", label: "Bestellungen" },
    ];
    return sdk.h(sdk.Fragment, null,
      sdk.h(sdk.SectionSubnav, {
        items, activeKey: active, onSelect: setActive,
        ariaLabel: "Shop", controlsId: "shop-panel", showLabels: "all",
      }),
      sdk.h("div", { id: "shop-panel", role: "tabpanel" },
        active === "products" ? "Produkte" : "Bestellungen"),
    );
  }
  sdk.registerTab({ kind: "shop", title: "Shop", render: () => sdk.h(ShopPage) });
  sdk.registerNav({ key: "shop", label: "Shop", module: "shop" });
}
```

`items` enthält `{key, label, icon?}`; `onSelect` erhält den Schlüssel.
`showLabels: "all"` empfiehlt sich für Tabs ohne Icons. Für mehrere
Instanzen müssen `controlsId`-Werte eindeutig sein. Das Plugin entscheidet
über Inhalt, Speicherung und Navigation seiner Unterseiten; bestehende
Plugin-Menüpunkte werden nicht automatisch zusammengelegt. Iframe-Plugins
verwalten ihre Tabs weiterhin selbst und können die React-Komponente nicht
direkt verwenden. Native Module laufen als vertrauenswürdiger Code im Studio;
serverseitige Rechteprüfungen bleiben erforderlich.

## Cron-Jobs (geplante Hintergrundaufgaben)

Der Core führt einen zentralen Scheduler (`jobs.Scheduler`), der
wiederkehrende Aufgaben in eigenen Goroutinen ausführt. Bundles
deklarieren ihre Jobs über das optionale Interface
`bundle.CronJobProvider` (analog zu `WorkerProvider`); der Core
registriert sie beim Start automatisch (Name wird mit dem
Bundle-Key präfixiert, z. B. `shop:cleanup`), führt sie im
Hintergrund aus und überwacht sie.

```go
type CronJob struct {
    Name    string           // unique (bundle prefix is added by the core)
    Every   time.Duration    // xor DailyAt
    DailyAt string           // local time "HH:MM"
    Run     func(ctx context.Context) error
}

func (b *Bundle) CronJobs() []bundle.CronJob {
    return []bundle.CronJob{{
        Name: "cleanup", Every: time.Hour,
        Run: func(ctx context.Context) error { /* ... */ },
    }}
}
```

Semantik:

- **Intervall** (`Every`): erster Lauf beim Start, danach im
  Intervall. **Täglich** (`DailyAt`): nächster Zeitpunkt HH:MM
  lokaler Serverzeit.
- **Keine Überlappung**: Läuft ein Job noch, wird der Tick
  übersprungen (Zähler `skipped`); **Panics** werden abgefangen
  und als Fehler im Status vermerkt.
- **Status im Speicher**: letzter Lauf (Start, Dauer, Fehler),
  Lauf-Zähler und nächster Termin; nach einem Neustart zählt der
  Scheduler neu (persistente Queue-Zustände wie der
  Newsletter-Versand liegen in der Datenbank).

Überwachung:

- **Admin-API**: `GET /admin/api/v1/jobs/schedules` (Admins sehen
  alle Jobs; andere nur Jobs von Bundles, deren Manifest-Rechte
  sie besitzen) und `POST /admin/api/v1/jobs/schedules/{name}/run`
  (CSRF-pflichtig, sofortiger Lauf).
- **Bundle-seitig**: `Host.Scheduler()` (Registrierung und
  `Status()`/`RunNow(name)`) und `Host.Jobs()` (aktuelle
  Hintergrund-Jobs des Job-Managers, z. B. Fortschritt einzelner
  Versand-Läufe). Beispiel: Das Newsletter-Bundle versendet über
  seinen Cron-Job `newsletter:dispatch` (alle 10 s); der Fortschritt
  steht in seinen eigenen Tabellen.

Tests gegen eine echte Datenbank: `bundle/bundletest` legt pro Test
eine Wegwerf-Datenbank mit Core- und Bundle-Migrationen an
(`bundletest.DB(t, "shop", migrations.FS)`, nötig ist
`TEST_DATABASE_URL`) und liefert Zugriffe für Benutzer und System.

Projekt-eigene Jobs registriert das Projekt-Binary direkt auf
einem eigenen Scheduler (`tonkago.NewScheduler()` +
`tonkago.WithScheduler(...)`); derselbe Instance-Zeiger kann in
Template-Helfern (`tonkago.WithTemplateFuncs`) geschlossen und
so der Status auf Seiten ausgegeben werden:

```go
scheduler := tonkago.NewScheduler()
_ = scheduler.Register(tonkago.SchedulerJob{
    Name: "project:heartbeat", Every: time.Hour,
    Run: func(ctx context.Context) error { /* ... */ },
})
tonkago.Run(args, stdout,
    tonkago.WithScheduler(scheduler),
    tonkago.WithTemplateFuncs(template.FuncMap{
        "cronJobs": func() any { return scheduler.Status() },
    }), /* ... */)
```

Im Template: `{{ range cronJobs }}…{{ .Name }} {{ .Running }}
{{ .Last.Error }}…{{ end }}`.

## End-to-End-Nachweis

Das Skeleton enthält das Demo-Bundle
(`demobundle/`, nur öffentliche API) mit allen Punkten: Admin-Bereich
mit Nav-Gruppe und Rechten, eigener Feldtyp, Custom-Editable,
Brick mit CSS, Publish-Veto, Worker und öffentliche Route.
`bash scripts/ext-demo-e2e.sh` baut, startet gegen eine Wegwerf-Postgres
und prüft alles end-to-end.

## Bestehende Bundles

| Repo | Key | Inhalt |
|---|---|---|
| TonkaGoShop | `shop` | Öffentlicher Shop (Katalog, Produktdetail, Direkt-Bestellung, Bestellungen als Objekte, Bestätigungsmail) |
| TonkaGoNewsletter | `newsletter` | Newsletter (Empfänger, Kampagnen, Warteschlange, Versand) |
| TonkaGoAI | `ai` | KI-Funktionen (Auto-Übersetzung, KI-Seitenbau, Website-Prüfung, Automatisierungen, WYSIWYG-Textoptimierung) — Grundgerüst, Sektionen Platzhalter |

Alle drei folgen dem Shop-Muster (kompiliertes Bundle, Manifest +
`/admin/plugins/<key>`-Handler, natives Studio-Modul) und arbeiten
ausschließlich über die hier beschriebenen Erweiterungspunkte —
keine direkten Eingriffe in Core, Studio oder andere Bundles.

## SEO-Head und Dashboard-Karten

**`{{ .Doc.SeoHead }}`** im Layout (`<head>`) gibt die Such- und Sharing-Tags des
Dokuments aus: `description`, `canonical` (explizit oder die Seiten-URL), `robots`,
Open Graph (`og:title/description/url/image/site_name/locale`) und Twitter-Card.
Die Werte kommen aus den SEO-Feldern des Dokuments (`seo_title`, `seo_description`,
`seo_canonical`, `seo_robots`, `og_image`); das OG-Bild ist öffentlich abrufbar,
sobald das Dokument veröffentlicht ist. Danach hängt der Helfer die Beiträge der
Bundles an (`tonkago.HeadProvider`).

```go
func (b *Bundle) HeadHTML(ctx context.Context, page tonkago.HeadPage) template.HTML {
	return template.HTML(`<script async src="https://example.test/a.js" data-site="..."></script>`)
}
```

`/robots.txt` kommt vom Core: Standard ist „alles erlaubt außer `/admin`“ plus der
`Sitemap:`-Zeile; die Website-Einstellung `robots_txt` (je Site oder global)
ersetzt den Text.

**Dashboard-Karten** (`tonkago.DashboardProvider`): `DashboardWidgets(ctx, userID)`
liefert `DashboardWidget{Key, Title, Icon, Link, Stats, Items}`. Der Core zeigt sie
auf dem Studio-Dashboard; `Link` ist eine Admin-Route des Bundles. Zugriffsrechte
prüft das Bundle über `host.UserAccess(ctx, userID)` und `host.Can`.
