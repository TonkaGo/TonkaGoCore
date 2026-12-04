// Translations tab of the Verwaltungsbereich: shared texts per key and
// language, with ReferenceCMS-style CSV/XLIFF export and import.
import { useEffect, useRef, useState } from "react";

import { apiFetch, apiJson, apiUrl } from "../../api/client";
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
  const fileInput = useRef<HTMLInputElement>(null);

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

  // exportFile downloads the file via fetch (session cookie) and
  // triggers the browser save dialog.
  const exportFile = async (format: "csv" | "xliff") => {
    setBusy(true);
    setError(null);
    try {
      const language = draft.language || "de";
      const response = await fetch(
        apiUrl(`/translations/export?format=${format}${format === "xliff" ? `&language=${language}` : ""}`),
        { credentials: "include" },
      );
      if (!response.ok) {
        throw new Error(`Export fehlgeschlagen (${response.status})`);
      }
      const blob = await response.blob();
      const disposition = response.headers.get("Content-Disposition") ?? "";
      const match = /filename="([^"]+)"/.exec(disposition);
      const link = document.createElement("a");
      link.href = URL.createObjectURL(blob);
      link.download = match?.[1] ?? `tonkago-translations.${format}`;
      link.click();
      URL.revokeObjectURL(link.href);
      setNotice("Export heruntergeladen.");
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  // importFile posts the selected file (multipart) and shows counts.
  const importFile = async (file: File) => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const form = new FormData();
      form.append("file", file);
      const response = await fetch(apiUrl("/translations/import"), {
        method: "POST",
        headers: { "X-CSRF-Token": csrfToken ?? "" },
        credentials: "include",
        body: form,
      });
      const body = (await response.json()) as { imported?: number; skipped?: number; error?: { message?: string } };
      if (!response.ok) {
        throw new Error(body.error?.message ?? "Import fehlgeschlagen");
      }
      setNotice(`Import: ${body.imported ?? 0} übernommen, ${body.skipped ?? 0} übersprungen.`);
      load();
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
      if (fileInput.current) {
        fileInput.current.value = "";
      }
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
      <div className="translations-io">
        <strong>Export / Import</strong>
        <div className="actions">
          <button type="button" disabled={busy} onClick={() => void exportFile("csv")}>
            CSV exportieren (alle Sprachen)
          </button>
          <button type="button" disabled={busy} onClick={() => void exportFile("xliff")}>
            XLIFF exportieren ({draft.language || "de"})
          </button>
          <label className="translations-import">
            <input
              ref={fileInput}
              type="file"
              accept=".csv,.xlf,.xliff,text/csv,application/x-xliff+xml"
              disabled={busy}
              onChange={(event) => {
                const file = event.target.files?.[0];
                if (file) {
                  void importFile(file);
                }
              }}
            />
            Datei importieren (CSV / XLIFF)
          </label>
        </div>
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
