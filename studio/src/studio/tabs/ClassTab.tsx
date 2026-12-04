// Class tab of the TonkaGo-Studio: a form-based field editor. Fields can
// be added, removed, reordered and edited (name, type from the registry,
// required, localized, options, allowed classes) without touching JSON.
// Changes that would drop object data ask for confirmation first.
import { useEffect, useState } from "react";

import * as api from "../../api/endpoints";
import type { ClassField } from "../../api/types";
import type { FieldType } from "../../api/endpoints";
import { useAuthStore } from "../auth/authStore";
import { useTabsStore } from "../workspace/tabsStore";
import { messageOf } from "./messages";
import { useOpenTab } from "../workspace/tabRoutes";

interface Props {
  classId: number; // 0 creates a new class
}

interface EditableField {
  name: string;
  type: string;
  required: boolean;
  localized: boolean;
  options: string;
  allowed_classes: string;
}

interface DataLossChange {
  kind: string;
  old_name: string;
  reason: string;
}

export function ClassTab({ classId }: Props) {
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const openTab = useOpenTab();
  const activeKey = useTabsStore((state) => state.activeKey) ?? "";
  const setDirty = useTabsStore((state) => state.setDirty);

  const [name, setName] = useState("");
  const [group, setGroup] = useState("");
  const [fields, setFields] = useState<EditableField[]>([
    { name: "title", type: "input", required: true, localized: true, options: "", allowed_classes: "" },
  ]);
  const [fieldTypes, setFieldTypes] = useState<FieldType[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [dataLoss, setDataLoss] = useState<DataLossChange[] | null>(null);

  useEffect(() => {
    void api
      .listFieldTypes()
      .then(setFieldTypes)
      .catch((err) => setError(messageOf(err)));
  }, []);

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
          setFields(found.definition.fields.map(toEditable));
        }
      })
      .catch((err) => setError(messageOf(err)));
  }, [classId]);

  const patchField = (index: number, patch: Partial<EditableField>) => {
    setFields((current) => current.map((field, position) => (position === index ? { ...field, ...patch } : field)));
    setDirty(activeKey, true);
  };

  const moveField = (index: number, direction: -1 | 1) => {
    setFields((current) => {
      const next = [...current];
      const target = index + direction;
      if (target < 0 || target >= next.length) {
        return current;
      }
      [next[index], next[target]] = [next[target], next[index]];
      return next;
    });
    setDirty(activeKey, true);
  };

  const removeField = (index: number) => {
    setFields((current) => current.filter((_, position) => position !== index));
    setDirty(activeKey, true);
  };

  const addField = () => {
    setFields((current) => [
      ...current,
      { name: `feld_${current.length + 1}`, type: "input", required: false, localized: false, options: "", allowed_classes: "" },
    ]);
    setDirty(activeKey, true);
  };

  const buildDefinition = () => ({
    name: classId === 0 ? name : undefined,
    fields: fields.map((field) => {
      const definition: ClassField = {
        name: field.name.trim(),
        type: field.type,
      };
      if (field.required) definition.required = true;
      if (field.localized) definition.localized = true;
      const options = splitList(field.options);
      if (options.length > 0) definition.options = options;
      const allowedClasses = splitList(field.allowed_classes);
      if (allowedClasses.length > 0) definition.allowed_classes = allowedClasses;
      return definition;
    }),
  });

  const save = async (confirmDataLoss = false) => {
    setBusy(true);
    setError(null);
    setNotice(null);
    setDataLoss(null);
    try {
      const definition = buildDefinition();
      if (classId === 0) {
        const created = await api.createClass(csrfToken ?? "", name, group, definition);
        setNotice(`Klasse „${name}“ angelegt.`);
        setDirty(activeKey, false);
        openTab({ kind: "class", title: name, ref: created.id });
        return;
      }
      const result = await api.updateClassWithConfirmation(csrfToken ?? "", classId, definition, confirmDataLoss);
      if (Array.isArray(result)) {
        setDataLoss(result);
        return;
      }
      setNotice("Klasse gespeichert.");
      setDirty(activeKey, false);
    } catch (err) {
      setError(messageOf(err));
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
      forceCloseCurrent();
    } catch (err) {
      setError(messageOf(err));
      setBusy(false);
    }
  };

  const forceCloseCurrent = () => useTabsStore.getState().forceClose(activeKey);

  return (
    <div className="class-tab">
      <h2>{classId === 0 ? "Neue Klasse" : `Klasse: ${name}`}</h2>
      {error && <p role="alert">{error}</p>}
      {notice && <p className="ok">{notice}</p>}
      {classId === 0 && (
        <>
          <label>
            Name
            <input value={name} onChange={(event) => setName(event.target.value)} required />
          </label>
          <label>
            Gruppe (optional, zum Gruppieren im Verwaltungsbereich)
            <input value={group} onChange={(event) => setGroup(event.target.value)} />
          </label>
        </>
      )}
      <div className="field-editor">
        <div className="field-editor-head">
          <span>Feldname</span>
          <span>Typ</span>
          <span>Pflicht</span>
          <span>Lokalisiert</span>
          <span>Optionen / Klassen</span>
          <span></span>
        </div>
        {fields.map((field, index) => (
          <div className="field-editor-row" key={index}>
            <input
              value={field.name}
              onChange={(event) => patchField(index, { name: event.target.value })}
              aria-label={`Feldname ${index + 1}`}
            />
            <select value={field.type} onChange={(event) => patchField(index, { type: event.target.value })}>
              {fieldTypes.map((type) => (
                <option key={type.name} value={type.name}>
                  {type.name}
                </option>
              ))}
            </select>
            <input
              type="checkbox"
              checked={field.required}
              onChange={(event) => patchField(index, { required: event.target.checked })}
              aria-label={`Pflichtfeld ${index + 1}`}
            />
            <input
              type="checkbox"
              checked={field.localized}
              onChange={(event) => patchField(index, { localized: event.target.checked })}
              aria-label={`Lokalisiert ${index + 1}`}
            />
            <input
              className="field-editor-list"
              value={field.type === "relation" || field.type === "relations" ? field.allowed_classes : field.options}
              placeholder={field.type === "relation" || field.type === "relations" ? "Klassen (Komma)" : "Optionen (Komma)"}
              onChange={(event) =>
                field.type === "relation" || field.type === "relations"
                  ? patchField(index, { allowed_classes: event.target.value })
                  : patchField(index, { options: event.target.value })
              }
            />
            <span className="field-editor-actions">
              <button type="button" onClick={() => moveField(index, -1)} aria-label="nach oben">
                ↑
              </button>
              <button type="button" onClick={() => moveField(index, 1)} aria-label="nach unten">
                ↓
              </button>
              <button type="button" onClick={() => removeField(index)} aria-label="Feld entfernen">
                ×
              </button>
            </span>
          </div>
        ))}
        <button type="button" className="field-editor-add" onClick={addField}>
          + Feld
        </button>
      </div>
      {dataLoss && (
        <div className="data-loss" role="alert">
          <p>Diese Änderung löscht gespeicherte Objektdaten:</p>
          <ul>
            {dataLoss.map((change, index) => (
              <li key={index}>
                <strong>{change.old_name}</strong> ({change.kind === "removed" ? "entfernt" : "Typ geändert"}):{" "}
                {change.reason}
              </li>
            ))}
          </ul>
          <div className="actions">
            <button type="button" disabled={busy} onClick={() => void save(true)}>
              Trotzdem speichern (Daten löschen)
            </button>
            <button type="button" disabled={busy} onClick={() => setDataLoss(null)}>
              Abbrechen
            </button>
          </div>
        </div>
      )}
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

function toEditable(field: ClassField): EditableField {
  return {
    name: field.name,
    type: field.type,
    required: field.required ?? false,
    localized: field.localized ?? false,
    options: (field.options ?? []).join(", "),
    allowed_classes: (field.allowed_classes ?? []).join(", "),
  };
}

function splitList(raw: string): string[] {
  return raw
    .split(",")
    .map((part) => part.trim())
    .filter(Boolean);
}
