// Translations tab of the Verwaltungsbereich: shared texts per key and
// language.
import { useEffect, useState } from "react";

import { apiFetch, apiJson } from "../../api/client";
import { listLanguages, type Language } from "../../api/languages";
import { useAuthStore } from "../auth/authStore";
import { messageOf } from "./messages";

interface TranslationRow {
  key: string;
  language: string;
  text: string;
}

interface Draft {
  key: string;
  language: string;
  text: string;
}

export function TranslationsTab() {
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const [translations, setTranslations] = useState<TranslationRow[]>([]);
  const [languages, setLanguages] = useState<Language[]>([]);
  const [draft, setDraft] = useState<Draft>({ key: "", language: "de", text: "" });
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const load = () => {
    void apiJson<TranslationRow[]>("/translations")
      .then(setTranslations)
      .catch((err) => setError(messageOf(err)));
  };

  useEffect(() => {
    load();
    void listLanguages().then(setLanguages);
  }, []);

  const upsert = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch("/translations", { method: "POST", body: JSON.stringify(draft) }, csrfToken ?? "");
      setNotice("Übersetzung gespeichert.");
      setDraft({ key: "", language: draft.language, text: "" });
      load();
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  const remove = async (key: string) => {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(`/translations/${key}`, { method: "DELETE" }, csrfToken ?? "");
      setNotice(`Übersetzung „${key}“ gelöscht.`);
      load();
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="translations-tab">
      <h2>Übersetzungen</h2>
      {error && <p role="alert">{error}</p>}
      {notice && <p className="ok">{notice}</p>}
      <div className="user-form">
        <label>
          Schlüssel (z. B. footer.imprint)
          <input value={draft.key} onChange={(event) => setDraft({ ...draft, key: event.target.value })} />
        </label>
        <label>
          Sprache
          <select value={draft.language} onChange={(event) => setDraft({ ...draft, language: event.target.value })}>
            {languages.map((language) => (
              <option key={language.code} value={language.code}>
                {language.name} ({language.code})
              </option>
            ))}
          </select>
        </label>
        <label>
          Text
          <input value={draft.text} onChange={(event) => setDraft({ ...draft, text: event.target.value })} />
        </label>
        <button type="button" disabled={busy} onClick={() => void upsert()}>
          Speichern
        </button>
      </div>
      <table>
        <thead>
          <tr>
            <th>Schlüssel</th>
            <th>Sprache</th>
            <th>Text</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {translations.map((row) => (
            <tr key={`${row.key}:${row.language}`}>
              <td>{row.key}</td>
              <td>{row.language}</td>
              <td>{row.text}</td>
              <td>
                <button type="button" onClick={() => void remove(row.key)}>
                  Löschen
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
