// URL sync for the studio tabs: every tab has its own admin URL and a
// reload reopens it (ARCHITECTURE.md §14).
import { useEffect } from "react";
import { useLocation, useNavigate } from "react-router-dom";

import { useTabsStore, type TabKind } from "./tabsStore";

interface TabTarget {
  kind: TabKind;
  ref: number | string;
  title: string;
}

// pathForTab maps a tab to its admin URL.
export function pathForTab(tab: { kind: TabKind; ref: number | string }): string {
  switch (tab.kind) {
    case "class":
      return Number(tab.ref) > 0 ? `/admin/classes/${tab.ref}` : "/admin/classes/new";
    case "object":
      return Number(tab.ref) > 0 ? `/admin/objects/${tab.ref}` : "/admin/objects/new";
    case "document":
      return `/admin/documents/${tab.ref}`;
    case "asset":
      return `/admin/assets/${tab.ref}`;
    case "asset-grid":
      return "/admin/assets-grid";
    case "object-grid":
      return "/admin/objects-grid";
    case "language":
      return String(tab.ref) ? `/admin/languages/${tab.ref}` : "/admin/languages/new";
    case "users":
      return "/admin/users";
    case "settings":
      return "/admin/settings";
    case "translations":
      return "/admin/translations";
    case "thumbnails":
      return "/admin/thumbnails";
    default:
      return "/admin";
  }
}

// tabFromPath parses an admin URL back into a tab target.
export function tabFromPath(pathname: string): TabTarget | null {
  const segments = pathname.replace(/\/+$/, "").split("/").filter(Boolean);
  // segments[0] === "admin"
  if (segments[0] !== "admin") {
    return null;
  }
  const rest = segments.slice(1);
  if (rest.length === 0) {
    return { kind: "dashboard", ref: 0, title: "Dashboard" };
  }
  const [head, second] = rest;
  switch (head) {
    case "objects":
      if (second === "new") return { kind: "object", ref: 0, title: "Neues Objekt" };
      if (second) return { kind: "object", ref: Number(second), title: `Objekt ${second}` };
      return { kind: "dashboard", ref: 0, title: "Dashboard" };
    case "classes":
      if (second === "new") return { kind: "class", ref: 0, title: "Neue Klasse" };
      if (second) return { kind: "class", ref: Number(second), title: `Klasse ${second}` };
      return { kind: "class", ref: 0, title: "Neue Klasse" };
    case "documents":
      if (second) return { kind: "document", ref: Number(second), title: `Seite ${second}` };
      return { kind: "document", ref: 0, title: "Neue Seite" };
    case "assets":
      if (second === "grid") return { kind: "asset-grid", ref: 0, title: "Assets" };
      if (second) return { kind: "asset", ref: Number(second), title: `Asset ${second}` };
      return null;
    case "objects-grid":
      return { kind: "object-grid", ref: 0, title: "Objekte" };
    case "languages":
      if (second === "new") return { kind: "language", ref: "", title: "Neue Sprache" };
      if (second) return { kind: "language", ref: second, title: `Sprache ${second}` };
      return { kind: "language", ref: "", title: "Neue Sprache" };
    case "users":
      return { kind: "users", ref: 0, title: "Benutzer" };
    case "settings":
      return { kind: "settings", ref: 0, title: "Systemeinstellungen" };
    case "translations":
      return { kind: "translations", ref: 0, title: "Übersetzungen" };
    case "thumbnails":
      return { kind: "thumbnails", ref: 0, title: "Thumbnails" };
    default:
      return { kind: "dashboard", ref: 0, title: "Dashboard" };
  }
}

// useTabLocation keeps the URL and the tab state in sync: navigating
// opens the tab, opening a tab updates the URL. Reloads restore the tab.
export function useTabLocation() {
  const location = useLocation();
  const navigate = useNavigate();

  useEffect(() => {
    const target = tabFromPath(location.pathname);
    if (target) {
      useTabsStore.getState().openTab(target);
    }
  }, [location.pathname]);

  return { navigate, location };
}

// useOpenTab opens a tab and navigates to its URL.
export function useOpenTab() {
  const navigate = useNavigate();
  return (tab: { kind: TabKind; ref: number | string; title: string }) => {
    useTabsStore.getState().openTab(tab);
    navigate(pathForTab(tab));
  };
}
