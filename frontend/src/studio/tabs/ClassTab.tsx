// Class tab of the Patina-Studio: create (ref 0) or edit a class
// definition as JSON with validation feedback from the API.
import { useEffect, useState } from "react";

import * as api from "../../api/endpoints";
import type { ClassDefinition } from "../../api/types";
import { useAuthStore } from "../auth/authStore";
import { useTabsStore } from "../workspace/tabsStore";
import { messageOf } from "./messages";

interface Props {
  classId: number; // 0 creates a new class
}

export function ClassTab({ classId }: Props) {
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const openTab = useTabsStore((state) => state.openTab);
  const activeKey = useTabsStore((state) => state.activeKey) ?? "";
  const setDirty = useTabsStore((state) => state.setDirty);

  const [name, setName] = useState("");
  const [definition, setDefinition] = useState<string>(
    JSON.stringify({ name: "", fields: [{ name: "title", type: "input", required: true }] }, null, 2),
  );
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (classId === 0) {
      return;
    }
    void api
      .listClasses()
      .then((classes) => {
        const found = classes.find((candidate) => candidate.id === classId);
        if (found) {
          setName(found.name);
          setDefinition(JSON.stringify(found.definition, null, 2));
        }
      })
      .catch((err) => setError(messageOf(err)));
  }, [classId]);

  const save = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const parsed = JSON.parse(definition) as ClassDefinition;
      if (classId === 0) {
        const created = await api.createClass(csrfToken ?? "", name, parsed);
        setNotice(`Klasse „${name}“ angelegt.`);
        setDirty(activeKey, false);
        openTab({ kind: "class", title: name, ref: created.id });
      } else {
        await api.updateClass(csrfToken ?? "", classId, parsed);
        setNotice("Definition gespeichert.");
        setDirty(activeKey, false);
      }
    } catch (err) {
      if (err instanceof SyntaxError) {
        setError("Definition ist kein gültiges JSON.");
      } else {
        setError(messageOf(err));
      }
    } finally {
      setBusy(false);
    }
  };

  const remove = async () => {
    if (classId === 0) {
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await api.deleteClass(csrfToken ?? "", classId);
      useTabsStore.getState().forceClose(activeKey);
    } catch (err) {
      setError(messageOf(err));
      setBusy(false);
    }
  };

  return (
    <div className="class-tab">
      <h2>{classId === 0 ? "Neue Klasse" : `Klasse: ${name}`}</h2>
      {error && <p role="alert">{error}</p>}
      {notice && <p className="ok">{notice}</p>}
      {classId === 0 && (
        <label>
          Name
          <input value={name} onChange={(event) => setName(event.target.value)} required />
        </label>
      )}
      <label>
        Definition (JSON)
        <textarea
          rows={16}
          value={definition}
          onChange={(event) => {
            setDefinition(event.target.value);
            setDirty(activeKey, true);
          }}
        />
      </label>
      <div className="actions">
        <button type="button" disabled={busy} onClick={() => void save()}>
          Speichern
        </button>
        {classId !== 0 && (
          <button type="button" disabled={busy} onClick={() => void remove()}>
            Löschen
          </button>
        )}
      </div>
    </div>
  );
}
