// Document tab of the TonkaGo-Studio: settings (SEO, Navigation, Template,
// Sprache) auf der linken Seite einblendbar, Publish der Editables,
// Versions-Historie.
import { useEffect, useState } from "react";

import { apiFetch } from "../../api/client";
import { getAsset, type Asset } from "../../api/assets";
import {
  getDocument,
  publishDocument,
  updateDocumentSettings,
  type Document,
} from "../../api/documents";
import { IframeLayoutEditor, type BrickTypeView } from "./IframeLayoutEditor";
import { useAuthStore } from "../auth/authStore";
import { useTabsStore } from "../workspace/tabsStore";
import { messageOf } from "./messages";
import { Icon } from "../ui/Icon";

// Link target modes of a link document (ReferenceCMS-style): external URL,
// mailto: address or an internal reference to a document/asset by ID —
// internal targets resolve at read time so moves keep URLs alive.
type LinkMode = "url" | "mailto" | "document" | "asset";

interface Props {
  documentId: number;
}

const DEFAULT_TEMPLATE = "site/pages/default.html";

// DocumentSettings is the settings form state of a document tab (SEO,
// Navigation, Template and the link target of link documents).
interface DocumentSettings {
  template: string;
  language: string;
  seo_title: string;
  seo_description: string;
  seo_canonical: string;
  seo_robots: string;
  nav_name: string;
  nav_title: string;
  nav_hidden: boolean;
  link_target: string;
  link_document_id: number | null;
  link_asset_id: number | null;
}

const emptySettings = (template = DEFAULT_TEMPLATE): DocumentSettings => ({
  template,
  language: "de",
  seo_title: "",
  seo_description: "",
  seo_canonical: "",
  seo_robots: "",
  nav_name: "",
  nav_title: "",
  nav_hidden: false,
  link_target: "",
  link_document_id: null,
  link_asset_id: null,
});

export function DocumentTab({ documentId }: Props) {
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const activeKey = useTabsStore((state) => state.activeKey) ?? "";
  const setDirty = useTabsStore((state) => state.setDirty);

  const [document, setDocument] = useState<Document | null>(null);
  const [showSettings, setShowSettings] = useState(true);
  const [settings, setSettings] = useState<DocumentSettings>(emptySettings());
  // Flat editables placed by the page template ({{ .Doc.Input ... }}):
  // name → row with type and data; the iframe editor patches them.
  const [flatEditables, setFlatEditables] = useState<Record<string, { name: string; type: string; data: Record<string, unknown> }>>({});
  const [areas, setAreas] = useState<string[]>(["content"]);
  const [brickTypes, setBrickTypes] = useState<BrickTypeView[]>([]);

  // The brick registry lives on disk server-side; the studio reads it
  // through the API (extension labels drive the toolbars).
  useEffect(() => {
    apiFetch("/bricks")
      .then((response) => response.json())
      .then((body: BrickTypeView[]) => setBrickTypes(body ?? []))
      .catch(() => setBrickTypes([]));
  }, []);
  const [areaData, setAreaData] = useState<Record<string, { bricks: { id: string; type: string; data: Record<string, unknown> }[] }>>({});
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [reloadKey, setReloadKey] = useState(0);

  // buildEditablesPayload serializes the brick areas plus the template
  // placed flat editables for save and publish.
  const buildEditablesPayload = () => {
    const editables = Object.entries(areaData).map(([name, content]) => ({
      name,
      type: "block",
      data: JSON.stringify(content),
    }));
    for (const flat of Object.values(flatEditables)) {
      editables.push({ name: flat.name, type: flat.type, data: JSON.stringify(flat.data) });
    }
    return editables;
  };

  // patchFlatEditable merges one field change from the iframe editor.
  const patchFlatEditable = (name: string, type: string, patch: Record<string, unknown>) => {
    setFlatEditables((current) => {
      const existing = current[name];
      const row = existing ?? { name, type, data: {} };
      return { ...current, [name]: { ...row, type, data: { ...row.data, ...patch } } };
    });
    setDirty(activeKey, true);
  };

  // changeAreaData receives the next brick areas from the layout editor
  // (structural operations and inline field inputs) and marks the tab
  // dirty.
  const changeAreaData = (next: Record<string, { bricks: { id: string; type: string; data: Record<string, unknown> }[] }>) => {
    setAreaData(next);
    setDirty(activeKey, true);
  };

  useEffect(() => {
    void getDocument(documentId)
      .then((loaded) => {
        setDocument(loaded);
        setSettings({
          ...emptySettings(loaded.template || DEFAULT_TEMPLATE),
          language: loaded.language || "de",
          seo_title: loaded.seo_title || "",
          nav_name: loaded.nav_name || "",
          link_target: loaded.link_target || "",
          link_document_id: loaded.link_document_id ?? null,
          link_asset_id: loaded.link_asset_id ?? null,
        });
        const flats: Record<string, { name: string; type: string; data: Record<string, unknown> }> = {};
        for (const editable of loaded.editables) {
          if (editable.name.startsWith("areas:")) {
            continue;
          }
          // Unwrap doubly-encoded rows from older builds.
          let data = editable.data as unknown;
          if (typeof data === "string") {
            try {
              data = JSON.parse(data);
            } catch {
              data = null;
            }
          }
          flats[editable.name] = {
            name: editable.name,
            type: editable.type,
            data: data && typeof data === "object" ? (data as Record<string, unknown>) : {},
          };
        }
        setFlatEditables(flats);
        // Load the areas of the template and any stored brick areas.
        void fetch(`/admin/api/v1/documents/areas?template=${encodeURIComponent(loaded.template || "")}`, {
          credentials: "include",
        })
          .then((response) => response.json())
          .then((body) => setAreas(body.areas ?? ["content"]))
          .catch(() => setAreas(["content"]));
        const stored: Record<string, { bricks: { id: string; type: string; data: Record<string, unknown> }[] }> = {};
        for (const editable of loaded.editables) {
          if (!editable.name.startsWith("areas:")) {
            continue;
          }
          // Rows stored by older builds carry the brick list as a
          // doubly-encoded JSON string; unwrap it before use.
          let content = editable.data as unknown;
          if (typeof content === "string") {
            try {
              content = JSON.parse(content);
            } catch {
              content = null;
            }
          }
          if (content && typeof content === "object" && Array.isArray((content as { bricks?: unknown }).bricks)) {
            stored[editable.name] = content as { bricks: { id: string; type: string; data: Record<string, unknown> }[] };
          } else {
            stored[editable.name] = { bricks: [] };
          }
        }
        setAreaData(stored);
        if (loaded.editables.length > 0) {
          setShowSettings(false);
        }
      })
      .catch((err) => setError(messageOf(err)));
  }, [documentId]);

  if (!document) {
    return <div className="document-tab">{error && <p role="alert">{error}</p>}</div>;
  }

  const patchSettings = (patch: Partial<typeof settings>) => {
    setSettings((current) => ({ ...current, ...patch }));
    setDirty(activeKey, true);
  };

  const saveSettings = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const updated = await updateDocumentSettings(csrfToken ?? "", documentId, settings);
      setDocument(updated);
      setNotice("Einstellungen gespeichert.");
      setDirty(activeKey, false);
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  const isPage = document.type === "page" || document.type === "snippet";

  return (
    <div className="document-tab">
      <h2>{document.path}</h2>
      {error && <p role="alert">{error}</p>}
      {notice && <p className="ok">{notice}</p>}
      {document.published && <p className="ok">veröffentlicht</p>}
      {(() => {
        const base = import.meta.env.VITE_API_BASE_URL as string | undefined;
        const previewURL = `${base ?? ""}/admin/api/v1/documents/${documentId}/preview`;
        return (
          <>
            <div className="actions">
              {isPage && (
              <button
                type="button"
                disabled={busy}
                onClick={() => {
                  const editables = buildEditablesPayload();
                  setBusy(true);
                  setError(null);
                  apiFetch(`/documents/${documentId}/save`, {
                    method: "POST",
                    body: JSON.stringify({ editables }),
                  }, csrfToken ?? "")
                    .then((response) => response.json() as Promise<{ version: number }>)
                    .then((result) => {
                      setNotice(`Layout gespeichert (Version ${result.version}).`);
                      setDirty(activeKey, false);
                      setReloadKey((current) => current + 1);
                    })
                    .catch((err) => setError(messageOf(err)))
                    .finally(() => setBusy(false));
                }}
              >
                💾 Layout speichern
              </button>
              )}
              <button
                type="button"
                disabled={busy}
                onClick={() => {
                  const editables = buildEditablesPayload();
                  setBusy(true);
                  setError(null);
                  setNotice(null);
                  publishDocument(csrfToken ?? "", documentId, editables)
                    .then((result) => {
                      setNotice(`Veröffentlicht (Version ${result.version}).`);
                      setDirty(activeKey, false);
                      setReloadKey((current) => current + 1);
                      window.dispatchEvent(new CustomEvent("tonkago:tree-changed"));
                    })
                    .catch((err) => setError(messageOf(err)))
                    .finally(() => setBusy(false));
                }}
              >
                Veröffentlichen
              </button>
              <a
                className="preview-link"
                href={previewURL}
                target="_blank"
                rel="noreferrer"
              >
                🖥 Vorschau in neuem Tab
              </a>
            </div>
            {document.type === "link" && (
              <LinkEditor
                document={document}
                settings={settings}
                onPatch={patchSettings}
                onSaved={() => setNotice("Link-Ziel gespeichert.")}
              />
            )}
            {isPage && (
              <IframeLayoutEditor
                areas={areas}
                areaData={areaData}
                onChange={changeAreaData}
                onEditableChange={patchFlatEditable}
                previewURL={previewURL}
                reloadKey={reloadKey}
                brickTypes={brickTypes}
              />
            )}
          </>
        );
      })()}

      {isPage && (
        <button type="button" className="settings-toggle" onClick={() => setShowSettings(!showSettings)}>
          <Icon name="settings" /> {showSettings ? "Einstellungen ausblenden" : "Einstellungen einblenden"}
        </button>
      )}

      {(isPage || document.type === "link") && (
        <div className="document-layout">
          {showSettings && (
            <div className="document-settings">
              <h3>Einstellungen</h3>
              <label>
                Template
                <input value={settings.template} onChange={(event) => patchSettings({ template: event.target.value })} />
              </label>
              <label>
                Sprache
                <input value={settings.language} onChange={(event) => patchSettings({ language: event.target.value })} />
              </label>
              <label>
                SEO-Titel
                <input value={settings.seo_title} onChange={(event) => patchSettings({ seo_title: event.target.value })} />
              </label>
              <label>
                SEO-Beschreibung
                <input
                  value={settings.seo_description}
                  onChange={(event) => patchSettings({ seo_description: event.target.value })}
                />
              </label>
              <label>
                Canonical
                <input
                  value={settings.seo_canonical}
                  onChange={(event) => patchSettings({ seo_canonical: event.target.value })}
                />
              </label>
              <label>
                Robots
                <input value={settings.seo_robots} onChange={(event) => patchSettings({ seo_robots: event.target.value })} />
              </label>
              <label>
                Navigationsname
                <input value={settings.nav_name} onChange={(event) => patchSettings({ nav_name: event.target.value })} />
              </label>
              <label className="checkbox">
                <input
                  type="checkbox"
                  checked={settings.nav_hidden}
                  onChange={(event) => patchSettings({ nav_hidden: event.target.checked })}
                />
                In Navigation verstecken
              </label>
              {document.type === "link" && (
                <p className="hint">Link-Ziel wird im Link-Editor oben gepflegt.</p>
              )}
              <div className="actions">
                <button type="button" disabled={busy} onClick={() => void saveSettings()}>
                  Einstellungen speichern
                </button>
              </div>
            </div>
          )}
        </div>
      )}

      {document.type === "folder" && (
        <p className="hint">Ordner: Gliedereinander-Seiten und Links sammeln; die Navigation zeigt ihn als Gruppe mit seinen Kindern.</p>
      )}
      {document.type === "link" && (
        <p className="hint">Link-Dokument: Die öffentliche URL leitet zum Ziel weiter; interne Ziele (Seite/Asset) folgen Verschiebungen über die gespeicherte ID.</p>
      )}
    </div>
  );
}

// LinkEditor is the ReferenceCMS-style link editor: choose URL, E-Mail,
// Seite or Asset as target. Internal targets are set by dragging a
// document or asset in; only the ID is stored, the display shows the
// current path so moves and renames keep the link working.
function LinkEditor({ document, settings, onPatch, onSaved }: {
  document: Document;
  settings: DocumentSettings;
  onPatch: (patch: Partial<DocumentSettings>) => void;
  onSaved: () => void;
}) {
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const [mode, setMode] = useState<LinkMode>(() =>
    settings.link_document_id !== null ? "document"
      : settings.link_asset_id !== null ? "asset"
      : settings.link_target.toLowerCase().startsWith("mailto:") ? "mailto"
      : "url",
  );
  const [targetPath, setTargetPath] = useState<string>("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  // Resolve the display name of the internal target (path of the
  // document or filename of the asset).
  useEffect(() => {
    if (mode === "document" && settings.link_document_id !== null) {
      void getDocument(settings.link_document_id)
        .then((row) => setTargetPath(row.path))
        .catch(() => setTargetPath(`Dokument #${settings.link_document_id}`));
    } else if (mode === "asset" && settings.link_asset_id !== null) {
      void getAsset(settings.link_asset_id)
        .then((row: Asset) => setTargetPath(row.path || row.filename))
        .catch(() => setTargetPath(`Asset #${settings.link_asset_id}`));
    } else {
      setTargetPath("");
    }
  }, [mode, settings.link_document_id, settings.link_asset_id]);

  const switchMode = (next: LinkMode) => {
    setMode(next);
    onPatch({ link_document_id: null, link_asset_id: null, link_target: "" });
  };

  const url = mode === "mailto" ? settings.link_target.replace(/^mailto:/i, "") : settings.link_target;
  const setURL = (value: string) => {
    onPatch({ link_target: mode === "mailto" && value.trim() !== "" ? `mailto:${value.trim()}` : value });
  };

  const save = async () => {
    setBusy(true);
    setError(null);
    try {
      await updateDocumentSettings(csrfToken ?? "", document.id, settings);
      onSaved();
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  const onDrop = (event: React.DragEvent) => {
    event.preventDefault();
    const documentID = Number(event.dataTransfer.getData("text/tonkago-document"));
    const assetID = Number(event.dataTransfer.getData("text/tonkago-asset"));
    if (documentID) {
      setMode("document");
      onPatch({ link_document_id: documentID, link_asset_id: null, link_target: "" });
    } else if (assetID) {
      setMode("asset");
      onPatch({ link_asset_id: assetID, link_document_id: null, link_target: "" });
    }
  };

  return (
    <div className="link-editor">
      <h3><Icon name="link" /> Link-Ziel</h3>
      <div className="class-groups">
        {([
          ["url", "public", "URL"],
          ["mailto", "mail", "E-Mail"],
          ["document", "description", "Seite"],
          ["asset", "image", "Asset"],
        ] as const).map(([option, icon, label]) => (
          <button
            key={option}
            type="button"
            className={`class-option ${mode === option ? "class-option-selected" : ""}`}
            onClick={() => switchMode(option)}
          >
            <Icon name={icon} /> {label}
          </button>
        ))}
      </div>
      {(mode === "url" || mode === "mailto") && (
        <label className="field">
          <span>{mode === "url" ? "URL (http/https)" : "E-Mail-Adresse"}</span>
          <input
            value={url}
            placeholder={mode === "url" ? "https://example.com" : "name@example.com"}
            onChange={(event) => setURL(event.target.value)}
          />
        </label>
      )}
      {(mode === "document" || mode === "asset") && (
        <div
          className="link-dropzone"
          onDragOver={(event) => event.preventDefault()}
          onDrop={onDrop}
        >
          {targetPath ? (
            <span>
              <Icon name={mode === "document" ? "description" : "image"} />{" "}
              <code>{targetPath}</code>
              <small> — verknüpft über ID #{mode === "document" ? settings.link_document_id : settings.link_asset_id}</small>
            </span>
          ) : (
            <span className="hint">Seite/Asset hier hineinziehen — gespeichert wird die ID, angezeigt der Pfad.</span>
          )}
        </div>
      )}
      {error && <p role="alert">{error}</p>}
      <div className="actions">
        <button type="button" className="primary" disabled={busy} onClick={() => void save()}>
          Link speichern
        </button>
      </div>
    </div>
  );
}
