// The multi-tab workspace header: one tab strip with dirty markers and
// close buttons.
import { useTabsStore } from "./tabsStore";

export function WorkspaceTabs() {
  const tabs = useTabsStore((state) => state.tabs);
  const activeKey = useTabsStore((state) => state.activeKey);
  const setActive = useTabsStore((state) => state.setActive);
  const closeTab = useTabsStore((state) => state.closeTab);

  return (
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
          {tab.dirty && <span className="tab-dirty" title="Ungespeicherte Änderungen">●</span>}
          <button
            type="button"
            className="tab-close"
            aria-label={`${tab.title} schließen`}
            onClick={(event) => {
              event.stopPropagation();
              closeTab(tab.key);
            }}
          >
            ×
          </button>
        </div>
      ))}
    </div>
  );
}
