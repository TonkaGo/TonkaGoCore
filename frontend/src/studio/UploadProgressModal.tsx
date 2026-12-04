// Upload progress modal for the asset drag & drop uploads.
import { useEffect, useState } from "react";

interface UploadEntry {
  file: string;
  status: "pending" | "done" | "error";
  message?: string;
}

export function UploadProgressModal() {
  const [open, setOpen] = useState(false);
  const [entries, setEntries] = useState<UploadEntry[]>([]);

  useEffect(() => {
    const onStart = (event: Event) => {
      const detail = (event as CustomEvent<{ files: string[] }>).detail;
      setEntries(detail.files.map((file) => ({ file, status: "pending" as const })));
      setOpen(true);
    };
    const onProgress = (event: Event) => {
      const detail = (event as CustomEvent<{ file: string; status: "done" | "error"; message?: string }>).detail;
      setEntries((current) =>
        current.map((entry) =>
          entry.file === detail.file
            ? { ...entry, status: detail.status, message: detail.message }
            : entry,
        ),
      );
    };
    const onFinished = () => {
      // Keep the modal open so the user sees the final state.
    };
    window.addEventListener("tonkago:upload-start", onStart);
    window.addEventListener("tonkago:upload-progress", onProgress);
    window.addEventListener("tonkago:upload-finished", onFinished);
    return () => {
      window.removeEventListener("tonkago:upload-start", onStart);
      window.removeEventListener("tonkago:upload-progress", onProgress);
      window.removeEventListener("tonkago:upload-finished", onFinished);
    };
  }, []);

  if (!open) {
    return null;
  }

  const doneCount = entries.filter((entry) => entry.status !== "pending").length;

  return (
    <div className="upload-modal-backdrop">
      <div className="upload-modal">
        <h3>Upload</h3>
        <p className="hint">
          {doneCount} von {entries.length} Dateien
        </p>
        <ul>
          {entries.map((entry) => (
            <li key={entry.file}>
              {entry.status === "done" && <span className="upload-done">✓</span>}
              {entry.status === "error" && <span className="upload-error">✕</span>}
              {entry.status === "pending" && <span className="upload-pending">…</span>}
              {" "}
              {entry.file}
              {entry.message && <span className="upload-error"> — {entry.message}</span>}
            </li>
          ))}
        </ul>
        <div className="actions">
          <button
            type="button"
            disabled={doneCount < entries.length}
            onClick={() => {
              setOpen(false);
              setEntries([]);
            }}
          >
            Schließen
          </button>
        </div>
      </div>
    </div>
  );
}
