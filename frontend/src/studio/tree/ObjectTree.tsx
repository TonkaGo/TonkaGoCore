// Object tree in the studio sidebar: search box, classes section and the
// object tree roots; children load lazily on expand. A search query
// replaces the tree with the matches returned by the API.
import { useEffect, useState } from "react";

import * as api from "../../api/endpoints";
import type { Class, ObjectNode } from "../../api/types";
import { useTabsStore } from "../workspace/tabsStore";

interface TreeNodeProps {
  node: ObjectNode;
  depth: number;
}

function TreeNode({ node, depth }: TreeNodeProps) {
  const [children, setChildren] = useState<ObjectNode[] | null>(null);
  const [expanded, setExpanded] = useState(false);
  const openTab = useTabsStore((state) => state.openTab);

  const toggle = () => {
    if (!expanded && children === null) {
      void api.listChildren(node.id).then(setChildren);
    }
    setExpanded(!expanded);
  };

  return (
    <li style={{ marginLeft: depth * 12 }}>
      <div className="tree-row">
        {node.type === "folder" && (
          <button type="button" className="tree-toggle" onClick={toggle} aria-expanded={expanded}>
            {expanded ? "▾" : "▸"}
          </button>
        )}
        <button
          type="button"
          className="tree-label"
          onClick={() => openTab({ kind: "object", title: node.path, ref: node.id })}
        >
          {node.type === "folder" ? "📁" : "📄"} {node.key}
          {node.published && <span className="tree-published">●</span>}
        </button>
      </div>
      {expanded && children !== null && (
        <ul>
          {children.map((child) => (
            <TreeNode key={child.id} node={child} depth={depth + 1} />
          ))}
        </ul>
      )}
    </li>
  );
}

export function ObjectTree() {
  const [classes, setClasses] = useState<Class[]>([]);
  const [roots, setRoots] = useState<ObjectNode[]>([]);
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<api.SearchResult | null>(null);
  const openTab = useTabsStore((state) => state.openTab);

  useEffect(() => {
    void api.listClasses().then(setClasses);
    void api.listRoots().then(setRoots);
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

  const openClass = (id: number, name: string) => openTab({ kind: "class", title: name, ref: id });
  const openObject = (id: number, path: string) => openTab({ kind: "object", title: path, ref: id });

  const sortedClasses = [...classes].sort((a, b) => a.name.localeCompare(b.name));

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
          <h2>Klassen</h2>
          <ul>
            {results.classes.map((cls) => (
              <li key={cls.id}>
                <button type="button" className="tree-label" onClick={() => openClass(cls.id, cls.name)}>
                  🗂 {cls.name}
                </button>
              </li>
            ))}
            {results.classes.length === 0 && <li className="tree-empty">Keine Treffer</li>}
          </ul>
          <h2>Objekte</h2>
          <ul>
            {results.objects.map((object) => (
              <li key={object.id}>
                <button type="button" className="tree-label" onClick={() => openObject(object.id, object.path)}>
                  {object.type === "folder" ? "📁" : "📄"} {object.path}
                  {object.published && <span className="tree-published">●</span>}
                </button>
              </li>
            ))}
            {results.objects.length === 0 && <li className="tree-empty">Keine Treffer</li>}
          </ul>
        </>
      ) : (
        <>
          <h2>Klassen</h2>
          <ul>
            {sortedClasses.map((cls) => (
              <li key={cls.id}>
                <button type="button" className="tree-label" onClick={() => openClass(cls.id, cls.name)}>
                  🗂 {cls.name}
                </button>
              </li>
            ))}
            {sortedClasses.length === 0 && <li className="tree-empty">Keine Klassen</li>}
          </ul>
          <h2>Objektbaum</h2>
          <ul>
            {roots.map((node) => (
              <TreeNode key={node.id} node={node} depth={0} />
            ))}
            {roots.length === 0 && <li className="tree-empty">Baum ist leer</li>}
          </ul>
        </>
      )}
    </div>
  );
}
