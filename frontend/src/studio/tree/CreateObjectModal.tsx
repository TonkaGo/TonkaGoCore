// Create-object flow for the object tree: a modal that names the new
// object and creates it below a parent, opening it right away so it can
// be filled in.
import { useEffect, useState } from "react";

import * as api from "../../api/endpoints";
import type { Class } from "../../api/types";
import { useAuthStore } from "../auth/authStore";
import { notifyTreeChanged } from "./SidebarSection";
import { useOpenTab } from "../workspace/tabRoutes";
import { Icon } from "../ui/Icon";

interface Props {
  parentID: number | null;
  onClose: () => void;
}

// CreateObjectModal lists the classes grouped by group_name and creates
// the object at the chosen spot.
export function CreateObjectModal({ parentID, onClose }: Props) {
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const openTab = useOpenTab();
  const [classes, setClasses] = useState<Class[]>([]);
  const [selected, setSelected] = useState<Class | null>(null);
  const [folderMode, setFolderMode] = useState(false);
  const [key, setKey] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    void api.listClasses().then((rows) => {
      const sorted = [...rows].sort((a, b) => {
        const groupA = a.group_name ?? "";
        const groupB = b.group_name ?? "";
        if (groupA !== groupB) {
          return groupA.localeCompare(groupB);
        }
        return a.name.localeCompare(b.name);
      });
      setClasses(sorted);
      if (sorted.length > 0) {
        setSelected(sorted[0]);
      }
    }).catch(() => setClasses([]));
  }, []);

  // Grouped view: group titles above their classes.
  const groups = new Map<string, Class[]>();
  for (const classRow of classes) {
    const group = classRow.group_name || "Ohne Gruppe";
    if (!groups.has(group)) {
      groups.set(group, []);
    }
    groups.get(group)!.push(classRow);
  }

  const create = async () => {
    if (!key.trim() || (!selected && !folderMode)) {
      setError("Bitte Typ und Namen wählen.");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const response = await fetch("/admin/api/v1/objects", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken ?? "" },
        credentials: "include",
        body: JSON.stringify(
          folderMode
            ? { kind: "folder", key: key.trim(), parent_id: parentID }
            : { kind: "object", key: key.trim(), class: selected!.key || selected!.name, parent_id: parentID },
        ),
      });
      const body = await response.json().catch(() => ({}));
      if (!response.ok) {
        throw new Error(body.error?.message ?? "Anlegen fehlgeschlagen");
      }
      notifyTreeChanged();
      openTab({ kind: "object", title: body.path || key.trim(), ref: body.id });
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Anlegen fehlgeschlagen");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal" role="dialog" aria-modal="true" aria-label="Objekt anlegen" onClick={(event) => event.stopPropagation()}>
        <h3>Objekt anlegen</h3>
        <label className="field">
          <span>Objekttyp</span>
          <div className="class-groups">
            <button
              type="button"
              className={`class-option ${folderMode ? "class-option-selected" : ""}`}
              onClick={() => setFolderMode(true)}
            >
              <Icon name="folder" /> Ordner
            </button>
            {[...groups.entries()].map(([group, rows]) => (
              <div key={group} className="class-group">
                <div className="class-group-title">{group}</div>
                {rows.map((classRow) => (
                  <button
                    key={classRow.id}
                    type="button"
                    className={`class-option ${!folderMode && selected?.id === classRow.id ? "class-option-selected" : ""}`}
                    onClick={() => {
                      setFolderMode(false);
                      setSelected(classRow);
                    }}
                  >
                    {classRow.name}
                  </button>
                ))}
              </div>
            ))}
          </div>
        </label>
        <label className="field">
          <span>Name (Schlüssel)</span>
          <input
            autoFocus
            value={key}
            onChange={(event) => setKey(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter") {
                void create();
              }
            }}
            placeholder="z. B. homepage-banner"
          />
        </label>
        {error && <p role="alert">{error}</p>}
        <div className="modal-actions">
          <button type="button" onClick={onClose}>Abbrechen</button>
          <button type="button" className="primary" disabled={busy || (!selected && !folderMode)} onClick={() => void create()}>
            OK — anlegen und öffnen
          </button>
        </div>
      </div>
    </div>
  );
}
