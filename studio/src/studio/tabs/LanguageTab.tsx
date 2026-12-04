// Language tab of the Verwaltungsbereich: create (ref empty) or edit a
// configured language.
import { useEffect, useState } from "react";

import { deleteLanguage, updateLanguage, createLanguage, listLanguages, type Language } from "../../api/languages";
import { useAuthStore } from "../auth/authStore";
import { useOpenTab } from "../workspace/tabRoutes";
import { useTabsStore } from "../workspace/tabsStore";
import { messageOf } from "./messages";

interface Props {
  code: string; // empty string creates a new language
}

// Predefined language presets (ReferenceCMS-style locale codes); the codes
// are fixed, the display name is free.
const LANGUAGE_PRESETS = [
  { code: "de", label: "Deutsch (de)" },
  { code: "de_DE", label: "Deutsch Deutschland (de_DE)" },
  { code: "de_CH", label: "Deutsch Schweiz (de_CH)" },
  { code: "de_AT", label: "Deutsch Österreich (de_AT)" },
  { code: "fr", label: "Français (fr)" },
  { code: "fr_FR", label: "Français Frankreich (fr_FR)" },
  { code: "fr_CH", label: "Français Schweiz (fr_CH)" },
  { code: "en", label: "English (en)" },
  { code: "en_GB", label: "English United Kingdom (en_GB)" },
  { code: "en_US", label: "English United States (en_US)" },
  { code: "en_CH", label: "English Schweiz (en_CH)" },
  { code: "it", label: "Italiano (it)" },
  { code: "es", label: "Español (es)" },
  { code: "nl", label: "Nederlands (nl)" },
  { code: "pt", label: "Português (pt)" },
  { code: "pl", label: "Polski (pl)" },
  { code: "ru", label: "Русский (ru)" },
  { code: "zh", label: "中文 (zh)" },
  { code: "ja", label: "日本語 (ja)" },
];

export function LanguageTab({ code }: Props) {
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const openTab = useOpenTab();
  const activeKey = useTabsStore((state) => state.activeKey) ?? "";
  const setDirty = useTabsStore((state) => state.setDirty);
  const forceClose = useTabsStore((state) => state.forceClose);

  const isNew = code === "";
  const [target, setTarget] = useState(code);
  const [name, setName] = useState("");
  const [isDefault, setIsDefault] = useState(false);
  const [active, setActive] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (isNew) {
      return;
    }
    import("../../api/languages").then(({ listLanguages }) =>
      listLanguages()
        .then((languages) => {
          const found = languages.find((candidate) => candidate.code === code);
          if (found) {
            setName(found.name);
            setIsDefault(found.is_default);
            setActive(found.active);
          }
        })
        .catch((err) => setError(messageOf(err))),
    );
  }, [code, isNew]);

  const save = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      if (isNew) {
        const created = await createLanguage(csrfToken ?? "", {
          code: target,
          name,
          is_default: isDefault,
          active,
        });
        setNotice(`Sprache „${created.name}“ angelegt.`);
        setDirty(activeKey, false);
        openTab({ kind: "language", title: created.name, ref: created.code });
        forceClose(activeKey);
      } else {
        await updateLanguage(csrfToken ?? "", target, { name, is_default: isDefault, active });
        setNotice("Sprache gespeichert.");
        setDirty(activeKey, false);
      }
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  const remove = async () => {
    setBusy(true);
    setError(null);
    try {
      await deleteLanguage(csrfToken ?? "", target);
      setDirty(activeKey, false);
      forceClose(activeKey);
    } catch (err) {
      setError(messageOf(err));
      setBusy(false);
    }
  };

  return (
    <div className="language-tab">
      <h2>{isNew ? "Neue Sprache" : `Sprache: ${target}`}</h2>
      {error && <p role="alert">{error}</p>}
      {notice && <p className="ok">{notice}</p>}
      {isNew && (
        <label>
          Sprache wählen
          <select value={target} onChange={(event) => setTarget(event.target.value)}>
            <option value="">– bitte wählen –</option>
            {LANGUAGE_PRESETS.map((preset) => (
              <option key={preset.code} value={preset.code}>
                {preset.label}
              </option>
            ))}
          </select>
        </label>
      )}
      <label>
        Name
        <input value={name} onChange={(event) => setName(event.target.value)} required />
      </label>
      <label className="checkbox">
        <input type="checkbox" checked={isDefault} onChange={(event) => setIsDefault(event.target.checked)} />
        Standardsprache
      </label>
      <label className="checkbox">
        <input type="checkbox" checked={active} onChange={(event) => setActive(event.target.checked)} />
        Aktiv
      </label>
      <div className="actions">
        <button type="button" disabled={busy} onClick={() => void save()}>
          Speichern
        </button>
        {!isNew && !isDefault && (
          <button type="button" disabled={busy} onClick={() => void remove()}>
            Löschen
          </button>
        )}
      </div>
      {isDefault && <p className="hint">Die Standardsprache kann nicht gelöscht werden.</p>}
      <LanguageListOverview current={target} />
    </div>
  );
}

function LanguageListOverview({ current }: { current: string }) {
  const [languages, setLanguages] = useState<Language[]>([]);
  const openTab = useOpenTab();

  useEffect(() => {
    void listLanguages().then(setLanguages);
  }, [current]);

  return (
    <>
      <h3>Alle Sprachen</h3>
      <table>
        <thead>
          <tr>
            <th>Code</th>
            <th>Name</th>
            <th>Standard</th>
            <th>Aktiv</th>
          </tr>
        </thead>
        <tbody>
          {languages.map((language) => (
            <tr key={language.code} className={language.code === current ? "row-active" : ""}>
              <td>
                <button
                  type="button"
                  className="tree-label"
                  onClick={() => openTab({ kind: "language", title: language.name, ref: language.code })}
                >
                  {language.code}
                </button>
              </td>
              <td>{language.name}</td>
              <td>{language.is_default ? "✓" : ""}</td>
              <td>{language.active ? "✓" : ""}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}
