// Asset tree in the content sidebar: folders and files, upload button
// and lazy children like the object tree.
import { useEffect, useRef, useState } from "react";

import { useAuthStore } from "../auth/authStore";
import {
  createAssetFolder,
  listRootAssets,
  listAssetChildren,
  uploadAsset,
  type Asset,
} from "../../api/assets";
import { useTabsStore } from "../workspace/tabsStore";

interface AssetNodeProps {
  asset: Asset;
  depth: number;
  onUploaded: () => void;
}

function AssetNode({ asset, depth, onUploaded }: AssetNodeProps) {
  const [children, setChildren] = useState<Asset[] | null>(null);
  const [expanded, setExpanded] = useState(false);
  const openTab = useTabsStore((state) => state.openTab);
  const fileInput = useRef<HTMLInputElement>(null);
  const csrfToken = useAuthStore((state) => state.csrfToken);

  const toggle = () => {
    if (!expanded && children === null) {
      void listAssetChildren(asset.id).then(setChildren);
    }
    setExpanded(!expanded);
  };

  const upload = async (files: FileList | null) => {
    if (!files || files.length === 0) {
      return;
    }
    for (const file of Array.from(files)) {
      await uploadAsset(csrfToken ?? "", asset.id, file);
    }
    onUploaded();
    setChildren(await listAssetChildren(asset.id));
  };

  const addFolder = async () => {
    const filename = window.prompt("Ordnername");
    if (!filename) {
      return;
    }
    await createAssetFolder(csrfToken ?? "", filename, asset.id);
    onUploaded();
    setChildren(await listAssetChildren(asset.id));
  };

  return (
    <li style={{ marginLeft: depth * 12 }}>
      <div className="tree-row">
        <button type="button" className="tree-toggle" onClick={toggle} aria-expanded={expanded}>
          {expanded ? "▾" : "▸"}
        </button>
        <button
          type="button"
          className="tree-label"
          onClick={() => openTab({ kind: "asset", title: asset.path, ref: asset.id })}
        >
          {asset.type === "folder" ? "📁" : "🖼"} {asset.filename}
        </button>
      </div>
      {expanded && (
        <>
          <div className="tree-actions">
            <button type="button" onClick={() => fileInput.current?.click()}>
              + Datei
            </button>
            <input ref={fileInput} type="file" multiple hidden onChange={(event) => void upload(event.target.files)} />
            <button type="button" onClick={() => void addFolder()}>
              + Ordner
            </button>
          </div>
          {children !== null && (
            <ul>
              {children.map((child) => (
                <AssetNode key={child.id} asset={child} depth={depth + 1} onUploaded={onUploaded} />
              ))}
            </ul>
          )}
        </>
      )}
    </li>
  );
}

export function AssetTree() {
  const [roots, setRoots] = useState<Asset[]>([]);
  const fileInput = useRef<HTMLInputElement>(null);
  const csrfToken = useAuthStore((state) => state.csrfToken);

  const load = () => {
    void listRootAssets().then(setRoots);
  };

  useEffect(load, []);

  const upload = async (files: FileList | null) => {
    if (!files) {
      return;
    }
    for (const file of Array.from(files)) {
      await uploadAsset(csrfToken ?? "", null, file);
    }
    load();
  };

  const addFolder = async () => {
    const filename = window.prompt("Ordnername");
    if (!filename) {
      return;
    }
    await createAssetFolder(csrfToken ?? "", filename, null);
    load();
  };

  return (
    <div className="tree">
      <h2>Assets</h2>
      <div className="tree-actions">
        <button type="button" onClick={() => fileInput.current?.click()}>
          + Hochladen
        </button>
        <input ref={fileInput} type="file" multiple hidden onChange={(event) => void upload(event.target.files)} />
        <button type="button" onClick={() => void addFolder()}>
          + Ordner
        </button>
      </div>
      <ul>
        {roots.map((asset) => (
          <AssetNode key={asset.id} asset={asset} depth={0} onUploaded={load} />
        ))}
        {roots.length === 0 && <li className="tree-empty">Keine Assets</li>}
      </ul>
    </div>
  );
}
