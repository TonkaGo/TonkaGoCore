// Sidebar section with an accordion header (expand/collapse) and a
// shared tree context menu.
import { useEffect, useRef, useState } from "react";

import { useTabsStore, type TabKind } from "../workspace/tabsStore";

export function SidebarSection({
  title,
  dirty = false,
  defaultOpen = true,
  children,
  actions,
}: {
  title: string;
  // Marks the section with a "*" while a tab that belongs to it has
  // unsaved changes.
  dirty?: boolean;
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
          {dirty ? " *" : ""}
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
  action?: () => void;
  danger?: boolean;
  // children render a hover submenu (e.g. class list for "Objekt
  // anlegen"); the parent item itself is inert.
  children?: MenuItem[];
  // heading renders a non-interactive group title inside a submenu.
  heading?: boolean;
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
        <MenuRow key={item.label} item={item} onClose={onClose} />
      ))}
    </div>
  );
}

// MenuRow renders one entry, with a hover submenu when it has children.
function MenuRow({ item, onClose }: { item: MenuItem; onClose: () => void }) {
  if (item.heading) {
    return <div className="menu-heading">{item.label}</div>;
  }
  if (item.children && item.children.length > 0) {
    return (
      <div className="menu-submenu-host">
        <button type="button" className="menu-submenu-trigger">
          {item.label} <span aria-hidden>▸</span>
        </button>
        <div className="menu-submenu">
          {item.children.map((child) => (
            <MenuRow key={child.label} item={child} onClose={onClose} />
          ))}
        </div>
      </div>
    );
  }
  return (
    <button
      type="button"
      className={item.danger ? "context-danger" : ""}
      onClick={() => {
        if (item.action) {
          item.action();
        }
        onClose();
      }}
    >
      {item.label}
    </button>
  );
}

// Refresh hook: tree components subscribe to a global event so saves and
// creations can trigger a reload without prop drilling.
export function useTreeRefresh(callback: () => void) {
  useEffect(() => {
    const handler = () => callback();
    window.addEventListener("tonkago:tree-changed", handler);
    return () => window.removeEventListener("tonkago:tree-changed", handler);
  }, [callback]);
}

// notifyTreeChanged tells all trees to reload.
export function notifyTreeChanged() {
  window.dispatchEvent(new CustomEvent("tonkago:tree-changed"));
}

// useTabsStore re-export for callers of the context menu actions.
export { useTabsStore };

// useSectionDirty reports whether any open tab of the given kinds has
// unsaved changes (the accordion shows a "*" for that).
export function useSectionDirty(kinds: TabKind[]): boolean {
  return useTabsStore((state) => state.tabs.some((tab) => kinds.includes(tab.kind) && tab.dirty));
}
