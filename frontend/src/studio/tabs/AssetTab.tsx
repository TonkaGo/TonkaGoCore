// Asset tab of the Patina-Studio: preview, metadata (Alt-Text pro
// Sprache, Titel, Copyright, SEO-Beschreibung) und Dateioperationen.
import { useEffect, useState } from "react";

import {
  assetContentURL,
  deleteAsset,
  getAsset,
  listAssetVersions,
  updateAssetMetadata,
  type Asset,
  type AssetMetadata,
  type AssetVersionRow,
} from "../../api/assets";
import { useAuthStore } from "../auth/authStore";
import { useTabsStore } from "../workspace/tabsStore";
import { messageOf } from "./messages";

interface Props {
  assetId: number;
}

export function AssetTab({ assetId }: Props) {
  const csrfToken = useAuthStore((state) => state.csrfToken);
  const activeKey = useTabsStore((state) => state.activeKey) ?? "";
  const setDirty = useTabsStore((state) => state.setDirty);
  const forceClose = useTabsStore((state) => state.forceClose);

  const [asset, setAsset] = useState<Asset | null>(null);
  const [versions, setVersions] = useState<AssetVersionRow[]>([]);
  const [metadata, setMetadata] = useState<AssetMetadata>({});
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    void getAsset(assetId)
      .then((loaded) => {
        setAsset(loaded);
        setMetadata((loaded.metadata as AssetMetadata) ?? {});
      })
      .catch((err) => setError(messageOf(err)));
    void listAssetVersions(assetId).then(setVersions);
  }, [assetId]);

  if (!asset) {
    return <div className="asset-tab">{error && <p role="alert">{error}</p>}</div>;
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

  return (
    <div className="asset-tab">
      <h2>{asset.filename}</h2>
      {error && <p role="alert">{error}</p>}
      {notice && <p className="ok">{notice}</p>}
      <div className="asset-layout">
        <div className="asset-preview">
          {asset.type === "image" ? (
            <img src={assetContentURL(assetId)} alt={alt.de ?? asset.filename} />
          ) : (
            <p className="hint">{asset.mime_type}</p>
          )}
          <p className="hint">
            {asset.path} · {asset.size_bytes} Bytes
            {asset.width && asset.height ? ` · ${asset.width}×${asset.height}` : ""}
          </p>
        </div>
        <div className="asset-form">
          <label>
            Alt-Text (de)
            <input
              value={alt.de ?? ""}
              onChange={(event) => patch({ alt: { ...alt, de: event.target.value } })}
            />
          </label>
          <label>
            Titel
            <input value={metadata.title ?? ""} onChange={(event) => patch({ title: event.target.value })} />
          </label>
          <label>
            Copyright
            <input
              value={metadata.copyright ?? ""}
              onChange={(event) => patch({ copyright: event.target.value })}
            />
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
      </div>
      {versions.length > 0 && (
        <>
          <h3>Versionen</h3>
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
        </>
      )}
    </div>
  );
}
