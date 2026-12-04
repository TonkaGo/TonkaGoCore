// Studio event stream (SSE): the layout subscribes once per session and
// translates element events into the existing tree-changed event, so
// every open client refreshes its trees live (ReferenceCMS-style updates).
import { useEffect } from "react";

interface StudioEvent {
  type: string;
  kind?: string;
  id?: number;
}

export function useStudioEvents(enabled: boolean): void {
  useEffect(() => {
    if (!enabled) {
      return;
    }
    const source = new EventSource("/admin/api/v1/events");
    source.onmessage = (message) => {
      try {
        const event = JSON.parse(message.data) as StudioEvent;
        // Element mutations refresh the trees; job progress is
        // consumed later by job UIs.
        if (event.kind) {
          window.dispatchEvent(new CustomEvent("tonkago:tree-changed"));
        }
      } catch {
        // Malformed line: ignore.
      }
    };
    return () => source.close();
  }, [enabled]);
}
