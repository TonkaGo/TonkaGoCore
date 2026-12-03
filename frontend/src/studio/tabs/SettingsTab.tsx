// System settings tab of the Verwaltungsbereich: the whitelisted catalog
// rendered as inputs.
import { useEffect, useState } from "react";

import { apiFetch, apiJson } from "../../api/client";
import { useAuthStore } from "../auth/authStore";
import { messageOf } from "./messages";

interface SettingEntry {
  key: string;
  label: string;
  kind: string;
  value: unknown;
}

export function SettingsTab() {
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const [entries, setEntries] = useState<SettingEntry[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    void apiJson<SettingEntry[]>("/settings")
      .then(setEntries)
      .catch((err) => setError(messageOf(err)));
  }, []);

  const patch = (key: string, value: unknown) => {
    setEntries((current) => current.map((entry) => (entry.key === key ? { ...entry, value } : entry)));
  };

  const save = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      for (const entry of entries) {
        await apiFetch(`/settings/${entry.key}`, {
          method: "PUT",
          body: JSON.stringify({ value: entry.value }),
        }, csrfToken ?? "");
      }
      setNotice("Einstellungen gespeichert.");
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="settings-tab">
      <h2>Systemeinstellungen</h2>
      {error && <p role="alert">{error}</p>}
      {notice && <p className="ok">{notice}</p>}
      {entries.map((entry) => (
        <label key={entry.key}>
          {entry.label} <span className="hint">({entry.key})</span>
          <input
            value={String(entry.value ?? "")}
            onChange={(event) => patch(entry.key, event.target.value)}
          />
        </label>
      ))}
      <div className="actions">
        <button type="button" disabled={busy} onClick={() => void save()}>
          Speichern
        </button>
      </div>
    </div>
  );
}
