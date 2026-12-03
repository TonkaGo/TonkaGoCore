// The Patina-Studio workspace: navigation on the left (content tree or
// the Verwaltungsbereich), multi-tab workspace on the right.
import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";

import { useAuthStore } from "./auth/authStore";
import { AdminTree } from "./AdminTree";
import { AssetTree } from "./tree/AssetTree";
import { DocumentTree } from "./tree/DocumentTree";
import { ObjectTree } from "./tree/ObjectTree";
import { UploadProgressModal } from "./UploadProgressModal";
import { WorkspaceTabs } from "./workspace/WorkspaceTabs";
import { useTabsStore } from "./workspace/tabsStore";

export type StudioArea = "content" | "assets" | "admin";

export function StudioLayout() {
  const user = useAuthStore((state) => state.user);
  const logout = useAuthStore((state) => state.logout);
  const openTab = useTabsStore((state) => state.openTab);
  const navigate = useNavigate();
  const [area, setArea] = useState<StudioArea>("content");

  useEffect(() => {
    openTab({ kind: "dashboard", title: "Dashboard", ref: 0 });
  }, [openTab]);

  if (!user) {
    return null;
  }

  return (
    <div className="studio">
      <header className="studio-header">
        <span className="studio-brand">Patina Studio</span>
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
            className={area === "assets" ? "area-active" : ""}
            onClick={() => setArea("assets")}
          >
            Assets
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
              <DocumentTree />
              <ObjectTree />
            </>
          )}
          {area === "assets" && <AssetTree />}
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
