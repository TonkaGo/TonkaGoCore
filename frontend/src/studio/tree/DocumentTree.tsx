// Document tree in the content sidebar: pages/snippets with lazy
// children, right-click context menu (rename, lock, delete) and refresh
// on tree changes.
import { useCallback, useEffect, useState } from "react";

import { useAuthStore } from "../auth/authStore";
import {
  deleteDocument,
  listDocumentChildren,
  listRootDocuments,
  lockDocument,
  renameDocument,
  type Document,
} from "../../api/documents";
import { SidebarSection, TreeContextMenu, notifyTreeChanged, useTreeRefresh, type MenuItem } from "./SidebarSection";
import { useTabsStore } from "../workspace/tabsStore";

interface DocNodeProps {
  document: Document;
  depth: number;
  onReload: () => void;
}

function DocNode({ document, depth, onReload }: DocNodeProps) {
  const [children, setChildren] = useState<Document[] | null>(null);
  const [expanded, setExpanded] = useState(false);
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const openTab = useTabsStore((state) => state.openTab);
  const csrfToken = useAuthStore((state) => state.csrfToken);

  const toggle = () => {
    if (!expanded && children === null) {
      void listDocumentChildren(document.id).then(setChildren);
    }
    setExpanded(!expanded);
  };

  const reload = useCallback(() => {
    if (expanded) {
      void listDocumentChildren(document.id).then(setChildren);
    }
    onReload();
  }, [expanded, document.id, onReload]);

  useEffect(reload, [reload]);

  const rename = async () => {
    const newKey = window.prompt("Neuer Schlüssel", document.key);
    if (!newKey || newKey === document.key) {
      return;
    }
    try {
      await renameDocument(csrfToken ?? "", document.id, newKey);
      notifyTreeChanged();
    } catch (err) {
      window.alert(err instanceof Error ? err.message : "Umbenennen fehlgeschlagen");
    }
  };

  const toggleLock = async () => {
    await lockDocument(csrfToken ?? "", document.id, !document.locked);
    notifyTreeChanged();
  };

  const remove = async () => {
    if (!window.confirm(`„${document.path}“ löschen?`)) {
      return;
    }
    try {
      await deleteDocument(csrfToken ?? "", document.id);
      notifyTreeChanged();
    } catch (err) {
      window.alert(err instanceof Error ? err.message : "Löschen fehlgeschlagen");
    }
  };

  const items: MenuItem[] = [];
  if (document.type === "folder") {
    items.push({
      label: "Neue Seite hier anlegen",
      action: () =>
        openTab({ kind: "document", title: `Neu in ${document.path}`, ref: 0 }),
    });
  }
  items.push(
    { label: "Umbenennen", action: () => void rename() },
    { label: document.locked ? "Sperre aufheben" : "Sperren (Schreibschutz)", action: () => void toggleLock() },
    { label: "Löschen", action: () => void remove(), danger: true },
  );

  return (
    <li style={{ marginLeft: depth * 12 }}>
      <div className="tree-row">
        {document.type === "folder" && (
          <button type="button" className="tree-toggle" onClick={toggle} aria-expanded={expanded}>
            {expanded ? "▾" : "▸"}
          </button>
        )}
        <button
          type="button"
          className={`tree-label ${document.locked ? "tree-locked" : ""}`}
          onClick={() => openTab({ kind: "document", title: document.path, ref: document.id })}
          onContextMenu={(event) => {
            event.preventDefault();
            setMenu({ x: event.clientX, y: event.clientY });
          }}
        >
          {document.type === "folder" ? "📁" : document.type === "snippet" ? "🧩" : "📄"} {document.key}
          {document.published && <span className="tree-published">●</span>}
          {document.locked && <span className="tree-lock-icon" title="Gesperrt">🔒</span>}
        </button>
      </div>
      {expanded && children !== null && (
        <ul>
          {children.map((child) => (
            <DocNode key={child.id} document={child} depth={depth + 1} onReload={onReload} />
          ))}
        </ul>
      )}
      {menu && <TreeContextMenu x={menu.x} y={menu.y} items={items} onClose={() => setMenu(null)} />}
    </li>
  );
}

export function DocumentTree() {
  const [roots, setRoots] = useState<Document[]>([]);
  const csrfToken = useAuthStore((state) => state.csrfToken);

  const load = useCallback(() => {
    void listRootDocuments().then(setRoots);
  }, []);

  useEffect(load, [load]);
  useTreeRefresh(load);

  const addRootPage = async () => {
    const key = window.prompt("Schlüssel der Seite (z. B. home)");
    if (!key) {
      return;
    }
    try {
      await (await import("../../api/documents")).createDocument(csrfToken ?? "", {
        site_id: 1,
        key,
        type: "page",
        language: "de",
      });
      notifyTreeChanged();
    } catch (err) {
      window.alert(err instanceof Error ? err.message : "Anlegen fehlgeschlagen");
    }
  };

  return (
    <div className="tree">
      <SidebarSection
        title="Seiten"
        actions={
          <button type="button" className="sidebar-action-inline" onClick={() => void addRootPage()}>
            +
          </button>
        }
      >
        <ul>
          {roots.map((document) => (
            <DocNode key={document.id} document={document} depth={0} onReload={load} />
          ))}
          {roots.length === 0 && <li className="tree-empty">Keine Seiten</li>}
        </ul>
      </SidebarSection>
    </div>
  );
}
