// Upload progress modal for the asset drag & drop uploads. When every
// upload succeeded the modal closes itself shortly after the last file
// (errors stay visible until the user closes the modal).
import { useEffect, useState } from "react";

interface UploadEntry {
  file: string;
  status: "pending" | "done" | "error";
  message?: string;
}

export function UploadProgressModal() {
  const [open, setOpen] = useState(false);
  const [entries, setEntries] = useState<UploadEntry[]>([]);
  const [finished, setFinished] = useState(false);

  useEffect(() => {
    const onStart = (event: Event) => {
      const detail = (event as CustomEvent<{ files: string[] }>).detail;
      setFinished(false);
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
      setFinished(true);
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

  // Auto-close once every upload is done and no errors need attention.
  useEffect(() => {
    if (!finished || entries.length === 0) {
      return;
    }
    const allDone = entries.every((entry) => entry.status !== "pending");
    const hasError = entries.some((entry) => entry.status === "error");
    if (!allDone || hasError) {
      return;
    }
    const timer = window.setTimeout(() => {
      setOpen(false);
      setEntries([]);
      setFinished(false);
    }, 1200);
    return () => window.clearTimeout(timer);
  }, [entries, finished]);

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
