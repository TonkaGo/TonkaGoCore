// Object tree in the content sidebar: search box, folders and objects
// with lazy children, a right-click context menu (rename, lock, delete,
// create child) and refresh on tree changes. Classes live in the
// Verwaltungsbereich.
import { useCallback, useEffect, useState } from "react";

import * as api from "../../api/endpoints";
import type { Class, ObjectNode } from "../../api/types";
import { useAuthStore } from "../auth/authStore";
import { SidebarSection, TreeContextMenu, notifyTreeChanged, useTreeRefresh, useSectionDirty, type MenuItem } from "./SidebarSection";
import { CreateObjectModal } from "./CreateObjectModal";
import { useSidebarSearch } from "./sidebarSearch";
import { uiAlert, uiConfirm, uiPrompt } from "../ui/dialogs";
import { Icon } from "../ui/Icon";
import { useOpenTab } from "../workspace/tabRoutes";

interface TreeNodeProps {
  node: ObjectNode;
  depth: number;
  classes: Class[];
  onReload: () => void;
}

function TreeNode({ node, depth, classes, onReload }: TreeNodeProps) {
  const [children, setChildren] = useState<ObjectNode[] | null>(null);
  const [expanded, setExpanded] = useState(false);
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const [createAt, setCreateAt] = useState<number | null | "root">(null);
  const [dragOver, setDragOver] = useState(false);
  const openTab = useOpenTab();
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
    const newKey = await uiPrompt("Neuer Schlüssel", node.key, { title: "Umbenennen" });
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
      void uiAlert(err instanceof Error ? err.message : "Umbenennen fehlgeschlagen", { title: "Umbenennen fehlgeschlagen" });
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
    if (!(await uiConfirm(`„${node.path}“ löschen?`, { title: "Löschen", confirmLabel: "Löschen", danger: true }))) {
      return;
    }
    await fetch(`/admin/api/v1/objects/${node.id}`, {
      method: "DELETE",
      headers: { "X-CSRF-Token": csrfToken ?? "" },
      credentials: "include",
    }).then(async (response) => {
      if (!response.ok) {
        const body = await response.json().catch(() => ({}));
        void uiAlert(body.error?.message ?? "Löschen fehlgeschlagen", { title: "Löschen fehlgeschlagen" });
        return;
      }
      notifyTreeChanged();
    });
  };

  // classMenuItems builds the hover submenu: classes grouped by
  // group_name (titles above), sorted; picking one opens the create
  // modal at the target spot (child of a folder, sibling of an object).
  const classMenuItems = (): MenuItem[] => {
    const groups = new Map<string, Class[]>();
    for (const classRow of classes) {
      const group = classRow.group_name || "Ohne Gruppe";
      if (!groups.has(group)) {
        groups.set(group, []);
      }
      groups.get(group)!.push(classRow);
    }
    const rows: MenuItem[] = [];
    for (const [group, classRows] of [...groups.entries()].sort((a, b) => a[0].localeCompare(b[0]))) {
      rows.push({ label: group, heading: true });
      for (const classRow of classRows.sort((a, b) => a.name.localeCompare(b.name))) {
        rows.push({
          label: classRow.name,
          action: () => setCreateAt(node.type === "folder" ? node.id : node.parent_id ?? null),
        });
      }
    }
    if (rows.length === 0) {
      rows.push({ label: "Keine Klassen definiert", heading: true });
    }
    return rows;
  };

  const items: MenuItem[] = [];
  items.push({ label: "Objekt anlegen", children: classMenuItems() });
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
          void uiAlert(body.error?.message ?? "Verschieben fehlgeschlagen", { title: "Verschieben fehlgeschlagen" });
          return;
        }
        notifyTreeChanged();
      });
    } catch (err) {
      void uiAlert(err instanceof Error ? err.message : "Verschieben fehlgeschlagen", { title: "Verschieben fehlgeschlagen" });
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
          const sourceId = Number(event.dataTransfer.getData("text/tonkago-object"));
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
            event.dataTransfer.setData("text/tonkago-object", String(node.id));
            event.dataTransfer.effectAllowed = "move";
          }}
          className={`tree-label ${node.locked ? "tree-locked" : ""}`}
          title={node.path || node.key}
          onClick={() => openTab({ kind: "object", title: node.path, ref: node.id })}
          onContextMenu={(event) => {
            event.preventDefault();
            setMenu({ x: event.clientX, y: event.clientY });
          }}
        >
          <Icon name={node.type === "folder" ? "folder" : "description"} /> {node.key}
          {node.published && <span className="tree-published">●</span>}
          {node.locked && <span className="tree-lock-icon" title="Gesperrt"><Icon name="lock" /></span>}
        </button>
      </div>
      {expanded && children !== null && (
        <ul>
          {children.map((child) => (
            <TreeNode key={child.id} node={child} depth={depth + 1} classes={classes} onReload={onReload} />
          ))}
        </ul>
      )}
      {menu && <TreeContextMenu x={menu.x} y={menu.y} items={items} onClose={() => setMenu(null)} />}
      {createAt !== null && (
        <CreateObjectModal parentID={createAt === "root" ? null : createAt} onClose={() => setCreateAt(null)} />
      )}
    </li>
  );
}

export function ObjectTree() {
  const [roots, setRoots] = useState<ObjectNode[]>([]);
  const query = useSidebarSearch((state) => state.query);
  const objectsDirty = useSectionDirty(["object"]);
  const [results, setResults] = useState<api.SearchResult | null>(null);
  const [classes, setClasses] = useState<Class[]>([]);
  const [createAt, setCreateAt] = useState<number | null | "root">(null);
  const openTab = useOpenTab();

  const load = useCallback(() => {
    void api.listRoots().then(setRoots);
  }, []);

  useEffect(load, [load]);
  useTreeRefresh(load);

  // Classes for the "Objekt anlegen" submenu.
  useEffect(() => {
    void api.listClasses().then(setClasses).catch(() => setClasses([]));
  }, []);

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

  return (
    <div className="tree">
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
                  <Icon name={object.type === "folder" ? "folder" : "description"} /> {object.path}
                  {object.published && <span className="tree-published">●</span>}
                </button>
              </li>
            ))}
            {results.objects.length === 0 && <li className="tree-empty">Keine Treffer</li>}
          </ul>
        </>
      ) : (
        <SidebarSection title="Objektbaum" dirty={objectsDirty}>
          <ul>
            <ObjectMainNode classes={classes} onReload={load} />
            {roots.map((node) => (
              <TreeNode key={node.id} node={node} depth={0} classes={classes} onReload={load} />
            ))}
            {roots.length === 0 && <li className="tree-empty">Baum ist leer</li>}
          </ul>
        </SidebarSection>
      )}
      {createAt !== null && (
        <CreateObjectModal parentID={createAt === "root" ? null : createAt} onClose={() => setCreateAt(null)} />
      )}
    </div>
  );
}

// ObjectMainNode is the virtual top node (ID 0) of the object tree: it
// is not movable, accepts drops as "move to root level", offers the
// grouped "Objekt anlegen" menu via right-click and opens the object
// grid on click.
function ObjectMainNode({ classes, onReload }: { classes: Class[]; onReload: () => void }) {
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const [createAt, setCreateAt] = useState<number | null | "root">(null);
  const [dragOver, setDragOver] = useState(false);
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const openTab = useOpenTab();

  // classMenuItems mirrors the grouped submenu of the tree nodes.
  const classMenuItems = (): MenuItem[] => {
    const groups = new Map<string, Class[]>();
    for (const classRow of classes) {
      const group = classRow.group_name || "Ohne Gruppe";
      if (!groups.has(group)) {
        groups.set(group, []);
      }
      groups.get(group)!.push(classRow);
    }
    const rows: MenuItem[] = [];
    for (const [group, classRows] of [...groups.entries()].sort((a, b) => a[0].localeCompare(b[0]))) {
      rows.push({ label: group, heading: true });
      for (const classRow of classRows.sort((a, b) => a.name.localeCompare(b.name))) {
        rows.push({ label: classRow.name, action: () => setCreateAt("root") });
      }
    }
    if (rows.length === 0) {
      rows.push({ label: "Keine Klassen definiert", heading: true });
    }
    return rows;
  };

  const moveToRoot = async (sourceID: number) => {
    try {
      const response = await fetch(`/admin/api/v1/objects/${sourceID}/move`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken ?? "" },
        credentials: "include",
        body: JSON.stringify({ parent_id: null }),
      });
      const body = await response.json().catch(() => ({}));
      if (!response.ok) {
        throw new Error(body.error?.message ?? "Verschieben fehlgeschlagen");
      }
      notifyTreeChanged();
      onReload();
    } catch (err) {
      void uiAlert(err instanceof Error ? err.message : "Verschieben fehlgeschlagen", { title: "Verschieben fehlgeschlagen" });
    }
  };

  return (
    <li
      className="tree-main-node"
      onDragOver={(event) => {
        event.preventDefault();
        event.stopPropagation();
        setDragOver(true);
      }}
      onDragLeave={() => setDragOver(false)}
      onDrop={(event) => {
        event.preventDefault();
        event.stopPropagation();
        setDragOver(false);
        const sourceID = Number(event.dataTransfer.getData("text/tonkago-object"));
        if (sourceID) {
          void moveToRoot(sourceID);
        }
      }}
    >
      <div className={`tree-row ${dragOver ? "tree-drag-over" : ""}`}>
        <span className="tree-toggle" aria-hidden>
          <Icon name="category" />
        </span>
        <button
          type="button"
          draggable={false}
          className="tree-label tree-main-label"
          onClick={() => openTab({ kind: "object-grid", title: "Objekte", ref: 0 })}
          onContextMenu={(event) => {
            event.preventDefault();
            setMenu({ x: event.clientX, y: event.clientY });
          }}
        >
          Objekte
        </button>
      </div>
      {menu && (
        <TreeContextMenu
          x={menu.x}
          y={menu.y}
          items={[
            { label: "Objekt anlegen", children: classMenuItems() },
            { label: "Objekt-Übersicht öffnen", action: () => openTab({ kind: "object-grid", title: "Objekte", ref: 0 }) },
          ]}
          onClose={() => setMenu(null)}
        />
      )}
      {createAt !== null && (
        <CreateObjectModal parentID={createAt === "root" ? null : createAt} onClose={() => setCreateAt(null)} />
      )}
    </li>
  );
}
