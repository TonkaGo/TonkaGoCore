// Document tree in the content sidebar: pages/snippets with lazy
// children, drag & drop moving, right-click context menu (rename, lock,
// delete, Zur Startseite umwandeln) and refresh on tree changes.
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
import { useOpenTab } from "../workspace/tabRoutes";

interface DocNodeProps {
  document: Document;
  depth: number;
  onReload: () => void;
}

function DocNode({ document, depth, onReload }: DocNodeProps) {
  const [children, setChildren] = useState<Document[] | null>(null);
  const [expanded, setExpanded] = useState(false);
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const [siteModal, setSiteModal] = useState(false);
  const [dragOver, setDragOver] = useState(false);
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

  const moveInto = async (sourceID: number) => {
    if (sourceID === document.id) {
      return;
    }
    try {
      const response = await fetch(`/admin/api/v1/documents/${sourceID}/move`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken ?? "" },
        credentials: "include",
        body: JSON.stringify({ parent_id: document.id }),
      });
      const body = await response.json().catch(() => ({}));
      if (!response.ok) {
        throw new Error(body.error?.message ?? "Verschieben fehlgeschlagen");
      }
      notifyTreeChanged();
    } catch (err) {
      window.alert(err instanceof Error ? err.message : "Verschieben fehlgeschlagen");
    }
  };

  const items: MenuItem[] = [];
  items.push(
    { label: "Zur Startseite umwandeln", action: () => setSiteModal(true) },
    { label: "Umbenennen", action: () => void rename() },
    { label: document.locked ? "Sperre aufheben" : "Sperren (Schreibschutz)", action: () => void toggleLock() },
    { label: "Löschen", action: () => void remove(), danger: true },
  );

  return (
    <li
      style={{ marginLeft: depth * 12 }}
      onDragOver={(event) => {
        event.preventDefault();
        setDragOver(true);
      }}
      onDragLeave={() => setDragOver(false)}
      onDrop={(event) => {
        event.preventDefault();
        setDragOver(false);
        const sourceID = Number(event.dataTransfer.getData("text/patina-document"));
        if (sourceID) {
          void moveInto(sourceID);
        }
      }}
    >
      <div className={`tree-row ${dragOver ? "tree-drag-over" : ""}`}>
        {document.type === "folder" && (
          <button type="button" className="tree-toggle" onClick={toggle} aria-expanded={expanded}>
            {expanded ? "▾" : "▸"}
          </button>
        )}
        <button
          type="button"
          draggable={!document.locked}
          onDragStart={(event) => {
            event.dataTransfer.setData("text/patina-document", String(document.id));
            event.dataTransfer.effectAllowed = "move";
          }}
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
      {siteModal && <SiteRootModal document={document} onClose={() => setSiteModal(false)} />}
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
