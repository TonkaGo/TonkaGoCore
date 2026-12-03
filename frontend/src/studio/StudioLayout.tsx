// The Patina-Studio workspace: navigation and object tree on the left,
// multi-tab workspace on the right.
import { useEffect } from "react";
import { useNavigate } from "react-router-dom";

import { useAuthStore } from "./auth/authStore";
import { ObjectTree } from "./tree/ObjectTree";
import { WorkspaceTabs } from "./workspace/WorkspaceTabs";
import { useTabsStore } from "./workspace/tabsStore";

export function StudioLayout() {
  const user = useAuthStore((state) => state.user);
  const logout = useAuthStore((state) => state.logout);
  const openTab = useTabsStore((state) => state.openTab);
  const navigate = useNavigate();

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
          <ObjectTree />
        </aside>
        <section className="studio-workspace">
          <WorkspaceTabs />
        </section>
      </div>
    </div>
  );
}
