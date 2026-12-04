// The multi-tab workspace: tab strip on top, the active tab's content
// below. Close attempts on dirty tabs are confirmed.
import { AssetGridTab } from "../tabs/AssetGridTab";
import { AssetTab } from "../tabs/AssetTab";
import { ClassTab } from "../tabs/ClassTab";
import { DocumentTab } from "../tabs/DocumentTab";
import { DashboardTab } from "../tabs/DashboardTab";
import { LanguageTab } from "../tabs/LanguageTab";
import { ObjectGridTab } from "../tabs/ObjectGridTab";
import { ObjectTab } from "../tabs/ObjectTab";
import { SettingsTab } from "../tabs/SettingsTab";
import { ThumbnailsTab } from "../tabs/ThumbnailsTab";
import { TranslationsTab } from "../tabs/TranslationsTab";
import { UsersTab } from "../tabs/UsersTab";
import { useTabsStore } from "./tabsStore";

export function WorkspaceTabs() {
  const tabs = useTabsStore((state) => state.tabs);
  const activeKey = useTabsStore((state) => state.activeKey);
  const setActive = useTabsStore((state) => state.setActive);
  const closeTab = useTabsStore((state) => state.closeTab);

  const active = tabs.find((tab) => tab.key === activeKey);

  return (
    <div className="workspace">
      <div className="tabstrip" role="tablist">
        {tabs.map((tab) => (
          <div
            key={tab.key}
            role="tab"
            aria-selected={tab.key === activeKey}
            className={`tab ${tab.key === activeKey ? "tab-active" : ""}`}
            onClick={() => setActive(tab.key)}
          >
            <span className="tab-title">{tab.title}</span>
            {tab.dirty && (
              <span className="tab-dirty" title="Ungespeicherte Änderungen">
                ●
              </span>
            )}
            <button
              type="button"
              className="tab-close"
              aria-label={`${tab.title} schließen`}
              onClick={(event) => {
                event.stopPropagation();
                if (!closeTab(tab.key)) {
                  const confirmed = window.confirm(
                    `„${tab.title}“ hat ungespeicherte Änderungen. Trotzdem schließen?`,
                  );
                  if (confirmed) {
                    useTabsStore.getState().forceClose(tab.key);
                  }
                }
              }}
            >
              ×
            </button>
          </div>
        ))}
      </div>
      <div className="tab-content">
        {active?.kind === "dashboard" && <DashboardTab />}
        {active?.kind === "class" && <ClassTab classId={Number(active.ref)} />}
        {active?.kind === "object" && <ObjectTab objectId={Number(active.ref)} />}
        {active?.kind === "language" && <LanguageTab code={String(active.ref)} />}
        {active?.kind === "users" && <UsersTab />}
        {active?.kind === "settings" && <SettingsTab />}
        {active?.kind === "translations" && <TranslationsTab />}
        {active?.kind === "thumbnails" && <ThumbnailsTab />}
        {active?.kind === "asset" && <AssetTab assetId={Number(active.ref)} />}
        {active?.kind === "asset-grid" && <AssetGridTab />}
        {active?.kind === "object-grid" && <ObjectGridTab />}
        {active?.kind === "document" && <DocumentTab documentId={Number(active.ref)} />}
        {active?.dirty && active.kind !== "dashboard" && (
          <p className="dirty-hint">Ungespeicherte Änderungen – erst speichern.</p>
        )}
      </div>
    </div>
  );
}
