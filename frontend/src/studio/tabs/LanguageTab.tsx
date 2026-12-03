// Language tab of the Verwaltungsbereich: create (ref empty) or edit a
// configured language.
import { useEffect, useState } from "react";

import { deleteLanguage, updateLanguage, createLanguage, listLanguages, type Language } from "../../api/languages";
import { useAuthStore } from "../auth/authStore";
import { useTabsStore } from "../workspace/tabsStore";
import { messageOf } from "./messages";

interface Props {
  code: string; // empty string creates a new language
}

export function LanguageTab({ code }: Props) {
  const csrfToken = useAuthStore((state) => state.csrfToken);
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
        useTabsStore.getState().openTab({ kind: "language", title: created.name, ref: created.code });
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
          Code (z. B. en)
          <input value={target} onChange={(event) => setTarget(event.target.value)} required />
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
                  onClick={() => useTabsStore.getState().openTab({ kind: "language", title: language.name, ref: language.code })}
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
