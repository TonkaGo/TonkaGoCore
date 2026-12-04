// Asset grid tab (ReferenceCMS-style): table of all assets recursively with
// search, type filter, sortable columns and pagination. A row click
// opens the asset tab.
import { useCallback, useEffect, useState } from "react";

import { assetGrid, type Asset } from "../../api/assets";
import { useOpenTab } from "../workspace/tabRoutes";
import { messageOf } from "./messages";
import { Icon } from "../ui/Icon";

const TYPE_FILTERS: { value: string; label: string }[] = [
  { value: "", label: "Alle" },
  { value: "image", label: "Bilder" },
  { value: "document", label: "Dokumente" },
  { value: "video", label: "Videos" },
  { value: "audio", label: "Audio" },
  { value: "other", label: "Sonstige" },
  { value: "folder", label: "Ordner" },
];

// thumbnailURL serves the small thumbnail of an image asset (public
// endpoint, cached).
export function thumbnailURL(asset: Asset): string | null {
  if (asset.type !== "image") {
    return null;
  }
  return `/thumb/thumb/${asset.id}`;
}

export function formatSize(bytes: number): string {
  if (bytes >= 1024 * 1024) {
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  }
  if (bytes >= 1024) {
    return `${(bytes / 1024).toFixed(0)} KB`;
  }
  return `${bytes} B`;
}

type SortColumn = "" | "filename" | "size" | "updated";

export function AssetGridTab() {
  const openTab = useOpenTab();
  const [items, setItems] = useState<Asset[]>([]);
  const [total, setTotal] = useState(0);
  const [pages, setPages] = useState(1);
  const [page, setPage] = useState(1);
  const [query, setQuery] = useState("");
  const [typeFilter, setTypeFilter] = useState("");
  const [sort, setSort] = useState<SortColumn>("");
  const [dir, setDir] = useState<"asc" | "desc">("asc");
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setError(null);
    try {
      const result = await assetGrid({
        q: query.trim() || undefined,
        type: typeFilter || undefined,
        sort: sort || undefined,
        dir: sort ? dir : undefined,
        page,
        per_page: 25,
      });
      setItems(result.items);
      setTotal(result.total);
      setPages(Math.max(result.pages, 1));
      setPage(result.page);
    } catch (err) {
      setError(messageOf(err));
    }
  }, [query, typeFilter, sort, dir, page]);

  useEffect(() => {
    void load();
  }, [load]);

  // toggleSort flips the direction on the second click.
  const toggleSort = (column: SortColumn) => {
    if (sort === column) {
      setDir(dir === "asc" ? "desc" : "asc");
    } else {
      setSort(column);
      setDir("asc");
    }
  };

  const sortIndicator = (column: SortColumn): string => {
    if (sort !== column) {
      return "↕";
    }
    return dir === "asc" ? "↑" : "↓";
  };

  return (
    <div className="grid-tab">
      <h2>Assets</h2>
      {error && <p role="alert">{error}</p>}
      <div className="grid-toolbar">
        <input
          type="search"
          placeholder="Suchen (Name/Pfad) …"
          value={query}
          onChange={(event) => {
            setPage(1);
            setQuery(event.target.value);
          }}
        />
        <select
          value={typeFilter}
          onChange={(event) => {
            setPage(1);
            setTypeFilter(event.target.value);
          }}
        >
          {TYPE_FILTERS.map((filter) => (
            <option key={filter.value} value={filter.value}>
              {filter.label}
            </option>
          ))}
        </select>
        <span className="grid-total">{total} Assets</span>
      </div>
      <table className="grid-table">
        <thead>
          <tr>
            <th />
            <th>
              <button type="button" onClick={() => toggleSort("filename")}>
                Name {sortIndicator("filename")}
              </button>
            </th>
            <th>Typ</th>
            <th>
              <button type="button" onClick={() => toggleSort("size")}>
                Größe {sortIndicator("size")}
              </button>
            </th>
            <th>
              <button type="button" onClick={() => toggleSort("updated")}>
                Geändert {sortIndicator("updated")}
              </button>
            </th>
          </tr>
        </thead>
        <tbody>
          {items.map((asset) => (
            <tr key={asset.id} onClick={() => openTab({ kind: "asset", title: asset.path || asset.filename, ref: asset.id })}>
              <td className="grid-thumb">
                {thumbnailURL(asset) ? <img src={thumbnailURL(asset) ?? ""} alt="" loading="lazy" /> : <span className="grid-icon"><Icon name={asset.type === "folder" ? "folder" : "image"} /></span>}
              </td>
              <td>{asset.filename}</td>
              <td>{asset.type}</td>
              <td>{formatSize(asset.size_bytes)}</td>
              <td>{new Date(asset.updated_at).toLocaleString()}</td>
            </tr>
          ))}
          {items.length === 0 && !error && (
            <tr>
              <td colSpan={5} className="grid-empty">
                Keine Assets gefunden.
              </td>
            </tr>
          )}
        </tbody>
      </table>
      <div className="grid-pagination">
        <button type="button" disabled={page <= 1} onClick={() => setPage(page - 1)}>
          ‹ Zurück
        </button>
        <span>
          Seite {page} / {pages}
        </span>
        <button type="button" disabled={page >= pages} onClick={() => setPage(page + 1)}>
          Weiter ›
        </button>
      </div>
    </div>
  );
}
