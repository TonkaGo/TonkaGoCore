// Sidebar of the Verwaltungsbereich: classes and languages with quick
// actions; entries open as tabs.
import { useEffect, useState } from "react";

import { listLanguages, type Language } from "../api/languages";
import * as api from "../api/endpoints";
import type { Class } from "../api/types";
import { useOpenTab } from "./workspace/tabRoutes";
import { Icon } from "./ui/Icon";

export function AdminTree() {
  const [classes, setClasses] = useState<Class[]>([]);
  const [languages, setLanguages] = useState<Language[]>([]);
  const openTab = useOpenTab();

  useEffect(() => {
    void api.listClasses().then(setClasses);
    void listLanguages().then(setLanguages);
  }, []);

  const sortedClasses = [...classes].sort((a, b) => a.name.localeCompare(b.name));

  return (
    <div className="tree admin-tree">
      <h2>Klassen</h2>
      <button
        type="button"
        className="sidebar-action"
        onClick={() => openTab({ kind: "class", title: "Neue Klasse", ref: 0 })}
      >
        + Neue Klasse
      </button>
      <ul>
        {sortedClasses.map((cls) => (
          <li key={cls.id}>
            <button type="button" className="tree-label" onClick={() => openTab({ kind: "class", title: cls.name, ref: cls.id })}>
              <Icon name="category" /> {cls.name}
            </button>
          </li>
        ))}
        {sortedClasses.length === 0 && <li className="tree-empty">Keine Klassen</li>}
      </ul>
      <h2>Sprachen</h2>
      <button
        type="button"
        className="sidebar-action"
        onClick={() => openTab({ kind: "language", title: "Neue Sprache", ref: "" })}
      >
        + Neue Sprache
      </button>
      <ul>
        {languages.map((language) => (
          <li key={language.code}>
            <button
              type="button"
              className="tree-label"
              onClick={() => openTab({ kind: "language", title: language.name, ref: language.code })}
            >
              <Icon name="public" /> {language.name} ({language.code})
              {language.is_default && <span className="tree-published">●</span>}
            </button>
          </li>
        ))}
      </ul>
      <h2>Benutzer</h2>
      <button
        type="button"
        className="sidebar-action"
        onClick={() => openTab({ kind: "users", title: "Benutzer", ref: 0 })}
      >
        Benutzerverwaltung öffnen
      </button>
      <h2>System</h2>
      <button
        type="button"
        className="sidebar-action"
        onClick={() => openTab({ kind: "settings", title: "Systemeinstellungen", ref: 0 })}
      >
        Systemeinstellungen
      </button>
      <button
        type="button"
        className="sidebar-action"
        onClick={() => openTab({ kind: "translations", title: "Übersetzungen", ref: 0 })}
      >
        Übersetzungen
      </button>
      <button
        type="button"
        className="sidebar-action"
        onClick={() => openTab({ kind: "thumbnails", title: "Thumbnails", ref: 0 })}
      >
        Thumbnails
      </button>
    </div>
  );
}
