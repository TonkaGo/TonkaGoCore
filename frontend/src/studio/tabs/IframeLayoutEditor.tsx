// Iframe layout editor: renders the document preview (real site HTML +
// CSS) inside an iframe and overlays editing controls on the areas and
// bricks (same-origin). Structural changes mutate the React state; the
// iframe DOM is updated directly so no reload is needed. Speichern posts
// the draft; the iframe reload shows the persisted state.
import { useEffect, useRef, useState } from "react";


interface BrickInstance {
  id: string;
  type: string;
  data: Record<string, unknown>;
}

interface Props {
  areas: string[];
  areaData: Record<string, { bricks: BrickInstance[] }>;
  onChange: (areaData: Record<string, { bricks: BrickInstance[] }>) => void;
  previewURL: string;
  reloadKey: number;
}

interface Props {
  areas: string[];
  areaData: Record<string, { bricks: BrickInstance[] }>;
  onChange: (areaData: Record<string, { bricks: BrickInstance[] }>) => void;
  previewURL: string;
  reloadKey: number;
}

const BRICK_FIELDS: Record<string, string[]> = {
  headline: ["text"],
  richtext: ["text"],
  image: ["asset_id", "caption"],
  link: ["label", "target"],
  gallery: ["asset_ids"],
};

export function IframeLayoutEditor({ areas, areaData, onChange, previewURL, reloadKey }: Props) {
  const frameRef = useRef<HTMLIFrameElement>(null);
  const areaDataRef = useRef(areaData);
  const [selected, setSelected] = useState<{ area: string; brickID: string } | null>(null);
  const [, setClipboard] = useState<BrickInstance | null>(null);
  const [error] = useState<string | null>(null);

  areaDataRef.current = areaData;

  // Inject the editing controls into the iframe after each load.
  const inject = () => {
    const frame = frameRef.current;
    if (!frame || !frame.contentDocument) {
      return;
    }
    const doc = frame.contentDocument;
    doc.querySelectorAll<HTMLElement>(".patina-area").forEach((areaEl) => {
      const area = areaEl.getAttribute("data-area") ?? "";
      if (!areas.includes(area)) {
        return;
      }
      if (areaEl.querySelector(".patina-toolbar")) {
        return;
      }
      const toolbar = doc.createElement("div");
      toolbar.className = "patina-toolbar";
      toolbar.style.cssText = "display:flex;gap:4px;flex-wrap:wrap;margin:0 0 8px;";
      for (const type of Object.keys(BRICK_FIELDS)) {
        const button = doc.createElement("button");
        button.textContent = `+ ${type}`;
        button.type = "button";
        button.style.cssText = "font-size:11px;padding:2px 6px;cursor:pointer;";
        button.addEventListener("click", () => addBrick(area, type));
        toolbar.appendChild(button);
      }
      if (clipboardRef.current) {
        const paste = doc.createElement("button");
        paste.textContent = "Einfügen";
        paste.style.cssText = "font-size:11px;padding:2px 6px;cursor:pointer;";
        paste.addEventListener("click", () => pasteBrick(area));
        toolbar.appendChild(paste);
      }
      areaEl.insertBefore(toolbar, areaEl.firstChild);

      const bricks = bricksOf(area);
      const brickEls = Array.from(areaEl.querySelectorAll<HTMLElement>(":scope > .patina-brick"));
      brickEls.forEach((brickEl, index) => {
        const brick = bricks[index];
        if (!brick) {
          return;
        }
        brickEl.draggable = true;
        brickEl.addEventListener("dragstart", (event) => {
          event.dataTransfer?.setData("text/patina-brick-index", String(index));
        });
        brickEl.addEventListener("dragover", (event) => event.preventDefault());
        brickEl.addEventListener("drop", (event) => {
          event.preventDefault();
          const from = Number(event.dataTransfer?.getData("text/patina-brick-index"));
          if (!Number.isNaN(from) && from !== index) {
            reorder(area, from, index);
          }
        });

        const controls = doc.createElement("div");
        controls.className = "patina-brick-controls";
        controls.style.cssText = "display:flex;gap:4px;margin-bottom:4px;";
        const button = (label: string, handler: () => void) => {
          const element = doc.createElement("button");
          element.textContent = label;
          element.type = "button";
          element.style.cssText = "font-size:10px;padding:1px 5px;cursor:pointer;";
          element.addEventListener("click", handler);
          controls.appendChild(element);
        };
        button("↑", () => moveBrick(area, index, -1));
        button("↓", () => moveBrick(area, index, 1));
        button("✂ Ausschneiden", () => cutBrick(area, brick.id));
        button("📋 Kopieren", () => copyBrick(area, brick.id));
        button("🗑 Entfernen", () => removeBrick(area, brick.id));
        button("✎ Bearbeiten", () => {
          setSelected({ area, brickID: brick.id });
        });
        brickEl.insertBefore(controls, brickEl.firstChild);

        // Inline inputs for the brick fields.
        for (const field of BRICK_FIELDS[brick.type] ?? []) {
          const input = doc.createElement("input");
          input.value = String(brick.data[field] ?? "");
          input.placeholder = field;
          input.style.cssText = "display:block;width:100%;margin-top:4px;font-size:12px;";
          input.addEventListener("input", () => patchBrick(area, brick.id, field, input.value));
          brickEl.appendChild(input);
        }
      });
    });
  };

  const bricksOf = (area: string): BrickInstance[] => areaDataRef.current[`areas:${area}`]?.bricks ?? [];

  const write = (area: string, bricks: BrickInstance[]) => {
    const next = { ...areaDataRef.current, [`areas:${area}`]: { bricks } };
    areaDataRef.current = next;
    onChange(next);
  };

  const addBrick = (area: string, type: string) => {
    const instance: BrickInstance = { id: `b${Date.now()}${Math.floor(Math.random() * 1000)}`, type, data: {} };
    write(area, [...bricksOf(area), instance]);
    // Append the brick element directly into the iframe area.
    const areaEl = frameRef.current?.contentDocument?.querySelector<HTMLElement>(`.patina-area[data-area="${area}"]`);
    if (areaEl) {
      const brickEl = areaEl.ownerDocument.createElement("div");
      brickEl.className = "patina-brick";
      brickEl.setAttribute("data-brick", type);
      brickEl.innerHTML = `<p class="patina-empty">Neuer Brick „${type}“ — Bearbeiten öffnet die Felder.</p>`;
      areaEl.appendChild(brickEl);
      inject();
    }
  };

  const removeBrick = (area: string, brickID: string) => {
    const index = bricksOf(area).findIndex((brick) => brick.id === brickID);
    write(area, bricksOf(area).filter((brick) => brick.id !== brickID));
    frameRef.current?.contentDocument
      ?.querySelectorAll<HTMLElement>(`.patina-area[data-area="${area}"] > .patina-brick`)[index]
      ?.remove();
    frameRef.current?.contentDocument?.querySelectorAll(".patina-toolbar").forEach((el) => el.remove());
    inject();
  };

  const moveBrick = (area: string, index: number, direction: -1 | 1) => {
    const bricks = [...bricksOf(area)];
    const target = index + direction;
    if (target < 0 || target >= bricks.length) {
      return;
    }
    [bricks[index], bricks[target]] = [bricks[target], bricks[index]];
    write(area, bricks);
    const areaEl = frameRef.current?.contentDocument?.querySelector<HTMLElement>(`.patina-area[data-area="${area}"]`);
    if (areaEl) {
      const brickEls = Array.from(areaEl.querySelectorAll<HTMLElement>(":scope > .patina-brick"));
      const reference = brickEls[target + (direction === -1 ? -1 : 1)];
      const moving = brickEls[index];
      if (reference) {
        areaEl.insertBefore(moving, direction === -1 ? reference : reference.nextSibling);
      }
    }
    frameRef.current?.contentDocument?.querySelectorAll(".patina-toolbar").forEach((el) => el.remove());
    inject();
  };

  const reorder = (area: string, from: number, to: number) => {
    const bricks = [...bricksOf(area)];
    if (to < 0 || to >= bricks.length) {
      return;
    }
    const [moved] = bricks.splice(from, 1);
    bricks.splice(to, 0, moved);
    write(area, bricks);
    const areaEl = frameRef.current?.contentDocument?.querySelector<HTMLElement>(`.patina-area[data-area="${area}"]`);
    if (areaEl) {
      const brickEls = Array.from(areaEl.querySelectorAll<HTMLElement>(":scope > .patina-brick"));
      const moving = brickEls[from];
      const reference = brickEls[to];
      if (from < to) {
        areaEl.insertBefore(moving, reference.nextSibling);
      } else {
        areaEl.insertBefore(moving, reference);
      }
    }
    frameRef.current?.contentDocument?.querySelectorAll(".patina-toolbar").forEach((el) => el.remove());
    inject();
  };

  const cutBrick = (area: string, brickID: string) => {
    const brick = bricksOf(area).find((candidate) => candidate.id === brickID);
    if (brick) {
      clipboardRef.current = { ...brick, id: `b${Date.now()}${Math.floor(Math.random() * 1000)}` };
      setClipboard(clipboardRef.current);
      removeBrick(area, brickID);
    }
  };

  const copyBrick = (area: string, brickID: string) => {
    const brick = bricksOf(area).find((candidate) => candidate.id === brickID);
    if (brick) {
      clipboardRef.current = { ...brick, id: `b${Date.now()}${Math.floor(Math.random() * 1000)}` };
      setClipboard(clipboardRef.current);
    }
  };

  const pasteBrick = (area: string) => {
    const brick = clipboardRef.current;
    if (!brick) {
      return;
    }
    write(area, [...bricksOf(area), brick]);
    clipboardRef.current = null;
    setClipboard(null);
    reloadFrame();
  };

  const patchBrick = (area: string, brickID: string, field: string, value: string) => {
    write(
      area,
      bricksOf(area).map((brick) =>
        brick.id === brickID ? { ...brick, data: { ...brick.data, [field]: value } } : brick,
      ),
    );
  };

  const clipboardRef = useRef<BrickInstance | null>(null);

  const reloadFrame = () => {
    const frame = frameRef.current;
    if (frame) {
      frame.src = `${previewURL}${previewURL.includes("?") ? "&" : "?"}r=${Date.now()}`;
    }
  };

  useEffect(() => {
    const frame = frameRef.current;
    if (!frame) {
      return;
    }
    const onLoad = () => inject();
    frame.addEventListener("load", onLoad);
    return () => frame.removeEventListener("load", onLoad);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [previewURL, reloadKey]);

  return (
    <div className="iframe-editor">
      {error && <p role="alert">{error}</p>}
      <iframe
        ref={frameRef}
        src={`${previewURL}${previewURL.includes("?") ? "&" : "?"}r=${reloadKey}`}
        title="Layout-Bearbeitung"
        className="layout-frame"
      />
      {selected && (
        <div className="selected-hint">
          Brick „{selected.brickID}“ in Area „{selected.area}“ ausgewählt — Felder direkt im Layout bearbeiten.
        </div>
      )}
    </div>
  );
}
