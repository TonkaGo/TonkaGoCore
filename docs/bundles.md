# Bundles als Erweiterungen

Bundles sind **kompilierte Go-Bundles** (ARCHITECTURE.md
§Erweiterbarkeit): Sie werden in das Projekt-Binary eingebaut
(`WithBundle`), nicht aus Datenordnern geladen und nicht dynamisch
ausgeführt. Core und Studio liefern keine Projekt-Bundles —
wiederverwendbare Funktionalität gehört in eigene Repos
(TonkaGoShop, TonkaGoNewsletter, TonkaGoAI). Ein Bundle braucht **keine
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

Ein Navigationseintrag mit `Sidebar: true` erscheint zusätzlich in der
Studio-Symbolleiste. Das gilt auch als Iframe-Fallback, wenn das native
Studio-Modul des Bundles nicht geladen werden kann.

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
| `bundle.BrickProvider` | Eigene Area-Bricks im Binary (`Bricks() BrickSource`); Projekt-`bricks/<key>`-Ordner überschreibt sie (siehe Abschnitt unten) |

**Sicherheit der Bundles:** Bundles laufen ausschliesslich über die permission-gescopeten Host-APIs (Manifest-`Permissions` werden im Studio und an den Routen geprüft); sie importieren keine Core-Interna (`internal/store`, `internal/service`, `internal/admin`) und erhalten keine Session-, Passwort- oder Store-Zugriffe. Neue Login-Methoden (OIDC, Passkeys, E-Mail-Code) stehen Bundles nicht offen — Auth bleibt Kernverantwortung; Bundles dürfen sich per `bundle.Host.Can` auf Rechte prüfen, aber keine eigenen Auth-Flows bauen.

## Host-API (`bundle.Host`)

Der Host stellt rechte-gescopede Objektzugriffe bereit (lesend mit dem
übergebenen `bundle.Access`, schreibend validiert gegen die
Klassendefinition; `Access.UserID == 0` führt Systemaktionen aus):

- `Can`, `ListObjects`, `GetObject`, `CreateObject`, `UpdateObject`,
  `PublishObject`, `UnpublishObject`, `DeleteObject`, `EnsureFolder`
- `Classes`
- `SendMail` (veröffentlichtes E-Mail-Dokument mit `.Data` und
  expliziten Empfängern; Debug-Umleitung gilt)

`DeleteObject` verweigert im regulären Host auch bei Systemaktionen das
Löschen referenzierter Objekte. Im Admin ist erzwungenes Löschen weiterhin
ausdrücklich möglich.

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
Cache-Zeit). Vorlagen sammeln die URLs der auf der Seite verwendeten
Brick-Typen: `.Doc.BrickCSS` und `.Doc.BrickScripts` (Reihenfolge der
Verwendung, dedupliziert) — im Theme-Layout im `<head>` ausgeben.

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
| `registerNav({key, label, icon?, module, parent?, replacesPlugin?})` | Eintrag im Verwaltungs-/Erweiterungsmenü; `replacesPlugin` blendet die Iframe-Menüeinträge des angegebenen Bundle-Keys aus, solange der native Eintrag registriert ist |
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
