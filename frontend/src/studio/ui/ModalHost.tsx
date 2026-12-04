// ModalHost renders the dialogs queued by uiAlert/uiConfirm/uiPrompt
// (dialogs.ts) one after another; mounted once at the app root.
import { useEffect, useRef, useState } from "react";

import { useDialogStore, type DialogSpec } from "./dialogs";

export function ModalHost() {
  const queue = useDialogStore((state) => state.queue);
  const current = queue[0] ?? null;

  if (!current) {
    return null;
  }
  return <DialogModal key={current.id} spec={current} />;
}

function DialogModal({ spec }: { spec: DialogSpec }) {
  const [value, setValue] = useState(spec.defaultValue ?? "");
  const inputRef = useRef<HTMLInputElement>(null);

  const finish = (result: string | boolean | null) => {
    spec.resolve(result);
    useDialogStore.setState((state) => ({ queue: state.queue.filter((entry) => entry.id !== spec.id) }));
  };

  useEffect(() => {
    if (spec.kind === "prompt") {
      inputRef.current?.focus();
      inputRef.current?.select();
    }
  }, [spec.kind]);

  // Escape cancels; Enter confirms (prompt submits the input value).
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        finish(spec.kind === "confirm" ? false : null);
      } else if (event.key === "Enter") {
        event.preventDefault();
        if (spec.kind === "confirm") {
          finish(true);
        } else if (spec.kind === "prompt") {
          finish(value);
        }
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [spec.kind, value]);

  const confirmLabel = spec.confirmLabel ?? (spec.kind === "alert" ? "OK" : "OK");
  const cancelLabel = spec.cancelLabel ?? "Abbrechen";
  const danger = spec.danger ?? false;

  return (
    <div className="modal-overlay" onMouseDown={() => finish(spec.kind === "confirm" ? false : null)}>
      <div
        className={`modal-card ${danger ? "modal-danger" : ""}`}
        role="dialog"
        aria-modal="true"
        onMouseDown={(event) => event.stopPropagation()}
      >
        {spec.title && <h3 className="modal-title">{spec.title}</h3>}
        <p className="modal-message">{spec.message}</p>
        {spec.kind === "prompt" && (
          <input
            ref={inputRef}
            className="modal-input"
            value={value}
            onChange={(event) => setValue(event.target.value)}
          />
        )}
        <div className="modal-actions">
          {spec.kind !== "alert" && (
            <button type="button" onClick={() => finish(spec.kind === "confirm" ? false : null)}>
              {cancelLabel}
            </button>
          )}
          <button
            type="button"
            className={danger ? "modal-confirm-danger" : "modal-confirm"}
            onClick={() => finish(spec.kind === "confirm" ? true : spec.kind === "prompt" ? value : true)}
          >
            {confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}
