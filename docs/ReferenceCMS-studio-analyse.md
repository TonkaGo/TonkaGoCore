# ReferenceCMS-Studio-Analyse → TonkaGo-Umsetzungsplan

**Stand:** 2026-12-07 · **Status: Runde 1–4 + Editor/Thumbnails/Mail-Runde vollständig umgesetzt** (Verwaltungs-Tabs, Element-Extras, Grid 2.0, Suche, AutoSave, Schedules, Edit-Lock, Feldsammlungen, Klassen-IO, Convert, Translations, Site-Verfeinerung, WYSIWYG+htmlsan, webp-Thumbnails, SMTP-Mail mit Log, Klassen-Style-Elemente — siehe AGENTS.md Projektstatus) · Basis: ReferenceCMS Studio UI Bundle (`vendor/ReferenceCMS/studio-ui-bundle/assets/js/src/core`, ReferenceCMS 2026.x, React 18 + Redux Toolkit Query + Ant Design + flexlayout-react + TanStack Table) im Projekt `landscapehunter.ch-2026-studio` · Vergleichsobjekt: TonkaGo (Go-Core + React-Studio in `studio/`).

Zweck: genau durchgearbeitete Funktionsanalyse des ReferenceCMS Studio, Abgleich mit dem TonkaGo-Ist-Stand und ein verbindlicher Umsetzungsplan. Diese Datei ist die Arbeitsgrundlage für die Feature-Runden „Studio à la ReferenceCMS“.

---

## 1. Architektur-Muster des ReferenceCMS Studio (Relevanz für TonkaGo)

| Muster | ReferenceCMS | TonkaGo aktuell | Bewertung |
|---|---|---|---|
| Server-State | RTK Query mit Tag-basierter Cache-Invalidierung | zustand + handgeschriebene `apiFetch`-Wrapper, Refresh über SSE `tonkago:tree-changed` | TonkaGo ist einfacher; SSE deckt Invalidierung ab. Kein Redux nötig. |
| Draft-Pattern | Redux-Entity-Adapter pro Element, `changes`-Flag-Map, nur geänderte Bereiche im Payload | Tab-lokaler State + `dirty`-Flag; Documents: Draft-Tabelle im Backend; Objects: Optimistic Locking | Kernmuster identisch; dokumentieren und konsistent halten. |
| Save-Task-Manager | Ein laufender Task pro Element, AutoSave wird gequeued/ersetzt, Edit-Lock-Gate | kein AutoSave, kein Task-Manager | Implementieren (Runde 2): Debounce-AutoSave in DocumentTab/AssetTab/ObjectTab mit Single-Runner-Semantik. |
| Edit-Lock | Automatischer Lock beim ersten Edit, Confirm-Modal bei fremdem Lock, Renewal 15 min, Release bei Unmount | nur manuelle `locked`-Flags (Rename/Save verweigern) | Umsetzbar: `element_locks`-Tabelle + GET/POST/DELETE `/elements/{kind}/{id}/editlock` (Runde 3). |
| Grid-System | TanStack Table + Listing-Framework (Decorators: Paging/Sorting/Selection/InlineEdit/Filters/ColumnConfig), Grid-Konfigurationen speichern/teilen/favorisieren | AssetGridTab/ObjectGridTab: feste Spalten, Suche, Sortierung, Pagination | Größte Lücke → **Grid 2.0** (Runde 2, siehe §4.3). |
| Tree-System | generischer Element-Tree (Lazy-Load, Suche, Pager am Knoten, DnD, Kontextmenü-Registry, Locate-in-Tree) | drei Bäume mit Lazy-Load, Suche, DnD, Kontextmenü | Auf ReferenceCMS-Niveau; Kleinigkeit: Pager am Knoten (Trickle-Pagination) fehlt. |
| Widget-/Tab-System | flexlayout (outer/inner Model), Widget-Restore nach Reload, Dirty-Indikator am Tab, Tabs-Detach | eigene `tabsStore` mit URL-Sync (`tabRoutes.ts`), Restore nach Reload ✓, Dirty-Block ✓ | URL-Sync ist sogar besser (Deep-Links). Detach entfällt bewusst. |
| Sidebars | Sidebar-Manager pro Editor-Typ (Dokument: AreablockTypes/ContentSettings/Config/Navigation; Asset: Details/Fokus) | DocumentTab: einblendbare Settings-Leiste; AssetTab: Subnav | Entsprechend; Erweiterung um „Notizen/Extras“-Schalter ggf. später. |
| Jobs/Background | Execution-Engine + Message-Bus-Handler + Rehydration nach Reload, Bottom-Widgets | Job-Engine + `/jobs` + SSE, UploadProgressModal | ReferenceCMS-artig; Jobs-UI als Panel-Widget (Badge + Liste) ausbauen (Runde 3). |
| Events | Mercure + Global-Message-Bus (Last-Event-ID, Backoff, Replay-Buffer) | SSE `/admin/api/v1/events` + 15 s Heartbeat | Server-Sent-Events genügen; Multi-Node über Redis-Pub/Sub vorbereitet. |
| Auth | Session-Cookie, kein Client-Token, globaler 401-Handler, in-place Login | Session-Cookie + CSRF-Header, 401 → Event → LoginView | TonkaGo sicherer (CSRF-Token). Rate-Limiter vorhanden (0018). |
| Permissions | `isAllowed(permission)` + Element-Permissions + Perspective-Kontext + Workspace-Grids in User/Rollen | `UserAccess` mit Global-Permissions + Workspace-Grants (7 Bits je Pfad) | Modell gleichwertig; **UI für Rollen/Workspaces fehlt** (Runde 1). |

**Zentrale Erkenntnis:** TonkaGo ist architektonisch auf Augenhöhe (Session+CSRF sogar strikter als ReferenceCMS, Versionierung mit Content-Hash besser als ReferenceCMSs Versionen, SSE statt Mercure). Die Lücken liegen fast ausschließlich in **Studio-Funktionen** (Verwaltungs-Tabs, Grid 2.0, Suche, AutoSave, Edit-Lock, Schedules) — nicht im Fundament.

---

## 2. ReferenceCMS-Funktionen im Einzelnen und TonkaGo-Status

### 2.1 App/Auth/Element-Querschnitt

| ReferenceCMS-Funktion | Funktionsweise (kurz) | TonkaGo | Priorität |
|---|---|---|---|
| Login/Logout/Session | POST `/login`, Reload nach Login, 401-Handler → in-place Login, Reload-on-Session-End | identisch (`/auth/login|logout|me`, 401-Event, `AuthGuard`) | — |
| Passwort-Reset per Token-Link | POST `/user/reset-password` + `/login/token` | CLI `tonkago user`; kein Self-Service-Reset | P3 (Runde 4) |
| 2FA | nur Modell-Feld im Core, UI über Bundle-Slot | nicht vorhanden | P3 (nach OIDC-Roadmap) |
| OAuth-Consent-Screen | separate Route `oauth/consent` | nicht vorhanden | P3 |
| Profil-Self-Service | update-profile/password/avatar | UsersTab nur admin-seitig | P2 (Runde 3) |
| Element-Selector (Modal) | XL-Modal mit Tree+Grid-Auswahl (single/multi), als API-Gateway-Handler für iframes | Drop-Zonen in Document-Link-Editor/Asset-Bricks; kein generischer Picker | **P1 (Runde 2)** — wird für Relations/Seiten-Auswahl dringend gebraucht |
| Properties/Tags/Notes/Dependencies-Tabs | Shared-Tabs in jedem Editor; Properties mit vordefinierten Vorlagen + inheritable; Tags als Checkbox-Baum + optimistisches Assign; Dependencies requires/required-by | `ElementExtras.tsx`: Properties+Tags+Notes ✓, **Dependencies fehlt**, vordefinierte Properties als Vorlage ✓ | **P1 (Runde 1)**: Dependencies-Tab ergänzen |
| Schedule-Tab (geplante Veröffentlichung) | `POST /schedules/{elementType}/{id}`, Aktion publish/unpublish je Zeit; im Save-Flow mitgespeichert | nicht vorhanden (Backend fehlt) | **P1 (Runde 3)** — Backend: `element_schedules` + Dispatcher-Goroutine |
| Workflow-Tab + Toolbar-Menu | `GET /workflows/details`, `POST /workflows/action` mit Place/Subject, Unsaved-Changes-Guard | `WorkflowStatus` im Object-Tab (Place + Transitions) ✓; fehlt in Asset/Document-Tabs | P2 (Runde 3): Panel in alle drei Tabs |
| Versions-Tab | Liste mit Accordion-Timeline, 2-Versionen-Vergleich, Publish (=Restore), Cleanup unveröffentlichter | Objects: Historie+Restore ✓; Assets: Versionen ✓; **Documents: kein Versions-UI**, kein Diff | **P1 (Runde 1/2)**: Document-Versionen-Tabs + Restore-Endpoint |
| Locate-in-Tree | After-Action-Öffnen der Node entlang `TreeLevelData` | Bäume refreshen, aber kein „hinspringen“ | P3 |
| open-element (per ID/Pfad öffnen) | Modal → `/elements/{t}/resolve` → Widget öffnen | Sidebar-Suche filtert Bäume; kein ID-Öffner | P2 (Runde 3) |

### 2.2 Asset-Modul

| ReferenceCMS-Funktion | Funktionsweise (kurz) | TonkaGo | Priorität |
|---|---|---|---|
| Asset-Tree + DnD-Upload inkl. Ordner-Struktur-Traversal | Prozess-Directory-Drop, Konflikt-Dialog (Replace/New-Version/Skip) | Upload pro Ordner + DnD-Dateien; kein Verzeichnis-Traversal, kein Konflikt-Dialog | P2 |
| Ordner-Grid (Listing) mit Column-Config, Feld-Filtern, Inline-Edit, Batch-Actions, Grid-Configs (speichern/teilen/favorit) | Decorator-Framework + Grid-Konfiguration-CRUD | AssetGridTab/ObjectGridTab einfach | **P1 (Runde 2 = Grid 2.0)** |
| Batch-Edit / Batch-Delete / Folder-Patch | `PATCH /assets` / `PATCH /assets/folder/{id}` / `DELETE /assets/batch-delete` → JobRun | nicht vorhanden | Runde 2 (Grid 2.0) |
| CSV/XLSX-Export (Selektion oder Ordner+Filter) | `POST /export/csv[folder/{id}]` + Job-Download | nicht vorhanden | Runde 2 |
| Custom Metadata (name/type/language/value) + vordefinierte Metadaten-Definitionen | eigener Tab + `/metadata/predefined` | nur Alt-Text/focus | P3 |
| Embedded Metadata (EXIF/IPTC read-only) | aus `custom-settings` | nicht vorhanden | P3 |
| Bild-Editor (MiniPaint-iframe) + Crop/Fokus als serverseitige Stream-Parameter | iframe-Editor → replace als Version | Crop-Formular/Fokus-Picker → `/assets/{id}/edit` ✓ | P2 (Feinschliff) |
| Thumbnail-Konfigurationen mit Transformationen/Media-Queries | `/thumbnails/image/config` mit Transform-Ketten | einfache Konfigurationen ✓ | P3 |
| Thumbnail-Clearing, Download-Optionen (custom/thumbnail), ZIP-Upload | diverse Endpoints | ZIP-Download ✓ (Job); Upload/Replace ✓ | P2/P3 |
| PDF-Scan-Status/Unsafe-View, Video-Thumbnail-Status | Polling-Endpoints | PDF-/Video-Preview ✓ (Range-Streaming) | P3 |

### 2.3 Data-Object-Modul

| ReferenceCMS-Funktion | Funktionsweise (kurz) | TonkaGo | Priorität |
|---|---|---|---|
| Objekt-Editor mit Layout-JSON (panel/tabpanel/…), Dynamic-Types je Feldtyp (~60 Typen) | `GET /data-objects/{id}/layout` → Registry-Rendering | Form-Generator aus Klassendefinition ✓ (Input/Textarea/Select/Wysiwyg/Image/Relation/…) | P2: weitere Feldtypen (number, date, checkbox, multiselect, boolean) |
| Vererbung + Break-Inheritance | `inheritanceData` + Overlay | nicht vorhanden | P3 |
| Varianten | type=variant | nicht vorhanden | P3 |
| Sprachvergleichs-Modus | Modal je Feld über Sprachen | Sprach-Umschalter ✓ | P3 |
| Klassen-Layout-Builder (Drag&Drop-Baum, Tag-Validierung, Import/Export, Custom Layouts, Field-Collections, Object-Bricks) | field-definitions-Editor | ClassTab als Formular-Field-Editor ✓; Import/Export fehlt; Bricks/FieldCollections fehlen | P2: **Klassen-Import/Export (JSON)**; P3: Layout-Builder |
| Feldtypen-Registries (Klassen-Editor/Grid/Filter je Typ) | 3 Registry-Systeme | Field-Registry im Core ✓ | entsprechend |
| Quantity-Value, Classification-Store, Select-Options-Verwaltung | eigene Widgets | nicht vorhanden | P3 |

### 2.4 Document-Modul

| ReferenceCMS-Funktion | Funktionsweise (kurz) | TonkaGo | Priorität |
|---|---|---|---|
| Iframe-WYSIWYG am Original-Layout, React-Portale in Marker, Editables-Live-Values im Iframe-Heap, Save liest zum Save-Zeitpunkt | Public-API-Bridge | IframeLayoutEditor macht genau das ✓ (Bricks-Controls + Inline-Inputs + Editable-Marker) | — |
| Areablock-Sidebar (Brick-Typen als Drag-Karten) + serverseitiges Brick-Render für neue Blöcke | `POST /documents/page-snippet/{id}/area-block/render` | „+ Brick“-Popup + direkt injiziertes Element ✓ (kein Server-Render nötig, da Studio den DOM kopiert) | — |
| Draft-AutoSave (Iframe 800 ms / Sidebar 500 ms mit Flush vor Save) + DraftAlert + „Entwurf löschen“ | Save-Task-Manager | manuelles „Layout speichern“; Draft-Tabelle im Backend ✓; **kein Debounce-AutoSave** | **P1 (Runde 2)** |
| Publish mit Pflichtfeld-Validierung | RequiredFields-Service über Editable-Definitionen | Publish-Button ✓; Pflichtfeld-Prüfung fehlt | P2 |
| Unpublish (auch aus Baum) | task=unpublish | Objekte ✓; Dokumente: Publish/Unpublish? — Publish ✓, Unpublish im Baum-Kontext fehlt | P2 (Runde 2) |
| Site-Form (Main-Domain, domains, Redirect, Error-Docs je Sprache) | `POST /documents/site/{id}` | „Zur Startseite umwandeln“-Modal ✓ (Site, Domains, 404-Seite) | P2: Redirect-to-Main-Domain + pro-Sprache-ErrorDocs |
| Übersetzungs-Verlinkung (Link/Unlink/Neu je Sprache) | `translation_group`-Endpoints | `translation_group_id` in DB, **keine UI** | P3 |
| Convert (page↔snippet↔link↔email) | `POST /documents/{id}/convert/{type}` | nicht vorhanden | P3 |
| SEO/Navigation/Config als Sidebars mit Zeichen-Zählern | Sidebar-Forms | Settings-Leiste ✓ (Template/Sprache/SEO/Nav) | — |
| Document-Versionen (Vergleich als serverseitiges HTML-Diff, Version-Iframe) | `GET /documents/diff-versions/from/{a}/to/{b}` | fehlt komplett | **P1 (Runde 1/2)** |
| Pretty-URL-Validierung, Content-Main-Document, Static-Generator | Sidebar-Felder | nicht vorhanden | P3 |

### 2.5 System-/Admin-Module

| ReferenceCMS-Funktion | Funktionsweise (kurz) | TonkaGo | Priorität |
|---|---|---|---|
| **User-/Rollen-Verwaltung mit Workspace-Grids** (Documents/Assets/Objects je path_prefix + 7 Rechte-Bits; Duplikat-Pfad-Check; Rollen-Clone; Rollen-Zuweisung) | Draft-Pattern, `PUT /user/{id}`/`PUT /role/{id}` | Backend vollständig (Rollen, Permissions, Workspaces, Zuweisung) — **Studio-UI fehlt** | **P1 (Runde 1)**: RolesTab + UsersTab-Erweiterung |
| Perspective-Editor + Widget-Reihen | `/perspectives/configuration` CRUD | nur `users.perspective` (content/admin) + Self-Service-Endpoint | P3 (erst wenn Widget-Reihen existenwert sind) |
| System-Settings (Localization/Debug/Website/Versionierung) | `/settings` + Formular | SettingsTab (Whitelist-Katalog) ✓ | P2: Default-Sprachen/Fallback + Versions-Retention ins UI |
| Tag-Verwaltung | Tree-CRUD `POST /tag`/`PUT /tags/{id}` (auch Move)/`DELETE` | Backend ✓ (`/tags` CRUD) — **Studio-Tab fehlt** | **P1 (Runde 1)** |
| Predefined Properties | Grid-Widget `POST /property`/`PUT /properties/{id}` | Backend ✓ — **Studio-Tab fehlt** | **P1 (Runde 1)** |
| Notes & Events global + per Element | `POST /notes`, Typen je ElementType | ElementExtras ✓ (Notes) | — |
| Papierkorb (Restore/Flush/Batch-Jobs) | `POST /recycle-bin/*` + Jobs | RecycleBinTab ✓ (Restore/Purge) | P2: Flush-all + Batch |
| **Suche** (Quick-Search-Modal All/Typen, Treffer-Preview, typ-Grids mit Filtern, Saved Searches) | `/search` + Listing-Framework | `/search` (SQL) + `/search/index` (OpenSearch) im Backend; **kein Such-Modal im Studio** | **P1 (Runde 2)** |
| Cache-Aktionen | `POST /cache`, `DELETE /cache/output`, `DELETE /cache/temporary-files` | CLI `tonkago cache clear`; kein Endpoint | P2 (Runde 3): `/cache/clear` + Menü-Aktion |
| Redirects | Grid + Import/Export + Cleanup | Redirects ✓ (site-scoped) | P2: CSV-Import/Export |
| Robots.txt, Website-Settings, Email-Log/Blocklist/Test-Mail | eigene Widgets | fehlen (Website-Settings ≈ Settings-KV) | P3 |
| Application-Logger, Reports, Rule-Builder, Ownership-Management, GDPR, Translations-Domain-Editor | eigene Widgets | Translations-Tab ✓ (CSV+XLIFF) | P3 |
| Login-Token-Link (passwortlos) | `GET /user/token-link/{id}` | nicht vorhanden | P3 (mit Passkeys-Roadmap) |

---

## 3. Priorisierung (Runden)

**Runde 1 — Verwaltung & Element-Extras (UI über vorhandene APIs):**
1. RolesTab: Rollen-CRUD mit Permissions-Checkliste und Workspace-Grants-Grid (7 Bits je Elementtyp/Pfad) + Zuweisung im UsersTab.
2. TagsTab (Verwaltung): Tag-Baum-CRUD.
3. PredefinedPropertiesTab (Verwaltung).
4. Dependencies-Tab in ElementExtras (alle drei Editoren).
5. Document-Versionen: Backend-Endpoint `GET /documents/{id}/versions` (+Restore) + Versions-Subnav im DocumentTab.

**Runde 2 — Grid 2.0, Suche, AutoSave:**
1. Grid 2.0 für AssetGrid/ObjectGrid: Spaltenauswahl (persistiert im localStorage), Feld-Filter, Batch-Delete, CSV-Export; Backend: `/assets/grid` + `/objects/grid` mit `columns`/`filters`-Body.
2. Globales Such-Modal (Quick-Search über `/search` + `/search/index`, Treffer → Tab öffnen).
3. Document-AutoSave (Debounce 800 ms, Draft-Flush vor Publish), Unpublish-Action für Seiten.
4. Element-Selector-Modal (Seiten/Assets/Objekte) für Relations-/Brick-Felder.

**Runde 3 — Schedules, Edit-Lock, Polish:**
1. Schedules (Backend: Tabelle + Dispatcher + API; UI: Schedule-Tab).
2. Edit-Lock (Backend: `element_locks` + Heartbeat; UI: Confirm-Modal, AutoSave-Gate).
3. Workflow-Panel in Asset/Document-Tabs; Cache-Clear-Action; Profil-Self-Service (Avatar/Passwort ändern).

**Runde 4 — Vertiefung (P3):** Objekt-Feldtypen-Erweiterung, Klassen-Import/Export, Site-Verfeinerung (Redirect-to-Main, Sprach-ErrorDocs), Übersetzungs-Verlinkung, Convert, Custom-Metadata, Thumbnail-Transformationen, Email-Log.

## 4. Sicherheitsprüfungen pro Runde (DoD)

- Alle neuen Endpoints: Session + CSRF, Rechteprüfung im Service (nicht im Handler), Rechte-Checks gegen `UserAccess` (Admin-Bypass dokumentiert).
- Workspace-Grants-UI: path-Prefix-Validierung serverseitig (muss `/`-beginnen), Duplikat-Abweisung (409).
- Tag-/Property-/Roles-Endpunkte: bereits vorhanden — UI nur mit bereits geprüften Rechten; keine neuen Rechte-Lücken.
- Grid 2.0: Identifier-Whitelist für Order/Columns (wie bestehende Grid-Endpoints), Pagination-Limits.
- E2E: `scripts/e2e-*` erweitern; DB-Tests für jeden neuen Endpoint (inkl. 401/403).
