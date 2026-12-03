// Object tree in the studio sidebar: classes section plus the object tree
// roots; children load lazily on expand.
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
  const openTab = useTabsStore((state) => state.openTab);

  useEffect(() => {
    void api.listClasses().then(setClasses);
    void api.listRoots().then(setRoots);
  }, []);

  return (
    <div className="tree">
      <h2>Klassen</h2>
      <ul>
        {classes.map((cls) => (
          <li key={cls.id}>
            <button
              type="button"
              className="tree-label"
              onClick={() => openTab({ kind: "class", title: cls.name, ref: cls.id })}
            >
              🗂 {cls.name}
            </button>
          </li>
        ))}
        {classes.length === 0 && <li className="tree-empty">Keine Klassen</li>}
      </ul>
      <h2>Objektbaum</h2>
      <ul>
        {roots.map((node) => (
          <TreeNode key={node.id} node={node} depth={0} />
        ))}
        {roots.length === 0 && <li className="tree-empty">Baum ist leer</li>}
      </ul>
    </div>
  );
}
