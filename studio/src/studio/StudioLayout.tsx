// The TonkaGo-Studio workspace: navigation on the left (content tree or
// the Verwaltungsbereich), multi-tab workspace on the right.
import { useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";

import { useAuthStore } from "./auth/authStore";
import { AdminTree } from "./AdminTree";
import { AssetTree } from "./tree/AssetTree";
import { DocumentTree } from "./tree/DocumentTree";
import { ObjectTree } from "./tree/ObjectTree";
import { useSidebarSearch } from "./tree/sidebarSearch";
import { useStudioEvents } from "./useStudioEvents";
import { UploadProgressModal } from "./UploadProgressModal";
import { WorkspaceTabs } from "./workspace/WorkspaceTabs";
import { tabFromPath, useTabLocation } from "./workspace/tabRoutes";
import { type TabKind } from "./workspace/tabsStore";

export type StudioArea = "content" | "admin";

// Kinds that live in the Verwaltungsbereich.
const adminKinds: TabKind[] = [
  "class",
  "language",
  "users",
  "settings",
  "translations",
  "thumbnails",
];

export function StudioLayout() {
  const user = useAuthStore((state) => state.user);
  const logout = useAuthStore((state) => state.logout);
  const navigate = useNavigate();
  const location = useLocation();
  const [area, setArea] = useState<StudioArea>("content");
  const query = useSidebarSearch((state) => state.query);
  const setQuery = useSidebarSearch((state) => state.setQuery);
  // Live updates: element events from the server refresh the trees.
  useStudioEvents(user !== null);

  // Every tab has its own URL: navigating opens the tab, a reload
  // restores it (and the matching area) from the path.
  useTabLocation();
  useEffect(() => {
    const target = tabFromPath(location.pathname);
    if (target && adminKinds.includes(target.kind)) {
      setArea("admin");
    }
  }, [location.pathname]);

  if (!user) {
    return null;
  }

  return (
    <div className="studio">
      <header className="studio-header">
        <img
          className="studio-brand"
          src={`${import.meta.env.BASE_URL}favicon-96x96.png`}
          alt="TonkaGo Studio"
        />
        <nav className="studio-areas">
          <button
            type="button"
            className={area === "content" ? "area-active" : ""}
            onClick={() => setArea("content")}
          >
            Inhalte
          </button>
          <button
            type="button"
            className={area === "admin" ? "area-active" : ""}
            onClick={() => setArea("admin")}
          >
            Verwaltung
          </button>
        </nav>
        <span className="studio-user">
          {user.display_name} ({user.username})
        </span>
        <button
          type="button"
          onClick={() => {
            void logout().then(() => navigate("/login", { replace: true }));
          }}
        >
          Abmelden
        </button>
      </header>
      <div className="studio-body">
        <aside className="studio-tree">
          {area === "content" && (
            <>
              <input
                type="search"
                className="tree-search"
                placeholder="Suchen …"
                value={query}
                onChange={(event) => setQuery(event.target.value)}
              />
              <DocumentTree />
              <AssetTree />
              <ObjectTree />
            </>
          )}
          {area === "admin" && <AdminTree />}
        </aside>
        <section className="studio-workspace">
          <WorkspaceTabs />
        </section>
      </div>
      <UploadProgressModal />
    </div>
  );
}
