# Studio feature comparison and implementation history

This comparison records the December 2026 design review. See the [Studio guide](https://github.com/TonkaGo/TonkaGoStudio#guide) for current behavior and [architecture](../ARCHITECTURE.md) for binding decisions.

## Architectural pattern of the reference studio (relevance for TonkaGo)

| Models | Reference CMS | TonkaGo is current | Assessment |
|---|---|---|---|
| Server state | RTK Query with Tag-Based Cache Disability | condition + handwritten `apiFetch` wrapper, refresh over SSE `tonkago:tree-changed` | TonkaGo is simpler; SSE covers disability. No redux needed. |
| Draft patterns | Redux entity adapter per element, `changes` flag map, only changed areas in the payload | Tab local state + `dirty` flag; Documents: Draft table in the backend; Objects: Optimistic Locking | Core patterns are identical; document and keep consistent. |
| Save Task Manager | One running task per item, AutoSave is queued/replaced, edit-lock gate | No AutoSave, no Task Manager | Implement (Round 2): Debounce-AutoSave in DocumentTab/AssetTab/ObjectTab with single runner semantics. |
| Edit-Lock | Automatic Lock on the first edit, Confirm modal on foreign lock, Renewal 15 min, Release on Unmount | only manual `locked` flags (rename/deny save) | Implementable: `element_locks` table + GET/POST/DELETE `/elements/{kind}/{id}/editlock` (round 3). |
| Grid system | TanStack Table + Listing Framework (Decorators: Paging/Sorting/Selection/InlineEdit/Filters/ColumnConfig), save/share/favore grid configurations | AssetGridTab/ObjectGridTab: fixed columns, search, sorting, pagination | Largest gap → **Grid 2.0** (round 2, see §4.3). |
| Tree system | Generic element tree (lazy load, search, node pager, DnD, context menu registry, locate-in-tree) | three trees with lazy load, search, DnD, context menu | At reference CMS level; little thing: Pager at the node (trickle pagination) is missing. |
| Widget/Tab system | flexlayout (outer/inner model), widget restore by reload, dirty indicator on the tab, tabs-detach | own `tabsStore` with URL sync (`tabRoutes.ts`), restore to reload ✓, dirty block ✓ | URL sync is even better (deep links). Detach is deliberately omitted. |
| Sidebars | Sidebar manager per editor type (document: AreablockTypes/ContentSettings/Config/Navigation; Asset: Details/Focus) | DocumentTab: blendable Settings Bar; AssetTab: Subnav | Corresponding; Extension to “Notes/Extras” switch later if necessary. |
| Jobs/Background | Execution Engine + Message Bus Handler + Rehydration by Reload, Bottom Widgets | Job Engine + `/jobs` + SSE, UploadProgressModal | Editor-like; expand jobs UI as a panel widget (badge + list) (round 3). |
| Events | Mercure + Global Message Bus (Last Event ID, Backoff, Replay buffer) | SSE `/admin/api/v1/events` + 15 s Heartbeat | Server Sent Events are sufficient; Multi-Node prepared via Redis-Pub/Sub. |
| Authentic | Session cookie, no client token, global 401 handlers, in-place login | Session cookie + CSRF header, 401 → Event → LoginView | TonkaGo more secure (CSRF tokens). rate limiter available (0018). |
| Permissions | `isAllowed(permission)` + Element Permissions + Perspective Context + Workspace Grids in User/Roles | `UserAccess` with Global Permissions + Workspace Grants (7 bits per path) | Model equivalent; **UI for roles/workspaces is missing** (round 1). |

**Central insight:** TonkaGo is architecturally at eye level (Session+CSRF even stricter than reference CMS, versioning with content hash better than reference CMS versions, SSE instead of Mercure). The gaps are almost exclusively in **Studio functions** (administration tabs, Grid 2.0, search, AutoSave, Edit-Lock, Schedules) — not in the foundation.

---

## Reference CMS functions in detail and TonkaGo status

### 2.1 App/Auth/Element cross-section

| Reference CMS function | Operation (short) | TonkaGo | Priority |
|---|---|---|---|
| Login/Logout/session | POST `/login`, Reload by Login, 401 Trader → in-place Login, Reload-on-Session End | identical (`/auth/login)|logout|meme`, 401-Event, `AuthGuard` | — |
| Password reset by token link | POST `/user/reset-password` + `/login/token` | CLI `tonkago user`; no self-service reset | P3 (Round 4) |
| 2FA | only model field in the core, UI via bundle slot | Not available | P3 (according to OIDC roadmap) |
| OAuth Consent screen | Separate route `oauth/consent` | Not available | P3 |
| Profile self-service | update profiles/password/avatar | UsersTab only admin-side | P2 (round 3) |
| Element Selector (Modal) | XL modal with Tree+Grid selection (single/multi), as an API gateway handler for iframes | Drop zones in document link editor/asset bricks; not a generic picker | **P1 (round 2)** — urgently needed for relations/page selection |
| Properties/Tags/Notes/Dependencies tabs | Shared tabs in each editor; Properties with predefined templates + inheritable; Tags as checkbox tree + optimistic assign; Dependencies required/required-by | `ElementExtras.tsx`: Properties+Tags+Notes ✓, **Dependencies missing**, predefined properties as template ✓ | **P1 (round 1)**: add dependencies tab |
| Schedule tab (planned publication) | `POST /schedules/{elementType}/{id}`, action publish/unpublish per time; saved in the save flow | Not available (backend missing) | **P1 (Round 3)** — Backend: `element_schedules` + Dispatcher goroutine |
| Workflow tab + Toolbar menu | `GET /workflows/details`, `POST /workflows/action` with Place/Subject, Unsaved Changes-Guard | `WorkflowStatus` in the Object tab (Place + Transitions) ✓; missing in Asset/Document tabs | P2 (Round 3): Panel in all three tabs |
| Version tab | List with Accordion timeline, 2-version comparison, Publish (=Restore), Cleanup unreleased | Objects: History+Restore ✓; Assets: Versions ✓; **Documents: no version UI**, no diff | **P1 (round 1/2)**: Document version tabs + Restore endpoint |
| Locate-in-tree | After-action opening of the node along `TreeLevelData` | Trees refresh, but not “jump” | P3 |
| open element (open via ID/path) | Modal → `/elements/{t}/resolve` → Widget open | Sidebar search filters trees; no ID opener | P2 (round 3) |

### 2.2 Asset module

| Reference CMS function | Operation (short) | TonkaGo | Priority |
|---|---|---|---|
| Asset Tree + DnD upload including folder structure traversal | Process Directory Drop, Conflict Dialogue (Replace/New Version/Skip) | Upload per folder + DnD files; no directory traversal, no conflict dialog | P2 |
| Listing with column config, field filters, inline edit, batch actions, grid configs (save/share/favorit) | Decorator Framework + Grid Configuration CRUD | AssetGridTab/ObjectGridTab | **P1 (Round 2 = Grid 2.0)** |
| Batch-Edit / Batch-Delete / Folder Patch | `PATCH /assets` / `PATCH /assets/folder/{id}` / `DELETE /assets/batch-delete` → JobRun | Not available | Round 2 (Grid 2.0) |
| CSV/XLSX export (Selection or Folder+Filter) | `POST /export/csv[folder/{id}]` + Job Download | Not available | Round 2 |
| Custom metadata (name/type/language/value) + predefined metadata definitions | own tab + `/metadata/predefined` | only alt text/focus | P3 |
| Embedded metadata (EXIF/IPTC read-only) | from `custom-settings` | Not available | P3 |
| Image Editor (MiniPaint iframe) + Crop/Focus as server-side stream parameters | iframe editor replace as version | Crop Form/Focus Picker → `/assets/{id}/edit` ✓ | P2 (fine cut) |
| Thumbnail configurations with transformations/media queries | `/thumbnails/image/config` with Transform Chains | Simple configurations ✓ | P3 |
| Thumbnail clearing, download options (custom/thumbnail), ZIP upload | Various endpoints | ZIP download ✓ (job); upload/replace ✓ | P2/P3 |
| PDF scan status/unsafe view, video thumbnail status | Polling endpoints | PDF-/Video-Preview ✓ (Range-Streaming) | P3 |

### 2.3 Data object module

| Reference CMS function | Operation (short) | TonkaGo | Priority |
|---|---|---|---|
| Object Editor with Layout JSON (panel/tabpanel/...), Dynamic Types per field type (~60 types) | `GET /data-objects/{id}/layout` Registry Rendering | Form generator from class definition ✓ (Input/Textarea/Select/Wysiwyg/Image/Relation/...) | P2: further field types (number, date, checkbox, multiselect, boolean) |
| Inheritance + Break-Inheritance | `inheritanceData` + Overlay | Not available | P3 |
| Variants | type=variant | Not available | P3 |
| Language Comparison Mode | Modal per field across languages | Voice changeover switch ✓ | P3 |
| Class layout builder (drag&drop tree, tag validation, import/export, custom layouts, field collections, object bricks) | field definition editor | ClassTab as Form Field Editor ✓; Import/Export missing; Bricks/FieldCollections missing | P2: **Class Import/Export (JSON)**; P3: Layout Builder |
| Field type registries (class editor/grid/filter per type) | 3 Registry systems | Field Registry in the Core ✓ | appropriately appropriate |
| Quantity Value, Classification Store, Select Options Management | Own widgets | Not available | P3 |

### 2.4 Document module

| Reference CMS function | Operation (short) | TonkaGo | Priority |
|---|---|---|---|
| Iframe-WYSIWYG on the original layout, React portals in markers, Editables live values in the iframe heap, Save reads at save time | Public API Bridge | IframeLayoutEditor does just that ✓ (Bricks Controls + Inline Inputs + Editable Markers) | — |
| Areablock sidebar (brick types as drag cards) + server-side brick render for new blocks | `POST /documents/page-snippet/{id}/area-block/render` | “+ Brick” popup + directly injected element ✓ (no server render necessary because Studio copies the DOM) | — |
| Draft-AutoSave (Iframe 800 ms / Sidebar 500 ms with flush before Save) + DraftAlert + “Delete draft” | Save Task Manager | manual “save layout”; draft table in the backend ✓; **no debounce AutoSave** | **P1 (round 2)** |
| Publish with mandatory field validation | RequiredFields service via editable definitions | Publish button ✓; mandatory field check is missing | P2 |
| Unpublish (also from tree) | Task=unpublished | Objects ✓; Documents: Publish/Unpublish? — Publish ✓, Unpublish missing in the tree context | P2 (round 2) |
| Site form (main domain, domains, redirect, error docs per language) | `POST /documents/site/{id}` | “Convert to homepage”-Modal ✓ (site, domains, 404 page) | P2: Redirect-to-main domain + pro-language error docs |
| Translation link (Link/Unlink/New per language) | `translation_group` endpoints | `translation_group_id` in DB, **no UI** | P3 |
| Convert (page↔snippet↔link↔email) | `POST /documents/{id}/convert/{type}` | Not available | P3 |
| SEO/Navigation/Config as sidebars with drawing counters | Sidebar forms | Settings bar ✓ (template/language/SEO/Nav) | — |
| Document versions (comparison as server-side HTML diff, version iframe) | `GET /documents/diff-versions/from/{a}/to/{b}` | Completely missing | **P1 (round 1/2)** |
| Pretty URL Validation, Content Main Document, Static Generator | Sidebar fields | Not available | P3 |

### 2.5 System/Admin Modules

| Reference CMS function | Operation (short) | TonkaGo | Priority |
|---|---|---|---|
| **User/role management with workspace grids** (documents/assets/objects per path_prefix + 7 rights bits; duplicate path check; role clone; role assignment) | Draft patterns, `PUT /user/{id}`/`PUT /role/{id}` | Backend completely (roles, permissions, workspaces, assignment) — **Studio UI missing** | **P1 (round 1)**: RolesTab + UsersTab extension |
| Perspective Editor + Widget Series | `/perspectives/configuration` CRUD | only `users.perspective` (content/admin) + self-service endpoint | P3 (only if widget series are existential) |
| System settings (Localization/Debug/Website/Versioning) | `/settings` + Form | SettingsTab (whitelist catalogue) | P2: Default Languages/Fallback + Version Retention to UI |
| Tag management | Tree-CRUD `POST /tag`/`PUT /tags/{id}` (also Move)/`DELETE` | Backend ✓ (`/tags` CRUD) — **Studio tab missing** | **P1 (round 1)** |
| Predefined Properties | Grid widget `POST /property`/`PUT /properties/{id}` | Backend ✓ — **Studio tab missing** | **P1 (round 1)** |
| Notes & Events global + per Element | `POST /notes`, types per ElementType | ElementExtras ✓ (Notes) | — |
| Trash (Restore/Flush/Batch-Jobs) | `POST /recycle-bin/*` + Jobs | RecycleBinTab ✓ (Restore/Purge) | P2: Flush-all + Batch |
| **Search** (Quick search modal All/Types, hit preview, type grids with filters, saved searches) | `/search` + Listing Framework | `/search` (SQL) + `/search/index` (OpenSearch) in the backend; **no search mode in the studio** | **P1 (round 2)** |
| Cache actions | `POST /cache`, `DELETE /cache/output`, `DELETE /cache/temporary-files` | CLI `tonkago cache clear`; no endpoint | P2 (Round 3): `/cache/clear` + Menu Action |
| Redirects | Grid + Import/Export + Cleanup | Redirects ✓ (site-scoped) | P2: CSV import/export |
| Robots.txt, Website Settings, Email Log/Blocklist/Test Mail | Own widgets | missing (Website settings ≈ Settings-KV) | P3 |
| Application Logger, Reports, Rule Builder, Ownership Management, GDPR, Translations Domain Editor | Own widgets | Translation tab ✓ (CSV+XLIFF) | P3 |
| Login token link (passwordless) | `GET /user/token-link/{id}` | Not available | P3 (with Passkeys roadmap) |

---

## Prioritization (rounds)

**Round 1 — Management & Element Extras (UI via existing APIs):**
1. RolesTab: role CRUD with permissions checklist and workspace grants grid (7 bits per element type/path) + allocation in the UsersTab.
2. TagsTab (administration): Tag-tree CRUD.
3. PredefinedPropertiesTab (administration).
4. Dependencies tab in ElementExtras (all three editors).
5. Document versions: Backend-Endpoint `GET /documents/{id}/versions` (+Restore) + Version Subnav in the DocumentTab.

**Round 2 — Grid 2.0, Search, AutoSave:**
1. Grid 2.0 for AssetGrid/ObjectGrid: column selection (persistent in localStorage), field filter, batch delete, CSV export; backend: `/assets/grid` + `/objects/grid` with `columns`/`filters`-body.
2. Global search modal (quick search via `/search` + `/search/index`, hits → open tab).
3. Document-AutoSave (Debounce 800 ms, draft flush before publish), unpublish action for pages.
4. Element selector modal (pages/assets/objects) for relation/brick fields.

**Round 3 — Schedules, Edit-Lock, Polish:**
1. Schedules (Backend: Table + Dispatcher + API; UI: Schedule Tab).
2. Edit-Lock (backend: `element_locks` + Heartbeat; UI: Confirm-Modal, AutoSave-Gate).
3. Workflow panel in asset/document tabs; cache clear action; profile self-service (change avatar/password).

**Round 4 — Deepening (P3):** Object field type extension, class import/export, site refinement (redirect-to-main, language error docs), translation linking, convert, custom metadata, thumbnail transformations, email log.

## Security checks per round (DoD)

- All new endpoints: Session + CSRF, rights check in the service (not in the handler), rights checks against `UserAccess` (admin bypass documented).
- Workspace Grants UI: path-prefix validation server-side (must start `/`), duplicate rejection (409).
- Tag/Property/Roles endpoints: already available — UI only with already verified rights; no new rights gaps.
- Grid 2.0: Identifier whitelist for order/columns (such as existing grid endpoints), pagination limits.
- E2E: Extend `scripts/e2e-*`; DB tests for each new endpoint (including 401/403).
