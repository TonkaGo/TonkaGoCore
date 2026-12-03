// Document tab of the Patina-Studio: settings (SEO, Navigation, Template,
// Sprache) auf der linken Seite einblendbar, Publish der Editables,
// Versions-Historie.
import { useEffect, useState } from "react";

import {
  getDocument,
  publishDocument,
  updateDocumentSettings,
  type Document,
} from "../../api/documents";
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
  const [editableTexts, setEditableTexts] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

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
        const texts: Record<string, string> = {};
        for (const editable of loaded.editables) {
          if (typeof editable.data === "string") {
            texts[editable.name] = editable.data;
          } else if (editable.data !== null && typeof editable.data === "object") {
            texts[editable.name] = String((editable.data as Record<string, unknown>).text ?? "");
          }
        }
        setEditableTexts(texts);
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

  const patchEditable = (name: string, value: string) => {
    setEditableTexts((current) => ({ ...current, [name]: value }));
    setDirty(activeKey, true);
  };

  const addEditable = () => {
    const name = window.prompt("Name des Editables (z. B. headline)");
    if (!name) {
      return;
    }
    setEditableTexts((current) => ({ ...current, [name]: "" }));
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

  const publish = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const editables = Object.entries(editableTexts).map(([name, text]) => ({
        name,
        type: name === "headline" ? "input" : "wysiwyg",
        data: JSON.stringify({ text }),
      }));
      const result = await publishDocument(csrfToken ?? "", documentId, editables);
      setNotice(`Veröffentlicht (Version ${result.version}).`);
      setDirty(activeKey, false);
      window.dispatchEvent(new CustomEvent("patina:tree-changed"));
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
          <div className="document-editables">
            <h3>Editables</h3>
            {Object.entries(editableTexts).map(([name, text]) => (
              <label key={name}>
                {name}
                {name === "headline" ? (
                  <input value={text} onChange={(event) => patchEditable(name, event.target.value)} />
                ) : (
                  <textarea rows={4} value={text} onChange={(event) => patchEditable(name, event.target.value)} />
                )}
              </label>
            ))}
            {Object.keys(editableTexts).length === 0 && (
              <p className="hint">Noch keine Editables — beim ersten Veröffentlichen werden sie angelegt.</p>
            )}
            <button type="button" onClick={addEditable}>
              + Editable
            </button>
            <div className="actions">
              <button type="button" disabled={busy} onClick={() => void publish()}>
                Veröffentlichen
              </button>
            </div>
          </div>
        </div>
      )}

      {document.type === "link" && (
        <p className="hint">Link-Dokument: Ziel in den Einstellungen setzen.</p>
      )}
    </div>
  );
}
