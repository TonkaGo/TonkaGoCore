// Asset tree in the assets sidebar: folders and files with lazy
// children, drag & drop upload with a progress modal, right-click
// context menu (rename, lock, delete) and refresh on tree changes.
import { useCallback, useEffect, useState } from "react";

import { useAuthStore } from "../auth/authStore";
import {
  createAssetFolder,
  listRootAssets,
  listAssetChildren,
  uploadAsset,
  deleteAsset,
  type Asset,
} from "../../api/assets";
import { SidebarSection, TreeContextMenu, notifyTreeChanged, useTreeRefresh, useSectionDirty, type MenuItem } from "./SidebarSection";
import { useOpenTab } from "../workspace/tabRoutes";
import { uiAlert, uiConfirm, uiPrompt } from "../ui/dialogs";
import { Icon } from "../ui/Icon";

interface AssetNodeProps {
  asset: Asset;
  depth: number;
  onReload: () => void;
}

function AssetNode({ asset, depth, onReload }: AssetNodeProps) {
  const [children, setChildren] = useState<Asset[] | null>(null);
  const [expanded, setExpanded] = useState(false);
  const [dragOver, setDragOver] = useState(false);
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const openTab = useOpenTab();
  const csrfToken = useAuthStore((state) => state.csrfToken);

  const toggle = () => {
    if (!expanded && children === null) {
      void listAssetChildren(asset.id).then(setChildren);
    }
    setExpanded(!expanded);
  };

  const reload = useCallback(() => {
    if (expanded) {
      void listAssetChildren(asset.id).then(setChildren);
    }
    onReload();
  }, [expanded, asset.id, onReload]);

  useEffect(reload, [reload]);

  const uploadFiles = async (files: FileList | File[] | null) => {
    if (!files) {
      return;
    }
    const list = Array.from(files);
    window.dispatchEvent(
      new CustomEvent("tonkago:upload-start", { detail: { files: list.map((file) => file.name) } }),
    );
    for (let index = 0; index < list.length; index++) {
      const file = list[index];
      try {
        await uploadAsset(csrfToken ?? "", asset.id, file);
        window.dispatchEvent(
          new CustomEvent("tonkago:upload-progress", {
            detail: { file: file.name, index, total: list.length, status: "done" },
          }),
        );
      } catch (err) {
        window.dispatchEvent(
          new CustomEvent("tonkago:upload-progress", {
            detail: { file: file.name, index, total: list.length, status: "error", message: String(err) },
          }),
        );
      }
    }
    window.dispatchEvent(new CustomEvent("tonkago:upload-finished"));
    reload();
  };

  const rename = async () => {
    const newFilename = await uiPrompt("Neuer Name", asset.filename, { title: "Umbenennen" });
    if (!newFilename || newFilename === asset.filename) {
      return;
    }
    const response = await fetch(`/admin/api/v1/assets/${asset.id}/rename`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken ?? "" },
      credentials: "include",
      body: JSON.stringify({ filename: newFilename }),
    });
    if (!response.ok) {
      const body = await response.json().catch(() => ({}));
      void uiAlert(body.error?.message ?? "Umbenennen fehlgeschlagen", { title: "Umbenennen fehlgeschlagen" });
      return;
    }
    notifyTreeChanged();
  };

  const toggleLock = async () => {
    await fetch(`/admin/api/v1/assets/${asset.id}/lock`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken ?? "" },
      credentials: "include",
      body: JSON.stringify({ locked: !asset.locked }),
    });
    notifyTreeChanged();
  };

  const remove = async () => {
    if (!(await uiConfirm(`„${asset.path}“ löschen?`, { title: "Löschen", confirmLabel: "Löschen", danger: true }))) {
      return;
    }
    try {
      await deleteAsset(csrfToken ?? "", asset.id);
      notifyTreeChanged();
    } catch (err) {
      void uiAlert(err instanceof Error ? err.message : "Löschen fehlgeschlagen", { title: "Löschen fehlgeschlagen" });
    }
  };

  const addFolder = async () => {
    const filename = await uiPrompt("Ordnername", "", { title: "Neuer Ordner" });
    if (!filename) {
      return;
    }
    await createAssetFolder(csrfToken ?? "", filename, asset.id);
    notifyTreeChanged();
  };

  const items: MenuItem[] = [];
  if (asset.type === "folder") {
    items.push(
      { label: "Neuer Ordner", action: () => void addFolder() },
      { label: "Dateien hochladen", action: () => window.dispatchEvent(new CustomEvent("tonkago:upload-start", { detail: { files: [] } })) },
    );
  }
  items.push(
    { label: "Umbenennen", action: () => void rename() },
    { label: asset.locked ? "Sperre aufheben" : "Sperren (Schreibschutz)", action: () => void toggleLock() },
    { label: "Löschen", action: () => void remove(), danger: true },
  );

  const dropMove = async (sourceId: number) => {
    if (sourceId === asset.id) {
      return;
    }
    try {
      const { moveAsset } = await import("../../api/assets");
      await moveAsset(csrfToken ?? "", sourceId, asset.type === "folder" ? asset.id : null);
      notifyTreeChanged();
    } catch (err) {
      void uiAlert(err instanceof Error ? err.message : "Verschieben fehlgeschlagen", { title: "Verschieben fehlgeschlagen" });
    }
  };

  return (
    <li
      style={{ marginLeft: depth * 12 }}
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
        const objectSource = Number(event.dataTransfer.getData("text/tonkago-asset"));
        if (objectSource) {
          void dropMove(objectSource);
          return;
        }
        void uploadFiles(event.dataTransfer.files);
      }}
    >
      <div className={`tree-row ${dragOver ? "tree-drag-over" : ""}`}>
        {asset.type === "folder" && (
          <button type="button" className="tree-toggle" onClick={toggle} aria-expanded={expanded}>
            {expanded ? "▾" : "▸"}
          </button>
        )}
        <button
          type="button"
          draggable={!asset.locked}
          onDragStart={(event) => {
            event.dataTransfer.setData("text/tonkago-asset", String(asset.id));
            event.dataTransfer.setData("text/tonkago-asset-mime", asset.mime_type ?? "");
            event.dataTransfer.effectAllowed = "move";
          }}
          className={`tree-label ${asset.locked ? "tree-locked" : ""}`}
          title={asset.path || asset.filename}
          onClick={() => openTab({ kind: "asset", title: asset.path, ref: asset.id })}
          onContextMenu={(event) => {
            event.preventDefault();
            setMenu({ x: event.clientX, y: event.clientY });
          }}
        >
          <Icon name={asset.type === "folder" ? "folder" : "image"} /> {asset.filename}
          {asset.locked && <span className="tree-lock-icon" title="Gesperrt"><Icon name="lock" /></span>}
        </button>
      </div>
      {expanded && (
        <>
          {children !== null && (
            <ul>
              {children.map((child) => (
                <AssetNode key={child.id} asset={child} depth={depth + 1} onReload={onReload} />
              ))}
            </ul>
          )}
        </>
      )}
      {menu && <TreeContextMenu x={menu.x} y={menu.y} items={items} onClose={() => setMenu(null)} />}
    </li>
  );
}

export function AssetTree() {
  const [roots, setRoots] = useState<Asset[]>([]);
  const [dragOver, setDragOver] = useState(false);
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const assetsDirty = useSectionDirty(["asset"]);

  const load = useCallback(() => {
    void listRootAssets().then(setRoots);
  }, []);

  useEffect(load, [load]);
  useTreeRefresh(load);

  const uploadFiles = async (files: FileList | File[] | null) => {
    if (!files) {
      return;
    }
    const list = Array.from(files);
    if (list.length === 0) {
      return;
    }
    window.dispatchEvent(
      new CustomEvent("tonkago:upload-start", { detail: { files: list.map((file) => file.name) } }),
    );
    for (let index = 0; index < list.length; index++) {
      const file = list[index];
      try {
        await uploadAsset(csrfToken ?? "", null, file);
        window.dispatchEvent(
          new CustomEvent("tonkago:upload-progress", {
            detail: { file: file.name, index, total: list.length, status: "done" },
          }),
        );
      } catch (err) {
        window.dispatchEvent(
          new CustomEvent("tonkago:upload-progress", {
            detail: { file: file.name, index, total: list.length, status: "error", message: String(err) },
          }),
        );
      }
    }
    window.dispatchEvent(new CustomEvent("tonkago:upload-finished"));
    load();
  };

  return (
    <div
      className="tree"
      onDragOver={(event) => {
        event.preventDefault();
        setDragOver(true);
      }}
      onDragLeave={() => setDragOver(false)}
      onDrop={(event) => {
        event.preventDefault();
        setDragOver(false);
        const files = event.dataTransfer.files;
        if (files && files.length > 0) {
          void uploadFiles(files);
        }
      }}
    >
      <SidebarSection title="Assets" dirty={assetsDirty}>
        <div className={`tree-dropzone ${dragOver ? "tree-drag-over" : ""}`}>
          <p className="hint">Dateien hierher ziehen</p>
        </div>
        <ul>
          <AssetMainNode onReload={load} onUpload={uploadFiles} />
          {roots.map((asset) => (
            <AssetNode key={asset.id} asset={asset} depth={0} onReload={load} />
          ))}
          {roots.length === 0 && <li className="tree-empty">Keine Assets</li>}
        </ul>
      </SidebarSection>
    </div>
  );
}

// AssetMainNode is the virtual top node (ID 0) of the asset tree: it is
// not movable, accepts file uploads and folder drops (→ root level),
// offers "Neuer Ordner"/upload via right-click and opens the asset
// grid on click.
function AssetMainNode({ onReload, onUpload }: { onReload: () => void; onUpload: (files: FileList | File[] | null) => Promise<void> }) {
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const [dragOver, setDragOver] = useState(false);
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const openTab = useOpenTab();

  const addRootFolder = async () => {
    const filename = await uiPrompt("Ordnername", "", { title: "Neuer Ordner" });
    if (!filename) {
      return;
    }
    await createAssetFolder(csrfToken ?? "", filename, null);
    notifyTreeChanged();
  };

  const moveToRoot = async (sourceID: number) => {
    try {
      const { moveAsset } = await import("../../api/assets");
      await moveAsset(csrfToken ?? "", sourceID, null);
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
        const sourceID = Number(event.dataTransfer.getData("text/tonkago-asset"));
        if (sourceID) {
          void moveToRoot(sourceID);
          return;
        }
        void onUpload(event.dataTransfer.files);
      }}
    >
      <div className={`tree-row ${dragOver ? "tree-drag-over" : ""}`}>
        <span className="tree-toggle" aria-hidden>
          <Icon name="inventory_2" />
        </span>
        <button
          type="button"
          draggable={false}
          className="tree-label tree-main-label"
          onClick={() => openTab({ kind: "asset-grid", title: "Assets", ref: 0 })}
          onContextMenu={(event) => {
            event.preventDefault();
            setMenu({ x: event.clientX, y: event.clientY });
          }}
        >
          Assets
        </button>
      </div>
      {menu && (
        <TreeContextMenu
          x={menu.x}
          y={menu.y}
          items={[
            { label: "Neuer Ordner", action: () => void addRootFolder() },
            { label: "Dateien hochladen", action: () => window.dispatchEvent(new CustomEvent("tonkago:upload-start", { detail: { files: [] } })) },
            { label: "Asset-Übersicht öffnen", action: () => openTab({ kind: "asset-grid", title: "Assets", ref: 0 }) },
          ]}
          onClose={() => setMenu(null)}
        />
      )}
    </li>
  );
}
