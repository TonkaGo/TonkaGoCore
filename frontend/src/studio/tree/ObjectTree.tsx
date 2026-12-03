// Object tree in the content sidebar: search box, folders and objects
// with lazy children, a right-click context menu (rename, lock, delete,
// create child) and refresh on tree changes. Classes live in the
// Verwaltungsbereich.
import { useCallback, useEffect, useState } from "react";

import * as api from "../../api/endpoints";
import type { ObjectNode } from "../../api/types";
import { useAuthStore } from "../auth/authStore";
import { SidebarSection, TreeContextMenu, notifyTreeChanged, useTreeRefresh, type MenuItem } from "./SidebarSection";
import { useTabsStore } from "../workspace/tabsStore";

interface TreeNodeProps {
  node: ObjectNode;
  depth: number;
  onReload: () => void;
}

function TreeNode({ node, depth, onReload }: TreeNodeProps) {
  const [children, setChildren] = useState<ObjectNode[] | null>(null);
  const [expanded, setExpanded] = useState(false);
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const [dragOver, setDragOver] = useState(false);
  const openTab = useTabsStore((state) => state.openTab);
  const csrfToken = useAuthStore((state) => state.csrfToken);

  const toggle = () => {
    if (!expanded && children === null) {
      void api.listChildren(node.id).then(setChildren);
    }
    setExpanded(!expanded);
  };

  const reload = useCallback(() => {
    if (expanded) {
      void api.listChildren(node.id).then(setChildren);
    }
    onReload();
  }, [expanded, node.id, onReload]);

  useEffect(reload, [reload]);

  const rename = async () => {
    const newKey = window.prompt("Neuer Schlüssel", node.key);
    if (!newKey || newKey === node.key) {
      return;
    }
    try {
      await fetch(`/admin/api/v1/objects/${node.id}/rename`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken ?? "" },
        credentials: "include",
        body: JSON.stringify({ key: newKey }),
      }).then(async (response) => {
        if (!response.ok) {
          const body = await response.json().catch(() => ({}));
          throw new Error(body.error?.message ?? "Umbenennen fehlgeschlagen");
        }
      });
      notifyTreeChanged();
    } catch (err) {
      window.alert(err instanceof Error ? err.message : "Umbenennen fehlgeschlagen");
    }
  };

  const toggleLock = async () => {
    await fetch(`/admin/api/v1/objects/${node.id}/lock`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken ?? "" },
      credentials: "include",
      body: JSON.stringify({ locked: !node.locked }),
    });
    notifyTreeChanged();
  };

  const remove = async () => {
    if (!window.confirm(`„${node.path}“ löschen?`)) {
      return;
    }
    await fetch(`/admin/api/v1/objects/${node.id}`, {
      method: "DELETE",
      headers: { "X-CSRF-Token": csrfToken ?? "" },
      credentials: "include",
    }).then(async (response) => {
      if (!response.ok) {
        const body = await response.json().catch(() => ({}));
        window.alert(body.error?.message ?? "Löschen fehlgeschlagen");
        return;
      }
      notifyTreeChanged();
    });
  };

  const createChild = () => {
    openTab({
      kind: "object",
      title: node.type === "folder" ? `Neu in ${node.path}` : node.path,
      ref: 0,
    });
  };

  const items: MenuItem[] = [];
  if (node.type === "folder") {
    items.push({ label: "Neues Element hier anlegen", action: createChild });
  }
  items.push(
    { label: "Umbenennen", action: () => void rename() },
    { label: node.locked ? "Sperre aufheben" : "Sperren (Schreibschutz)", action: () => void toggleLock() },
    { label: "Löschen", action: () => void remove(), danger: true },
  );

  const drop = async (sourceId: number) => {
    if (sourceId === node.id) {
      return;
    }
    try {
      await fetch(`/admin/api/v1/objects/${sourceId}/move`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken ?? "" },
        credentials: "include",
        body: JSON.stringify({ parent_id: node.id }),
      }).then(async (response) => {
        if (!response.ok) {
          const body = await response.json().catch(() => ({}));
          window.alert(body.error?.message ?? "Verschieben fehlgeschlagen");
          return;
        }
        notifyTreeChanged();
      });
    } catch (err) {
      window.alert(err instanceof Error ? err.message : "Verschieben fehlgeschlagen");
    }
  };

  return (
    <li
      style={{ marginLeft: depth * 12 }}
      onDragOver={(event) => {
        if (node.type === "folder") {
          event.preventDefault();
          setDragOver(true);
        }
      }}
      onDragLeave={() => setDragOver(false)}
      onDrop={(event) => {
        if (node.type === "folder") {
          event.preventDefault();
          setDragOver(false);
          const sourceId = Number(event.dataTransfer.getData("text/patina-object"));
          if (sourceId) {
            void drop(sourceId);
          }
        }
      }}
    >
      <div className={`tree-row ${dragOver ? "tree-drag-over" : ""}`}>
        {node.type === "folder" && (
          <button type="button" className="tree-toggle" onClick={toggle} aria-expanded={expanded}>
            {expanded ? "▾" : "▸"}
          </button>
        )}
        <button
          type="button"
          draggable={!node.locked}
          onDragStart={(event) => {
            event.dataTransfer.setData("text/patina-object", String(node.id));
            event.dataTransfer.effectAllowed = "move";
          }}
          className={`tree-label ${node.locked ? "tree-locked" : ""}`}
          onClick={() => openTab({ kind: "object", title: node.path, ref: node.id })}
          onContextMenu={(event) => {
            event.preventDefault();
            setMenu({ x: event.clientX, y: event.clientY });
          }}
        >
          {node.type === "folder" ? "📁" : "📄"} {node.key}
          {node.published && <span className="tree-published">●</span>}
          {node.locked && <span className="tree-lock-icon" title="Gesperrt">🔒</span>}
        </button>
      </div>
      {expanded && children !== null && (
        <ul>
          {children.map((child) => (
            <TreeNode key={child.id} node={child} depth={depth + 1} onReload={onReload} />
          ))}
        </ul>
      )}
      {menu && <TreeContextMenu x={menu.x} y={menu.y} items={items} onClose={() => setMenu(null)} />}
    </li>
  );
}

export function ObjectTree() {
  const [roots, setRoots] = useState<ObjectNode[]>([]);
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<api.SearchResult | null>(null);
  const openTab = useTabsStore((state) => state.openTab);
  const csrfToken = useAuthStore((state) => state.csrfToken);

  const load = useCallback(() => {
    void api.listRoots().then(setRoots);
  }, []);

  useEffect(load, [load]);
  useTreeRefresh(load);

  useEffect(() => {
    if (query.trim() === "") {
      setResults(null);
      return;
    }
    const timer = window.setTimeout(() => {
      void api
        .search(query.trim())
        .then(setResults)
        .catch(() => setResults(null));
    }, 250);
    return () => window.clearTimeout(timer);
  }, [query]);

  const addRootFolder = async () => {
    const key = window.prompt("Schlüssel des Ordners");
    if (!key) {
      return;
    }
    await fetch("/admin/api/v1/objects", {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken ?? "" },
      credentials: "include",
      body: JSON.stringify({ kind: "folder", key }),
    }).then(async (response) => {
      if (!response.ok) {
        const body = await response.json().catch(() => ({}));
        window.alert(body.error?.message ?? "Anlegen fehlgeschlagen");
        return;
      }
      notifyTreeChanged();
    });
  };

  return (
    <div className="tree">
      <input
        type="search"
        className="tree-search"
        placeholder="Suchen …"
        value={query}
        onChange={(event) => setQuery(event.target.value)}
      />
      {results ? (
        <>
          <h2>Objekte</h2>
          <ul>
            {results.objects.map((object) => (
              <li key={object.id}>
                <button
                  type="button"
                  className="tree-label"
                  onClick={() => openTab({ kind: "object", title: object.path, ref: object.id })}
                >
                  {object.type === "folder" ? "📁" : "📄"} {object.path}
                  {object.published && <span className="tree-published">●</span>}
                </button>
              </li>
            ))}
            {results.objects.length === 0 && <li className="tree-empty">Keine Treffer</li>}
          </ul>
        </>
      ) : (
        <SidebarSection
          title="Objektbaum"
          actions={
            <button type="button" className="sidebar-action-inline" onClick={() => void addRootFolder()}>
              +
            </button>
          }
        >
          <ul>
            {roots.map((node) => (
              <TreeNode key={node.id} node={node} depth={0} onReload={load} />
            ))}
            {roots.length === 0 && <li className="tree-empty">Baum ist leer</li>}
          </ul>
        </SidebarSection>
      )}
    </div>
  );
}
