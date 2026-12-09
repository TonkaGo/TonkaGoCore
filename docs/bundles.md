# Bundles als Erweiterungen

Bundles sind **kompilierte Go-Bundles** (ARCHITECTURE.md
§Erweiterbarkeit): Sie werden in das Projekt-Binary eingebaut
(`WithBundle`), nicht aus Datenordnern geladen und nicht dynamisch
ausgeführt. Core und Studio liefern keine Projekt-Bundles —
wiederverwendbare Funktionalität gehört in eigene Repos
(TonkaGoShop, TonkaGoNewsletter). Ein Bundle braucht **keine
Core-/Studio-Änderung**: alles läuft über die öffentliche API des
Root-Pakets `tonkago` und des Pakets `github.com/tonkago/tonkago/bundle`.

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

Der Admin-Handler wird hinter einer harten Pipeline betrieben:
Session-Prüfung, CSRF-Pflicht für alle nicht-lesenden Methoden
(`X-CSRF-Token`) und die Manifest-Permissions vor jedem Aufruf.

**Achtung Routing:** Der Host mountet den Handler am Bundle-Prefix,
reicht aber den **vollen Request-Pfad** durch
(chi-`Mount`-Verhalten). Handler matchen volle Pfade
(`/admin/plugins/<key>/...`).

## Optionale Erweiterungspunkte (Interfaces)

| Interface | Wirkung |
|---|---|
| `bundle.HostAware` | `BindHost(bundle.Host)` einmalig vor dem ersten Handler-Aufruf |
| `tonkago.HookProvider` | Lifecycle-Hooks (`Hooks() []tonkago.HookRegistration`) |
| `tonkago.FieldTypeProvider` | Eigene Objekt-Feldtypen (`FieldTypes() []tonkago.FieldTypeSpec`) |
| `bundle.WorkerProvider` | Hintergrund-Worker (`Start(ctx)`/`Stop(ctx)`; Start mit Server-Kontext, Stop beim Shutdown) |
| `bundle.PublicRouteProvider` | Öffentliche Routen unter `/b/<key><path>` (ohne Session) |
| `bundle.MigrationProvider` | goose-Migrations-FS, angewendet nach den Core-Migrationen (Versionen teilen den Core-Versionraum) |

## Host-API (`bundle.Host`)

Der Host stellt rechte-gescopede Objektzugriffe bereit (lesend mit dem
übergebenen `bundle.Access`, schreibend validiert gegen die
Klassendefinition; `Access.UserID == 0` führt Systemaktionen aus):

- `Can`, `ListObjects`, `GetObject`, `CreateObject`, `UpdateObject`,
  `PublishObject`, `UnpublishObject`, `DeleteObject`, `EnsureFolder`
- `Classes`
- `SendMail` (veröffentlichtes E-Mail-Dokument mit `.Data` und
  expliziten Empfängern; Debug-Umleitung gilt)

## Lebenszyklus-Hooks

Events sind `Kind × Action` (document/object/asset ×
create/save/publish/unpublish/delete/move/rename). `Before`-Hooks
laufen synchron in Registrierungsreihenfolge; der erste Fehler bricht
die Mutation ab. Ein Veto wird als `&tonkago.HookVetoError{Message}`
gemeldet — die API antwortet dann mit 409 und der Hook-Nachricht.
`Observe: true` macht einen Hook zum `After`-Hook: best-effort, Fehler
werden nur geloggt. Versions-Wiederherstellung zählt als `save`,
Papierkorb-Restore als `create`, Systemaktionen tragen `UserID 0`.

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

## Bricks mit eigenem CSS/JS

Das Brick-Manifest (`brick.json`) akzeptiert `css` und `scripts`
(einfache Dateinamen neben `render.html`, Muster
`^[a-z0-9][a-z0-9_.-]*\.(css|js)$`). Die Site liefert nur deklarierte
Dateien registrierter Brick-Typen unter
`GET /brick-assets/<key>/<file>` (Whitelist, `nosniff`, kurze
Cache-Zeit). Vorlagen sammeln die URLs der auf der Seite verwendeten
Brick-Typen: `.Doc.BrickCSS` und `.Doc.BrickScripts` (Reihenfolge der
Verwendung, dedupliziert) — im Theme-Layout im `<head>` ausgeben.

## Custom-Editables platzieren

Zusätzlich zu den festen Methoden (`.Input`, `.Textarea`, `.Wysiwyg`,
`.Image`, `.Link`, …) platziert `.Doc.Custom "<type>" "<name>"` jeden
Registry-Typ — auch Ordner-Erweiterungen aus
`TONKAGO_EDITABLES_DIR` (Beispiel im Skeleton:
`scripts/ext-demo-setup.sh` legt `demo_quote` an).

## End-to-End-Nachweis

Das Skeleton enthält das Demo-Bundle
(`demobundle/`, nur öffentliche API) mit allen Punkten: Admin-Bereich
mit Nav-Gruppe und Rechten, eigener Feldtyp, Custom-Editable,
Brick mit CSS, Publish-Veto, Worker und öffentliche Route.
`bash scripts/ext-demo-e2e.sh` baut, startet gegen eine Wegwerf-Postgres
und prüft alles end-to-end.
