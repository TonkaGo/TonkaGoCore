// Object grid tab (ReferenceCMS-style): table of objects with class
// selection, search, sortable columns (identity, timestamps and class
// fields), dynamic columns from the class definition and pagination.
// A row click opens the object tab.
import { useCallback, useEffect, useMemo, useState } from "react";

import { listClasses, objectGrid, type ObjectGridRow } from "../../api/endpoints";
import type { Class, ClassField } from "../../api/types";
import { useOpenTab } from "../workspace/tabRoutes";
import { messageOf } from "./messages";

// gridColumns picks the dynamic columns of a class definition: text,
// date, select and relation-ish fields render well in a table; blocks
// and structured fields are skipped.
const GRID_FIELD_TYPES = new Set(["input", "textarea", "wysiwyg", "date", "select", "asset", "image", "checkbox", "number"]);

interface GridColumn {
  key: string;
  label: string;
  type: string;
}

// valueOf extracts the display value of one field from the row data:
// localized values carry language keys, so pick the default language
// or the first entry.
function valueOf(data: Record<string, unknown>, field: string): string {
  let value = data[field];
  if (value && typeof value === "object" && !Array.isArray(value)) {
    const localized = value as Record<string, unknown>;
    value = localized.de ?? Object.values(localized)[0];
  }
  if (value === null || value === undefined) {
    return "";
  }
  if (typeof value === "boolean") {
    return value ? "✓" : "—";
  }
  if (Array.isArray(value)) {
    return value.map((item) => String(item)).join(", ");
  }
  if (typeof value === "object") {
    return JSON.stringify(value);
  }
  return String(value);
}

export function ObjectGridTab() {
  const openTab = useOpenTab();
  const [classes, setClasses] = useState<Class[]>([]);
  const [classKey, setClassKey] = useState("");
  const [rows, setRows] = useState<ObjectGridRow[]>([]);
  const [total, setTotal] = useState(0);
  const [pages, setPages] = useState(1);
  const [page, setPage] = useState(1);
  const [query, setQuery] = useState("");
  const [order, setOrder] = useState("");
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    void listClasses()
      .then((rows_) => {
        const sorted = [...rows_].sort((a, b) => a.name.localeCompare(b.name));
        setClasses(sorted);
      })
      .catch(() => setClasses([]));
  }, []);

  // columns are the dynamic columns of the selected class.
  const columns = useMemo<GridColumn[]>(() => {
    if (!classKey) {
      return [];
    }
    const definition = classes.find((row) => (row.key || row.name) === classKey)?.definition;
    if (!definition?.fields) {
      return [];
    }
    return definition.fields
      .filter((field: ClassField) => GRID_FIELD_TYPES.has(field.type))
      .slice(0, 6)
      .map((field: ClassField) => ({
        key: field.name,
        label: field.name.replace(/_/g, " "),
        type: field.type,
      }));
  }, [classes, classKey]);

  const load = useCallback(async () => {
    setError(null);
    try {
      const result = await objectGrid({
        class: classKey || undefined,
        q: query.trim() || undefined,
        order: order || undefined,
        page,
        per_page: 25,
      });
      setRows(result.items);
      setTotal(result.total);
      setPages(Math.max(result.pages, 1));
      setPage(result.page);
    } catch (err) {
      setError(messageOf(err));
    }
  }, [classKey, query, order, page]);

  useEffect(() => {
    void load();
  }, [load]);

  // toggleSort sorts by a column: identity/timestamp columns directly,
  // dynamic columns via their field name.
  const toggleSort = (column: string) => {
    if (order === `${column} asc`) {
      setOrder(`${column} desc`);
    } else {
      setOrder(`${column} asc`);
    }
  };

  const sortIndicator = (column: string): string => {
    if (order !== `${column} asc` && order !== `${column} desc`) {
      return "↕";
    }
    return order.endsWith("asc") ? "↑" : "↓";
  };

  return (
    <div className="grid-tab">
      <h2>Objekte</h2>
      {error && <p role="alert">{error}</p>}
      <div className="grid-toolbar">
        <select
          value={classKey}
          onChange={(event) => {
            setPage(1);
            setClassKey(event.target.value);
          }}
        >
          <option value="">Alle Klassen</option>
          {classes.map((row) => (
            <option key={row.id} value={row.key || row.name}>
              {row.name}
            </option>
          ))}
        </select>
        <input
          type="search"
          placeholder="Suchen (Schlüssel/Pfad/Inhalt) …"
          value={query}
          onChange={(event) => {
            setPage(1);
            setQuery(event.target.value);
          }}
        />
        <span className="grid-total">{total} Objekte</span>
      </div>
      <table className="grid-table">
        <thead>
          <tr>
            <th>
              <button type="button" onClick={() => toggleSort("id")}>
                ID {sortIndicator("id")}
              </button>
            </th>
            <th>
              <button type="button" onClick={() => toggleSort("key")}>
                Schlüssel {sortIndicator("key")}
              </button>
            </th>
            <th>Klasse</th>
            {columns.map((column) => (
              <th key={column.key}>
                <button type="button" onClick={() => toggleSort(column.key)}>
                  {column.label} {sortIndicator(column.key)}
                </button>
              </th>
            ))}
            <th>Veröffentlicht</th>
            <th>
              <button type="button" onClick={() => toggleSort("created_at")}>
                Erstellt {sortIndicator("created_at")}
              </button>
            </th>
            <th>
              <button type="button" onClick={() => toggleSort("updated_at")}>
                Geändert {sortIndicator("updated_at")}
              </button>
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.id} onClick={() => openTab({ kind: "object", title: row.path, ref: row.id })}>
              <td>{row.id}</td>
              <td>{row.key}</td>
              <td>{row.class}</td>
              {columns.map((column) => (
                <td key={column.key}>
                  {valueOf(row.data ?? {}, column.key)}
                </td>
              ))}
              <td>{row.published ? "●" : "○"}</td>
              <td>{new Date(row.created_at).toLocaleString()}</td>
              <td>{new Date(row.updated_at).toLocaleString()}</td>
            </tr>
          ))}
          {rows.length === 0 && !error && (
            <tr>
              <td colSpan={6 + columns.length} className="grid-empty">
                Keine Objekte gefunden.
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
