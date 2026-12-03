// Document tab of the Patina-Studio: settings (SEO, Navigation, Template,
// Sprache) auf der linken Seite einblendbar, Publish der Editables,
// Versions-Historie.
import { useEffect, useState } from "react";

import { apiFetch } from "../../api/client";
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

interface Props {
  documentId: number;
}

const DEFAULT_TEMPLATE = "site/pages/default.html";

export function DocumentTab({ documentId }: Props) {
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const activeKey = useTabsStore((state) => state.activeKey) ?? "";
  const setDirty = useTabsStore((state) => state.setDirty);

  const [document, setDocument] = useState<Document | null>(null);
  const [showSettings, setShowSettings] = useState(true);
  const [settings, setSettings] = useState({
    template: DEFAULT_TEMPLATE,
    language: "de",
    seo_title: "",
    seo_description: "",
    seo_canonical: "",
    seo_robots: "",
    nav_name: "",
    nav_title: "",
    nav_hidden: false,
    link_target: "",
  });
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
  };

  useEffect(() => {
    void getDocument(documentId)
      .then((loaded) => {
        setDocument(loaded);
        setSettings({
          template: loaded.template || DEFAULT_TEMPLATE,
          language: loaded.language || "de",
          seo_title: loaded.seo_title || "",
          seo_description: "",
          seo_canonical: "",
          seo_robots: "",
          nav_name: loaded.nav_name || "",
          nav_title: "",
          nav_hidden: false,
          link_target: loaded.link_target || "",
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
                      window.dispatchEvent(new CustomEvent("patina:tree-changed"));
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
            {isPage && (
              <IframeLayoutEditor
                areas={areas}
                areaData={areaData}
                onChange={setAreaData}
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
          {showSettings ? "⚙ Einstellungen ausblenden" : "⚙ Einstellungen einblenden"}
        </button>
      )}

      {isPage && (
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
                <label>
                  Link-Ziel
                  <input
                    value={settings.link_target}
                    onChange={(event) => patchSettings({ link_target: event.target.value })}
                  />
                </label>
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

      {document.type === "link" && (
        <p className="hint">Link-Dokument: Ziel in den Einstellungen setzen.</p>
      )}
    </div>
  );
}
