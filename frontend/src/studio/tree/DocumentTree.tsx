// Document tree in the content sidebar: pages/snippets with lazy
// children, drag & drop moving, right-click context menu (Anlegen:
// Seite/Snippet/Link/Ordner, rename, lock, delete, Zur Startseite
// umwandeln) and refresh on tree changes.
import { useCallback, useEffect, useState } from "react";

import { useAuthStore } from "../auth/authStore";
import {
  createDocument,
  deleteDocument,
  listDocumentChildren,
  listRootDocuments,
  listSites,
  lockDocument,
  reorderDocuments,
  renameDocument,
  type Document,
} from "../../api/documents";
import { SidebarSection, TreeContextMenu, notifyTreeChanged, useTreeRefresh, useSectionDirty, type MenuItem } from "./SidebarSection";
import { useOpenTab } from "../workspace/tabRoutes";
import { uiAlert, uiConfirm, uiPrompt } from "../ui/dialogs";
import { Icon } from "../ui/Icon";

interface DocNodeProps {
  document: Document;
  depth: number;
  homeIDs: Set<number>;
  onReload: () => void;
}

// Drop position of a document drag on one row: the top band inserts
// before the target, the bottom band after it, the middle band moves
// the source into the target (not for links — they hold no children).
type DropPos = "before" | "after" | "into";

// docIcon maps the document type to its Material icon name; home pages
// (site roots) carry the home icon so they are recognizable in the tree.
function docIcon(type: string, home: boolean): string {
  if (home) {
    return "home";
  }
  switch (type) {
    case "folder":
      return "folder";
    case "snippet":
      return "extension";
    case "link":
      return "link";
    default:
      return "description";
  }
}

function DocNode({ document, depth, homeIDs, onReload }: DocNodeProps) {
  const [children, setChildren] = useState<Document[] | null>(null);
  const [expanded, setExpanded] = useState(false);
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const [siteModal, setSiteModal] = useState(false);
  const [createKind, setCreateKind] = useState<string | null>(null);
  const [dropPos, setDropPos] = useState<DropPos | null>(null);
  const openTab = useOpenTab();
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

  // Tree changes (create/move/publish) refresh the open children too,
  // not only the root list the DocumentTree reloads.
  useTreeRefresh(() => {
    if (expanded) {
      void listDocumentChildren(document.id).then(setChildren);
    }
  });

  const rename = async () => {
    const newKey = await uiPrompt("Neuer Schlüssel", document.key, { title: "Umbenennen" });
    if (!newKey || newKey === document.key) {
      return;
    }
    try {
      await renameDocument(csrfToken ?? "", document.id, newKey);
      notifyTreeChanged();
    } catch (err) {
      void uiAlert(err instanceof Error ? err.message : "Umbenennen fehlgeschlagen", { title: "Umbenennen fehlgeschlagen" });
    }
  };

  const toggleLock = async () => {
    await lockDocument(csrfToken ?? "", document.id, !document.locked);
    notifyTreeChanged();
  };

  const remove = async () => {
    if (!(await uiConfirm(`„${document.path}“ löschen?`, { title: "Löschen", confirmLabel: "Löschen", danger: true }))) {
      return;
    }
    try {
      await deleteDocument(csrfToken ?? "", document.id);
      notifyTreeChanged();
    } catch (err) {
      void uiAlert(err instanceof Error ? err.message : "Löschen fehlgeschlagen", { title: "Löschen fehlgeschlagen" });
    }
  };

  // moveTo sends the move call for one document below a new parent.
  const moveTo = async (sourceID: number, parentID: number | null) => {
    const response = await fetch(`/admin/api/v1/documents/${sourceID}/move`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken ?? "" },
      credentials: "include",
      body: JSON.stringify({ parent_id: parentID }),
    });
    const body = await response.json().catch(() => ({}));
    if (!response.ok) {
      throw new Error(body.error?.message ?? "Verschieben fehlgeschlagen");
    }
  };

  const moveInto = async (sourceID: number) => {
    try {
      await moveTo(sourceID, document.id);
      notifyTreeChanged();
    } catch (err) {
      void uiAlert(err instanceof Error ? err.message : "Verschieben fehlgeschlagen", { title: "Verschieben fehlgeschlagen" });
    }
  };

  // reorderAround drops a dragged document before or after this node:
  // cross-parent moves run first, then the full sibling order of the
  // target parent is written in one call.
  const reorderAround = async (sourceID: number, position: "before" | "after") => {
    if (sourceID === document.id) {
      return;
    }
    try {
      const parentId = document.parent_id ?? null;
      const listSiblings = () => (parentId === null ? listRootDocuments() : listDocumentChildren(parentId));
      let siblings = await listSiblings();
      if (!siblings.some((sibling) => sibling.id === sourceID)) {
        await moveTo(sourceID, parentId);
        siblings = await listSiblings();
      }
      const order = siblings.map((sibling) => sibling.id).filter((id) => id !== sourceID);
      let index = order.indexOf(document.id);
      if (index === -1) {
        return;
      }
      if (position === "after") {
        index += 1;
      }
      order.splice(index, 0, sourceID);
      await reorderDocuments(csrfToken ?? "", parentId, order);
      notifyTreeChanged();
    } catch (err) {
      void uiAlert(err instanceof Error ? err.message : "Sortieren fehlgeschlagen", { title: "Sortieren fehlgeschlagen" });
    }
  };

  const items: MenuItem[] = [];
  // Links can't hold children (backend refuses moves under them).
  if (document.type !== "link") {
    items.push({
      label: "Anlegen",
      children: (["page", "snippet", "link", "folder"] as const).map((kind) => ({
        label: kind === "page" ? "Seite" : kind === "snippet" ? "Snippet" : kind === "link" ? "Link" : "Ordner",
        action: () => setCreateKind(kind),
      })),
    });
  }
  items.push(
    { label: "Zur Startseite umwandeln", action: () => setSiteModal(true) },
    { label: "Umbenennen", action: () => void rename() },
    { label: document.locked ? "Sperre aufheben" : "Sperren (Schreibschutz)", action: () => void toggleLock() },
    { label: "Löschen", action: () => void remove(), danger: true },
  );

  // onRowDragOver tracks the drop band (before/after/into) of a
  // document drag for the visual feedback and the drop action.
  const onRowDragOver = (event: React.DragEvent<HTMLLIElement>) => {
    if (!event.dataTransfer.types.includes("text/tonkago-document")) {
      return;
    }
    event.preventDefault();
    // The deepest hovered row wins: nested rows must not also update
    // their parent's band.
    event.stopPropagation();
    const rect = event.currentTarget.getBoundingClientRect();
    const ratio = (event.clientY - rect.top) / Math.max(rect.height, 1);
    if (document.type === "link") {
      setDropPos(ratio < 0.5 ? "before" : "after");
    } else if (ratio < 0.35) {
      setDropPos("before");
    } else if (ratio > 0.65) {
      setDropPos("after");
    } else {
      setDropPos("into");
    }
  };

  return (
    <li
      style={{ marginLeft: depth * 12 }}
      className={dropPos ? `tree-drop-${dropPos}` : ""}
      onDragOver={onRowDragOver}
      onDragLeave={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget as Node)) {
          setDropPos(null);
        }
      }}
      onDrop={(event) => {
        event.preventDefault();
        // One action per drop: nested rows must not bubble up to the
        // parent row (that caused double moves and conflicts).
        event.stopPropagation();
        const position = dropPos;
        setDropPos(null);
        const sourceID = Number(event.dataTransfer.getData("text/tonkago-document"));
        if (!sourceID) {
          return;
        }
        if (position === "before" || position === "after") {
          void reorderAround(sourceID, position);
        } else {
          void moveInto(sourceID);
        }
      }}
    >
      <div className={`tree-row ${dropPos === "into" ? "tree-drag-over" : ""}`}>
        {document.type !== "link" && (document.child_count ?? 0) > 0 && (
          <button type="button" className="tree-toggle" onClick={toggle} aria-expanded={expanded}>
            {expanded ? "▾" : "▸"}
          </button>
        )}
        <button
          type="button"
          draggable={!document.locked}
          onDragStart={(event) => {
            event.dataTransfer.setData("text/tonkago-document", String(document.id));
            event.dataTransfer.effectAllowed = "move";
          }}
          className={`tree-label ${document.locked ? "tree-locked" : ""}`}
          title={document.path || document.key}
          onClick={() => openTab({ kind: "document", title: document.path, ref: document.id })}
          onContextMenu={(event) => {
            event.preventDefault();
            setMenu({ x: event.clientX, y: event.clientY });
          }}
        >
          <Icon name={docIcon(document.type, homeIDs.has(document.id))} /> {document.key}
          {document.published && <span className="tree-published">●</span>}
          {document.locked && <span className="tree-lock-icon" title="Gesperrt"><Icon name="lock" /></span>}
        </button>
      </div>
      {expanded && children !== null && (
        <ul>
          {children.map((child) => (
            <DocNode key={child.id} document={child} depth={depth + 1} homeIDs={homeIDs} onReload={onReload} />
          ))}
        </ul>
      )}
      {menu && <TreeContextMenu x={menu.x} y={menu.y} items={items} onClose={() => setMenu(null)} />}
      {siteModal && <SiteRootModal document={document} onClose={() => setSiteModal(false)} />}
      {createKind && (
        <CreateDocumentModal
          parentID={document.id}
          siteID={document.site_id}
          initialKind={createKind}
          onClose={() => setCreateKind(null)}
        />
      )}
    </li>
  );
}

// SiteRootModal is the "Zur Startseite umwandeln" dialog: the document
// becomes the root of a site with domains and a 404 page.
function SiteRootModal({ document, onClose }: { document: Document; onClose: () => void }) {
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const [sites, setSites] = useState<{ id: number; key: string; name: string; domains?: string[]; root_document_id?: number | null }[]>([]);
  const [siteID, setSiteID] = useState<number | null>(null);
  const [domains, setDomains] = useState("");
  const [pages, setPages] = useState<Document[]>([]);
  const [errorDocumentID, setErrorDocumentID] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    void fetch("/admin/api/v1/documents/sites", { credentials: "include" })
      .then((response) => response.json())
      .then((rows) => setSites(rows))
      .catch(() => setSites([]));
    void listRootDocuments()
      .then((roots) => setPages(roots))
      .catch(() => setPages([]));
  }, []);

  const save = async () => {
    const target = siteID ?? sites[0]?.id;
    if (!target) {
      setError("Keine Site vorhanden.");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const domainList = domains
        .split("\n")
        .map((line) => line.trim())
        .filter(Boolean);
      const response = await fetch(`/admin/api/v1/sites/${target}`, {
        method: "PUT",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken ?? "" },
        credentials: "include",
        body: JSON.stringify({
          root_document_id: document.id,
          domains: domainList,
          error_document_id: errorDocumentID,
        }),
      });
      const body = await response.json().catch(() => ({}));
      if (!response.ok) {
        throw new Error(body.error?.message ?? "Speichern fehlgeschlagen");
      }
      notifyTreeChanged();
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Speichern fehlgeschlagen");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal" role="dialog" aria-modal="true" aria-label="Zur Startseite umwandeln" onClick={(event) => event.stopPropagation()}>
        <h3>„{document.key}“ zur Startseite umwandeln</h3>
        <label className="field">
          <span>Site</span>
          <select
            value={siteID ?? sites[0]?.id ?? 0}
            onChange={(event) => setSiteID(Number(event.target.value))}
          >
            {sites.map((site) => (
              <option key={site.id} value={site.id}>
                {site.name} ({site.key})
              </option>
            ))}
          </select>
        </label>
        <label className="field">
          <span>Domains (eine pro Zeile, mehrfach möglich)</span>
          <textarea
            rows={3}
            value={domains}
            onChange={(event) => setDomains(event.target.value)}
            placeholder={"www.example.com\nexample.com"}
          />
        </label>
        <label className="field">
          <span>404-Seite dieser Site</span>
          <select
            value={errorDocumentID ?? 0}
            onChange={(event) => setErrorDocumentID(Number(event.target.value) || null)}
          >
            <option value={0}>— keine —</option>
            {pages
              .filter((page) => page.type === "page" && page.id !== document.id)
              .map((page) => (
                <option key={page.id} value={page.id}>
                  {page.path}
                </option>
              ))}
          </select>
        </label>
        {error && <p role="alert">{error}</p>}
        <div className="modal-actions">
          <button type="button" onClick={onClose}>Abbrechen</button>
          <button type="button" className="primary" disabled={busy} onClick={() => void save()}>
            Startseite festlegen
          </button>
        </div>
      </div>
    </div>
  );
}

// CreateDocumentModal is the "Anlegen" flow of the document tree: type
// (Seite/Snippet/Link/Ordner), name and — for root nodes — the site.
function CreateDocumentModal({ parentID, siteID, initialKind, onClose }: { parentID: number | null; siteID: number; initialKind: string | null; onClose: () => void }) {
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const openTab = useOpenTab();
  const [sites, setSites] = useState<{ id: number; name: string; key: string }[]>([]);
  const [selectedSite, setSelectedSite] = useState(siteID || 1);
  const [kind, setKind] = useState(initialKind ?? "page");
  const [key, setKey] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (parentID === null) {
      void listSites()
        .then((rows) => {
          setSites(rows);
          if (rows.length > 0 && rows.some((row) => row.id === siteID)) {
            setSelectedSite(siteID);
          } else if (rows.length > 0) {
            setSelectedSite(rows[0].id);
          }
        })
        .catch(() => setSites([]));
    }
  }, [parentID, siteID]);

  const labels: Record<string, string> = {
    page: "Seite",
    snippet: "Snippet",
    link: "Link",
    folder: "Ordner",
  };

  const create = async () => {
    if (!key.trim()) {
      setError("Bitte einen Namen eingeben.");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      const created = await createDocument(csrfToken ?? "", {
        site_id: parentID === null ? selectedSite : siteID,
        parent_id: parentID,
        key: key.trim(),
        type: kind,
        language: "de",
      });
      notifyTreeChanged();
      openTab({ kind: "document", title: created.path || created.key, ref: created.id });
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Anlegen fehlgeschlagen");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal" role="dialog" aria-modal="true" aria-label="Dokument anlegen" onClick={(event) => event.stopPropagation()}>
        <h3>{labels[kind]} anlegen</h3>
        <label className="field">
          <span>Typ</span>
          <div className="class-groups">
            {(["page", "snippet", "link", "folder"] as const).map((option) => (
              <button
                key={option}
                type="button"
                className={`class-option ${kind === option ? "class-option-selected" : ""}`}
                onClick={() => setKind(option)}
              >
                <Icon name={docIcon(option, false)} /> {labels[option]}
              </button>
            ))}
          </div>
        </label>
        {parentID === null && sites.length > 0 && (
          <label className="field">
            <span>Site</span>
            <select value={selectedSite} onChange={(event) => setSelectedSite(Number(event.target.value))}>
              {sites.map((site) => (
                <option key={site.id} value={site.id}>
                  {site.name} ({site.key})
                </option>
              ))}
            </select>
          </label>
        )}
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
            placeholder="z. B. ueber-uns"
          />
        </label>
        {error && <p role="alert">{error}</p>}
        <div className="modal-actions">
          <button type="button" onClick={onClose}>Abbrechen</button>
          <button type="button" className="primary" disabled={busy || !key.trim()} onClick={() => void create()}>
            OK — anlegen und öffnen
          </button>
        </div>
      </div>
    </div>
  );
}

// MainNode is the virtual top node (ID 0) of the document tree
// ("Startseite", ReferenceCMS-style): it is not movable, accepts drops as
// "move to root level", offers Anlegen via right-click and opens the
// default site's home page on click.
function MainNode({ onReload }: { onReload: () => void }) {
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const [createRoot, setCreateRoot] = useState<string | null>(null);
  const [dragOver, setDragOver] = useState(false);
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const openTab = useOpenTab();
  const [sites, setSites] = useState<{ id: number; name: string; root_document_id: number | null }[]>([]);

  useEffect(() => {
    void listSites().then(setSites).catch(() => setSites([]));
  }, []);

  const openHome = () => {
    const site = sites.find((row) => row.id === 1) ?? sites[0];
    if (site?.root_document_id) {
      openTab({ kind: "document", title: "Startseite", ref: site.root_document_id });
    }
  };

  const moveToRoot = async (sourceID: number) => {
    try {
      const response = await fetch(`/admin/api/v1/documents/${sourceID}/move`, {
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
        const sourceID = Number(event.dataTransfer.getData("text/tonkago-document"));
        if (sourceID) {
          void moveToRoot(sourceID);
        }
      }}
    >
      <div className={`tree-row ${dragOver ? "tree-drag-over" : ""}`}>
        <span className="tree-toggle" aria-hidden>
          <Icon name="home" />
        </span>
        <button
          type="button"
          draggable={false}
          className="tree-label tree-main-label"
          onClick={openHome}
          onContextMenu={(event) => {
            event.preventDefault();
            setMenu({ x: event.clientX, y: event.clientY });
          }}
        >
          Startseite
        </button>
      </div>
      {menu && (
        <TreeContextMenu
          x={menu.x}
          y={menu.y}
          items={[
            {
              label: "Anlegen",
              children: (["page", "snippet", "link", "folder"] as const).map((kind) => ({
                label: kind === "page" ? "Seite" : kind === "snippet" ? "Snippet" : kind === "link" ? "Link" : "Ordner",
                action: () => setCreateRoot(kind),
              })),
            },
          ]}
          onClose={() => setMenu(null)}
        />
      )}
      {createRoot && (
        <CreateDocumentModal parentID={null} siteID={1} initialKind={createRoot} onClose={() => setCreateRoot(null)} />
      )}
    </li>
  );
}

export function DocumentTree() {
  const [roots, setRoots] = useState<Document[]>([]);
  const [homeIDs, setHomeIDs] = useState<Set<number>>(new Set());

  const load = useCallback(() => {
    void listRootDocuments().then(setRoots);
  }, []);

  useEffect(load, [load]);
  useTreeRefresh(load);

  // Site roots for the home icons: documents marked as Startseite of a
  // site carry the home icon.
  useEffect(() => {
    void listSites()
      .then((sites) => {
        const ids = new Set<number>();
        for (const site of sites) {
          if (site.root_document_id) {
            ids.add(site.root_document_id);
          }
        }
        setHomeIDs(ids);
      })
      .catch(() => setHomeIDs(new Set()));
  }, []);

  const pagesDirty = useSectionDirty(["document"]);

  return (
    <div className="tree">
      <SidebarSection title="Seiten" dirty={pagesDirty}>
        <ul>
          <MainNode onReload={load} />
          {roots.map((document) => (
            <DocNode key={document.id} document={document} depth={0} homeIDs={homeIDs} onReload={load} />
          ))}
          {roots.length === 0 && <li className="tree-empty">Keine Seiten</li>}
        </ul>
      </SidebarSection>
    </div>
  );
}
