// Sidebar section with an accordion header (expand/collapse) and a
// shared tree context menu.
import { useEffect, useRef, useState } from "react";

import { useTabsStore } from "../workspace/tabsStore";

export function SidebarSection({
  title,
  defaultOpen = true,
  children,
  actions,
}: {
  title: string;
  defaultOpen?: boolean;
  children: React.ReactNode;
  actions?: React.ReactNode;
}) {
  const [open, setOpen] = useState(defaultOpen);
  return (
    <div className="sidebar-section">
      <div className="sidebar-section-head" onClick={() => setOpen(!open)}>
        <button type="button" className="sidebar-accordion" aria-expanded={open}>
          {open ? "▾" : "▸"} {title}
        </button>
        {open && actions}
      </div>
      {open && <div className="sidebar-section-body">{children}</div>}
    </div>
  );
}

// Context menu rendered near the right-click position; items come from
// the caller depending on the node type.
export interface MenuItem {
  label: string;
  action: () => void;
  danger?: boolean;
}

export function TreeContextMenu({
  x,
  y,
  items,
  onClose,
}: {
  x: number;
  y: number;
  items: MenuItem[];
  onClose: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const close = (event: MouseEvent) => {
      if (ref.current && !ref.current.contains(event.target as Node)) {
        onClose();
      }
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        onClose();
      }
    };
    window.addEventListener("mousedown", close);
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("mousedown", close);
      window.removeEventListener("keydown", onKey);
    };
  }, [onClose]);

  return (
    <div ref={ref} className="tree-context-menu" style={{ top: y, left: x }}>
      {items.map((item) => (
        <button
          key={item.label}
          type="button"
          className={item.danger ? "context-danger" : ""}
          onClick={() => {
            item.action();
            onClose();
          }}
        >
          {item.label}
        </button>
      ))}
    </div>
  );
}

// Refresh hook: tree components subscribe to a global event so saves and
// creations can trigger a reload without prop drilling.
export function useTreeRefresh(callback: () => void) {
  useEffect(() => {
    const handler = () => callback();
    window.addEventListener("patina:tree-changed", handler);
    return () => window.removeEventListener("patina:tree-changed", handler);
  }, [callback]);
}

// notifyTreeChanged tells all trees to reload.
export function notifyTreeChanged() {
  window.dispatchEvent(new CustomEvent("patina:tree-changed"));
}

// useTabsStore re-export for callers of the context menu actions.
export { useTabsStore };
