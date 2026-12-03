// Dashboard tab of the Patina-Studio: overview and quick actions.
import { useEffect, useState } from "react";

import * as api from "../../api/endpoints";
import type { Class, ObjectNode } from "../../api/types";
import { useTabsStore } from "../workspace/tabsStore";

export function DashboardTab() {
  const [classes, setClasses] = useState<Class[]>([]);
  const [roots, setRoots] = useState<ObjectNode[]>([]);
  const openTab = useTabsStore((state) => state.openTab);

  useEffect(() => {
    void api.listClasses().then(setClasses);
    void api.listRoots().then(setRoots);
  }, []);

  return (
    <div className="dashboard">
      <h2>Patina-Studio</h2>
      <div className="dashboard-cards">
        <div className="dashboard-card">
          <h3>Klassen</h3>
          <p>{classes.length} Klassen definiert</p>
          <button
            type="button"
            onClick={() => openTab({ kind: "class", title: "Neue Klasse", ref: 0 })}
          >
            Klasse anlegen
          </button>
        </div>
        <div className="dashboard-card">
          <h3>Objektbaum</h3>
          <p>{roots.length} Wurzelknoten</p>
          <button
            type="button"
            onClick={() => openTab({ kind: "object", title: "Neues Objekt", ref: 0 })}
          >
            Objekt anlegen
          </button>
        </div>
      </div>
      <p className="dashboard-hint">
        Links im Baum Klassen und Objekte wählen; Änderungen werden versioniert und können
        jederzeit wiederhergestellt werden.
      </p>
    </div>
  );
}
