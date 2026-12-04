// Asset tab with a left sub-navigation (Vorschau, Metadaten, Bild
// bearbeiten, Versionen). The focus point is picked directly on the
// image and stored in the metadata; the image editor crops/scales and
// creates a new version.

import { useEffect, useState } from "react";

import { apiFetch } from "../../api/client";
import {
  assetContentURL,
  deleteAsset,
  getAsset,
  listAssetChildren,
  listAssetVersions,
  updateAssetMetadata,
  type Asset,
  type AssetMetadata,
  type AssetVersionRow,
} from "../../api/assets";
import { useAuthStore } from "../auth/authStore";
import { useTabsStore } from "../workspace/tabsStore";
import { useOpenTab } from "../workspace/tabRoutes";
import { messageOf } from "./messages";
import { formatSize, thumbnailURL } from "./AssetGridTab";
import { Icon } from "../ui/Icon";

interface Props {
  assetId: number;
}

type Section = "vorschau" | "metadaten" | "bearbeiten" | "versionen";

export function AssetTab({ assetId }: Props) {
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const activeKey = useTabsStore((state) => state.activeKey) ?? "";
  const setDirty = useTabsStore((state) => state.setDirty);
  const forceClose = useTabsStore((state) => state.forceClose);

  const [asset, setAsset] = useState<Asset | null>(null);
  const [versions, setVersions] = useState<AssetVersionRow[]>([]);
  const [section, setSection] = useState<Section>("vorschau");
  const [metadata, setMetadata] = useState<AssetMetadata>({});
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [editForm, setEditForm] = useState({ crop_x: 0, crop_y: 0, crop_w: 0, crop_h: 0, width: 0, height: 0 });

  const load = () => {
    void getAsset(assetId)
      .then((loaded) => {
        setAsset(loaded);
        setMetadata((loaded.metadata as AssetMetadata) ?? {});
      })
      .catch((err) => setError(messageOf(err)));
    void listAssetVersions(assetId).then(setVersions);
  };

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [assetId]);

  if (!asset) {
    return <div className="asset-tab">{error && <p role="alert">{error}</p>}</div>;
  }

  // Folders have no preview/metadata/versions — the tab lists the folder
  // contents instead (ReferenceCMS-style folder view).
  if (asset.type === "folder") {
    return <FolderView asset={asset} />;
  }

  const patch = (entry: Partial<AssetMetadata>) => {
    setMetadata((current) => ({ ...current, ...entry }));
    setDirty(activeKey, true);
  };

  const save = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const updated = await updateAssetMetadata(csrfToken ?? "", assetId, metadata);
      setAsset(updated);
      setVersions(await listAssetVersions(assetId));
      setNotice("Metadaten gespeichert.");
      setDirty(activeKey, false);
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  const saveEdit = async () => {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(`/assets/${assetId}/edit`, {
        method: "POST",
        body: JSON.stringify(editForm),
      }, csrfToken ?? "");
      setNotice("Bearbeitung als neue Version gespeichert.");
      setDirty(activeKey, false);
      setEditForm({ crop_x: 0, crop_y: 0, crop_w: 0, crop_h: 0, width: 0, height: 0 });
      load();
      setSection("vorschau");
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  const remove = async () => {
    setBusy(true);
    setError(null);
    try {
      await deleteAsset(csrfToken ?? "", assetId);
      setDirty(activeKey, false);
      forceClose(activeKey);
    } catch (err) {
      setError(messageOf(err));
      setBusy(false);
    }
  };

  const alt = metadata.alt ?? {};
  const isImage = asset.type === "image";

  return (
    <div className="asset-tab">
      <h2>{asset.filename}</h2>
      {error && <p role="alert">{error}</p>}
      {notice && <p className="ok">{notice}</p>}
      <div className="asset-shell">
        <nav className="asset-subnav">
          <button type="button" className={section === "vorschau" ? "subnav-active" : ""} onClick={() => setSection("vorschau")}>
            Vorschau
          </button>
          <button type="button" className={section === "metadaten" ? "subnav-active" : ""} onClick={() => setSection("metadaten")}>
            Metadaten
          </button>
          {isImage && (
            <button type="button" className={section === "bearbeiten" ? "subnav-active" : ""} onClick={() => setSection("bearbeiten")}>
              Bild bearbeiten
            </button>
          )}
          <button type="button" className={section === "versionen" ? "subnav-active" : ""} onClick={() => setSection("versionen")}>
            Versionen
          </button>
        </nav>
        <div className="asset-content">
          {section === "vorschau" && (
            <div className="asset-preview">
              {isImage ? (
                <img src={assetContentURL(assetId)} alt={alt.de ?? asset.filename} />
              ) : (
                <p className="hint">{asset.mime_type}</p>
              )}
              <p className="hint">
                {asset.path} · {asset.size_bytes} Bytes
                {asset.width && asset.height ? ` · ${asset.width}×${asset.height}` : ""}
              </p>
            </div>
          )}

          {section === "metadaten" && (
            <div className="asset-form">
              <label>
                Alt-Text (de)
                <input value={alt.de ?? ""} onChange={(event) => patch({ alt: { ...alt, de: event.target.value } })} />
              </label>
              <label>
                Titel
                <input value={metadata.title ?? ""} onChange={(event) => patch({ title: event.target.value })} />
              </label>
              <label>
                Copyright
                <input value={metadata.copyright ?? ""} onChange={(event) => patch({ copyright: event.target.value })} />
              </label>
              <label>
                SEO-Beschreibung
                <input
                  value={metadata.seo_description ?? ""}
                  onChange={(event) => patch({ seo_description: event.target.value })}
                />
              </label>
              <div className="actions">
                <button type="button" disabled={busy} onClick={() => void save()}>
                  Speichern
                </button>
                <button type="button" disabled={busy} onClick={() => void remove()}>
                  Löschen
                </button>
              </div>
            </div>
          )}

          {section === "bearbeiten" && isImage && (
            <div className="image-editor">
              <div className="focus-picker">
                <FocusPicker assetId={assetId} focusX={metadata.focus_x ?? 50} focusY={metadata.focus_y ?? 50} onPick={(fx, fy) => patch({ focus_x: fx, focus_y: fy })} />
                <p className="hint">
                  Fokuspunkt: Klick setzt den Punkt, auf den Thumbnails (Modus „focus“) zentriert zuschneiden.
                  Aktuell: {Math.round(metadata.focus_x ?? 50)}% / {Math.round(metadata.focus_y ?? 50)}%
                </p>
              </div>
              <div className="crop-form">
                <label>
                  Ziel-Breite (px, 0 = wie Zuschnitt)
                  <input
                    type="number"
                    value={editForm.width}
                    onChange={(event) => setEditForm({ ...editForm, width: Number(event.target.value) })}
                  />
                </label>
                <label>
                  Ziel-Höhe (px)
                  <input
                    type="number"
                    value={editForm.height}
                    onChange={(event) => setEditForm({ ...editForm, height: Number(event.target.value) })}
                  />
                </label>
                <p className="hint">
                  Ohne Zuschnitt-Angaben wird um den Fokuspunkt auf die Zielgröße zugeschnitten. Die Bearbeitung
                  erzeugt eine neue Version; das Original bleibt in der Historie.
                </p>
                <div className="actions">
                  <button type="button" disabled={busy} onClick={() => void saveEdit()}>
                    Als neue Version speichern
                  </button>
                </div>
              </div>
            </div>
          )}

          {section === "versionen" && (
            <div className="asset-versions">
              <table>
                <thead>
                  <tr>
                    <th>Nr.</th>
                    <th>Art</th>
                    <th>Größe</th>
                    <th>Erstellt</th>
                  </tr>
                </thead>
                <tbody>
                  {versions.map((version) => (
                    <tr key={version.version}>
                      <td>{version.version}</td>
                      <td>{version.kind}</td>
                      <td>{version.size_bytes}</td>
                      <td>{new Date(version.created_at).toLocaleString("de-DE")}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

// FolderView lists the direct children of a folder; a row click opens
// the asset or folder tab of that child.
function FolderView({ asset }: { asset: Asset }) {
  const openTab = useOpenTab();
  const [children, setChildren] = useState<Asset[]>([]);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    setChildren([]);
    void listAssetChildren(asset.id)
      .then(setChildren)
      .catch((err) => setError(messageOf(err)));
  }, [asset.id]);

  return (
    <div className="grid-tab asset-tab">
      <h2><Icon name="folder" /> {asset.filename}</h2>
      <p className="hint">
        {asset.path} · {children.length} Objekte
      </p>
      {error && <p role="alert">{error}</p>}
      <table className="grid-table">
        <thead>
          <tr>
            <th />
            <th>Name</th>
            <th>Typ</th>
            <th>Größe</th>
            <th>Geändert</th>
          </tr>
        </thead>
        <tbody>
          {children.map((child) => (
            <tr key={child.id} onClick={() => openTab({ kind: "asset", title: child.path || child.filename, ref: child.id })}>
              <td className="grid-thumb">
                {thumbnailURL(child) ? <img src={thumbnailURL(child) ?? ""} alt="" loading="lazy" /> : <span className="grid-icon"><Icon name={child.type === "folder" ? "folder" : "image"} /></span>}
              </td>
              <td>{child.filename}</td>
              <td>{child.type}</td>
              <td>{child.type === "folder" ? "" : formatSize(child.size_bytes)}</td>
              <td>{new Date(child.updated_at).toLocaleString()}</td>
            </tr>
          ))}
          {children.length === 0 && !error && (
            <tr>
              <td colSpan={5} className="grid-empty">
                Dieser Ordner ist leer. Dateien über den Baum hochladen oder hierher ziehen.
              </td>
            </tr>
          )}
        </tbody>
      </table>
    </div>
  );
}

// FocusPicker renders the image with a click-set focus crosshair.
function FocusPicker({
  assetId,
  focusX,
  focusY,
  onPick,
}: {
  assetId: number;
  focusX: number;
  focusY: number;
  onPick: (x: number, y: number) => void;
}) {
  const handleClick = (event: React.MouseEvent<HTMLDivElement>) => {
    const rect = event.currentTarget.getBoundingClientRect();
    const x = ((event.clientX - rect.left) / rect.width) * 100;
    const y = ((event.clientY - rect.top) / rect.height) * 100;
    onPick(Math.max(0, Math.min(100, x)), Math.max(0, Math.min(100, y)));
  };

  return (
    <div className="focus-picker-stage" onClick={handleClick} role="img" aria-label="Fokuspunkt setzen">
      <img src={assetContentURL(assetId)} alt="" draggable={false} />
      <span className="focus-crosshair" style={{ left: `${focusX}%`, top: `${focusY}%` }} />
    </div>
  );
}
