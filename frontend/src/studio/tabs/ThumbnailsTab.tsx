// Thumbnail configurations tab of the Verwaltungsbereich: sizes, mode,
// format and quality of the automatic thumbnails.
import { useEffect, useState } from "react";

import { apiFetch, apiJson } from "../../api/client";
import { useAuthStore } from "../auth/authStore";
import { messageOf } from "./messages";

interface ThumbnailConfigRow {
  id: number;
  name: string;
  width: number;
  height: number;
  mode: string;
  format: string;
  quality: number;
}

export function ThumbnailsTab() {
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const [configs, setConfigs] = useState<ThumbnailConfigRow[]>([]);
  const [draft, setDraft] = useState<ThumbnailConfigRow>({
    id: 0,
    name: "",
    width: 400,
    height: 300,
    mode: "focus",
    format: "jpeg",
    quality: 82,
  });
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const load = () => {
    void apiJson<ThumbnailConfigRow[]>("/thumbnails")
      .then(setConfigs)
      .catch((err) => setError(messageOf(err)));
  };

  useEffect(load, []);

  const create = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch("/thumbnails", { method: "POST", body: JSON.stringify(draft) }, csrfToken ?? "");
      setNotice(`Konfiguration „${draft.name}“ angelegt.`);
      setDraft({ ...draft, name: "" });
      load();
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  const update = async (config: ThumbnailConfigRow) => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(`/thumbnails/${config.id}`, {
        method: "PUT",
        body: JSON.stringify({ width: config.width, height: config.height, mode: config.mode, format: config.format, quality: config.quality }),
      }, csrfToken ?? "");
      setNotice(`Konfiguration „${config.name}“ gespeichert.`);
      load();
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  const remove = async (config: ThumbnailConfigRow) => {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(`/thumbnails/${config.id}`, { method: "DELETE" }, csrfToken ?? "");
      setNotice(`Konfiguration „${config.name}“ gelöscht.`);
      load();
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  const patchRow = (id: number, patch: Partial<ThumbnailConfigRow>) => {
    setConfigs((current) => current.map((row) => (row.id === id ? { ...row, ...patch } : row)));
  };

  return (
    <div className="thumbnails-tab">
      <h2>Thumbnail-Einstellungen</h2>
      {error && <p role="alert">{error}</p>}
      {notice && <p className="ok">{notice}</p>}
      <p className="hint">
        Modus „focus“ schneidet um den Fokuspunkt des Bildes zu (im Asset-Tab unter „Bild bearbeiten“ setzen),
        „fit“ skaliert einhaltend, „stretch“ verzerrt auf die Zielgröße.
      </p>
      <table>
        <thead>
          <tr>
            <th>Name</th>
            <th>Breite</th>
            <th>Höhe</th>
            <th>Modus</th>
            <th>Format</th>
            <th>Qualität</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {configs.map((config) => (
            <tr key={config.id}>
              <td>{config.name}</td>
              <td>
                <input
                  type="number"
                  value={config.width}
                  style={{ width: "5rem" }}
                  onChange={(event) => patchRow(config.id, { width: Number(event.target.value) })}
                />
              </td>
              <td>
                <input
                  type="number"
                  value={config.height}
                  style={{ width: "5rem" }}
                  onChange={(event) => patchRow(config.id, { height: Number(event.target.value) })}
                />
              </td>
              <td>
                <select value={config.mode} onChange={(event) => patchRow(config.id, { mode: event.target.value })}>
                  <option value="focus">focus</option>
                  <option value="fit">fit</option>
                  <option value="stretch">stretch</option>
                </select>
              </td>
              <td>
                <select value={config.format} onChange={(event) => patchRow(config.id, { format: event.target.value })}>
                  <option value="jpeg">jpeg</option>
                  <option value="png">png</option>
                </select>
              </td>
              <td>
                <input
                  type="number"
                  value={config.quality}
                  style={{ width: "4rem" }}
                  onChange={(event) => patchRow(config.id, { quality: Number(event.target.value) })}
                />
              </td>
              <td>
                <button type="button" disabled={busy} onClick={() => void update(config)}>
                  Speichern
                </button>
                <button type="button" disabled={busy} onClick={() => void remove(config)}>
                  Löschen
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      <h3>Neue Konfiguration</h3>
      <div className="user-form">
        <label>
          Name
          <input value={draft.name} onChange={(event) => setDraft({ ...draft, name: event.target.value })} />
        </label>
        <div className="actions">
          <button type="button" disabled={busy || !draft.name} onClick={() => void create()}>
            Anlegen
          </button>
        </div>
      </div>
    </div>
  );
}
