// Iframe layout editor: renders the document preview (real site HTML +
// CSS) inside an iframe and overlays editing controls on the areas and
// bricks (same-origin). Structural changes mutate the React state; the
// iframe DOM is updated directly so no reload is needed. Speichern posts
// the draft; the iframe reload shows the persisted state.
//
// Bricks are identified by data-brick-id on the DOM element, so the
// injected controls never hold stale positional closures: every handler
// resolves the brick by id at event time, and inject() only processes
// elements that have not been decorated yet.
import { useEffect, useRef, useState } from "react";

interface BrickInstance {
  id: string;
  type: string;
  data: Record<string, unknown>;
}

// BrickField mirrors the manifest field of a brick extension.
export interface BrickField {
  name: string;
  label?: string;
  type: string;
}

// BrickTypeView is one registered brick type as served by GET /bricks.
export interface BrickTypeView {
  key: string;
  label: string;
  description?: string;
  fields: BrickField[];
}

interface Props {
  areas: string[];
  areaData: Record<string, { bricks: BrickInstance[] }>;
  onChange: (areaData: Record<string, { bricks: BrickInstance[] }>) => void;
  onEditableChange: (name: string, type: string, patch: Record<string, unknown>) => void;
  previewURL: string;
  reloadKey: number;
  brickTypes: BrickTypeView[];
}

// isImageDrag reports whether the drag carries an image asset (folders
// and non-image files are not valid image drops).
const isImageDrag = (event: DragEvent): boolean => {
  const data = event.dataTransfer;
  if (!data || !data.types.includes("text/patina-asset")) {
    return false;
  }
  const mime = data.getData("text/patina-asset-mime");
  return mime === "" || mime.startsWith("image/");
};

export function IframeLayoutEditor({ areas, areaData, onChange, onEditableChange, previewURL, reloadKey, brickTypes }: Props) {
  const frameRef = useRef<HTMLIFrameElement>(null);
  const areaDataRef = useRef(areaData);
  const clipboardRef = useRef<BrickInstance | null>(null);
  const [selected, setSelected] = useState<{ area: string; brickID: string } | null>(null);
  const [clipboard, setClipboard] = useState<BrickInstance | null>(null);

  areaDataRef.current = areaData;

  // Brick field metadata comes from the loaded extension registry; the
  // first asset field of a brick is the drop target for asset drags.
  const fieldsOf = (type: string): BrickField[] => brickTypes.find((brick) => brick.key === type)?.fields ?? [];
  const assetFieldOf = (type: string): string | null =>
    fieldsOf(type).find((field) => field.type === "asset")?.name ?? null;

  const bricksOf = (area: string): BrickInstance[] => areaDataRef.current[`areas:${area}`]?.bricks ?? [];

  const write = (area: string, bricks: BrickInstance[]) => {
    const next = { ...areaDataRef.current, [`areas:${area}`]: { bricks } };
    areaDataRef.current = next;
    onChange(next);
  };

  const newBrickID = () => `b${Date.now()}${Math.floor(Math.random() * 1000)}`;

  const brickElOf = (area: string, brickID: string): HTMLElement | null =>
    frameRef.current?.contentDocument?.querySelector<HTMLElement>(
      `.patina-area[data-area="${area}"] > .patina-brick[data-brick-id="${brickID}"]`,
    ) ?? null;

  const areaElOf = (area: string): HTMLElement | null =>
    frameRef.current?.contentDocument?.querySelector<HTMLElement>(`.patina-area[data-area="${area}"]`) ?? null;

  // --- structural operations (state + iframe DOM, brick-id based) ---

  const addBrick = (area: string, type: string) => {
    const instance: BrickInstance = { id: newBrickID(), type, data: {} };
    write(area, [...bricksOf(area), instance]);
    const areaEl = areaElOf(area);
    if (areaEl) {
      const brickEl = areaEl.ownerDocument.createElement("div");
      brickEl.className = "patina-brick";
      brickEl.setAttribute("data-brick", type);
      brickEl.setAttribute("data-brick-id", instance.id);
      brickEl.innerHTML = `<p class="patina-empty">Neuer Brick „${type}“ — Felder unten ausfüllen.</p>`;
      areaEl.appendChild(brickEl);
      injectBrick(areaEl, instance);
    }
  };

  const pasteBrick = (area: string) => {
    const brick = clipboardRef.current;
    if (!brick) {
      return;
    }
    const instance: BrickInstance = { ...brick, id: newBrickID() };
    write(area, [...bricksOf(area), instance]);
    clipboardRef.current = null;
    setClipboard(null);
    const areaEl = areaElOf(area);
    if (areaEl) {
      const brickEl = areaEl.ownerDocument.createElement("div");
      brickEl.className = "patina-brick";
      brickEl.setAttribute("data-brick", instance.type);
      brickEl.setAttribute("data-brick-id", instance.id);
      areaEl.appendChild(brickEl);
      injectBrick(areaEl, instance);
    }
  };

  const removeBrick = (area: string, brickID: string) => {
    write(
      area,
      bricksOf(area).filter((brick) => brick.id !== brickID),
    );
    brickElOf(area, brickID)?.remove();
    if (selected?.brickID === brickID) {
      setSelected(null);
    }
  };

  const moveBrick = (area: string, brickID: string, direction: -1 | 1) => {
    const bricks = [...bricksOf(area)];
    const index = bricks.findIndex((brick) => brick.id === brickID);
    const target = index + direction;
    if (index < 0 || target < 0 || target >= bricks.length) {
      return;
    }
    const otherID = bricks[target].id;
    [bricks[index], bricks[target]] = [bricks[target], bricks[index]];
    write(area, bricks);
    const moving = brickElOf(area, brickID);
    const other = brickElOf(area, otherID);
    if (moving && other) {
      if (direction === -1) {
        other.parentNode?.insertBefore(moving, other);
      } else {
        other.parentNode?.insertBefore(moving, other.nextSibling);
      }
    }
  };

  const reorder = (area: string, fromID: string, toID: string) => {
    if (fromID === toID) {
      return;
    }
    const bricks = [...bricksOf(area)];
    const from = bricks.findIndex((brick) => brick.id === fromID);
    const to = bricks.findIndex((brick) => brick.id === toID);
    if (from < 0 || to < 0) {
      return;
    }
    const [moved] = bricks.splice(from, 1);
    bricks.splice(to, 0, moved);
    write(area, bricks);
    const moving = brickElOf(area, fromID);
    const reference = brickElOf(area, toID);
    if (moving && reference) {
      if (from < to) {
        reference.parentNode?.insertBefore(moving, reference.nextSibling);
      } else {
        reference.parentNode?.insertBefore(moving, reference);
      }
    }
  };

  const cutBrick = (area: string, brickID: string) => {
    const brick = bricksOf(area).find((candidate) => candidate.id === brickID);
    if (brick) {
      const copy: BrickInstance = { ...brick, id: newBrickID() };
      clipboardRef.current = copy;
      setClipboard(copy);
      removeBrick(area, brickID);
    }
  };

  const copyBrick = (area: string, brickID: string) => {
    const brick = bricksOf(area).find((candidate) => candidate.id === brickID);
    if (brick) {
      const copy: BrickInstance = { ...brick, id: newBrickID() };
      clipboardRef.current = copy;
      setClipboard(copy);
    }
  };

  const patchBrick = (area: string, brickID: string, field: string, value: string) => {
    write(
      area,
      bricksOf(area).map((brick) =>
        brick.id === brickID ? { ...brick, data: { ...brick.data, [field]: value } } : brick,
      ),
    );
    // Drop the "Neuer Brick" placeholder as soon as content is typed.
    const brickEl = brickElOf(area, brickID);
    brickEl?.querySelectorAll(".patina-empty").forEach((el) => el.remove());
  };

  // dropAssetOnBrick handles an asset dragged from the asset tree onto
  // a brick with an asset field: set the field and show the image
  // immediately.
  const dropAssetOnBrick = (area: string, brickID: string, brickType: string, assetID: string) => {
    const id = String(Number(assetID));
    const assetField = assetFieldOf(brickType);
    if (!id || id === "NaN" || !assetField) {
      return;
    }
    patchBrick(area, brickID, assetField, id);
    const brickEl = brickElOf(area, brickID);
    if (!brickEl) {
      return;
    }
    // Replace any rendered image or empty hint with the dropped asset.
    brickEl.querySelectorAll("img, .patina-empty").forEach((el) => el.remove());
    const img = brickEl.ownerDocument.createElement("img");
    img.src = `/admin/api/v1/assets/${encodeURIComponent(id)}/content`;
    img.alt = "";
    img.style.cssText = "max-width:100%;display:block;";
    const controls = brickEl.querySelector(".patina-brick-controls");
    if (controls && controls.nextSibling) {
      brickEl.insertBefore(img, controls.nextSibling);
    } else {
      brickEl.prepend(img);
    }
    const input = brickEl.querySelector<HTMLInputElement>(`input[data-field="${assetField}"]`);
    if (input) {
      input.value = id;
    }
  };

  // --- injection ---
  // injectBrick attaches controls and field inputs to one brick element.
  const injectBrick = (areaEl: HTMLElement, brick: BrickInstance) => {
    const doc = areaEl.ownerDocument;
    const area = areaEl.getAttribute("data-area") ?? "";
    const brickEl = areaEl.querySelector<HTMLElement>(`:scope > .patina-brick[data-brick-id="${brick.id}"]`);
    if (!brickEl) {
      return;
    }

    brickEl.draggable = true;
    brickEl.addEventListener("dragstart", (event) => {
      event.dataTransfer?.setData("text/patina-brick-id", brick.id);
    });
    const acceptsAsset = assetFieldOf(brick.type) !== null;
    brickEl.addEventListener("dragover", (event) => {
      event.preventDefault();
      if (acceptsAsset && isImageDrag(event)) {
        brickEl.style.outline = "2px dashed #4a7c8f";
      }
    });
    brickEl.addEventListener("dragleave", () => {
      brickEl.style.outline = "";
    });
    brickEl.addEventListener("drop", (event) => {
      event.preventDefault();
      brickEl.style.outline = "";
      const assetID = event.dataTransfer?.getData("text/patina-asset");
      if (assetID && acceptsAsset && isImageDrag(event)) {
        dropAssetOnBrick(area, brick.id, brick.type, assetID);
        return;
      }
      const fromID = event.dataTransfer?.getData("text/patina-brick-id");
      if (fromID) {
        reorder(area, fromID, brick.id);
      }
    });

    const controls = doc.createElement("div");
    controls.className = "patina-brick-controls";
    controls.style.cssText = "display:flex;gap:4px;margin-bottom:4px;flex-wrap:wrap;";
    const button = (label: string, handler: () => void) => {
      const element = doc.createElement("button");
      element.textContent = label;
      element.type = "button";
      element.style.cssText = "font-size:10px;padding:1px 5px;cursor:pointer;";
      element.addEventListener("click", handler);
      controls.appendChild(element);
    };
    button("↑", () => moveBrick(area, brick.id, -1));
    button("↓", () => moveBrick(area, brick.id, 1));
    button("✂ Ausschneiden", () => cutBrick(area, brick.id));
    button("📋 Kopieren", () => copyBrick(area, brick.id));
    button("🗑 Entfernen", () => removeBrick(area, brick.id));
    button("✎ Bearbeiten", () => setSelected({ area, brickID: brick.id }));
    brickEl.insertBefore(controls, brickEl.firstChild);

    // Inline inputs for the brick fields, driven by the extension
    // manifest (textarea/wysiwyg get a textarea, everything else an
    // input).
    for (const field of fieldsOf(brick.type)) {
      const isMultiline = field.type === "textarea" || field.type === "wysiwyg";
      let widget: HTMLInputElement | HTMLTextAreaElement;
      if (isMultiline) {
        const textarea = doc.createElement("textarea");
        textarea.value = String(brick.data[field.name] ?? "");
        widget = textarea;
      } else {
        const input = doc.createElement("input");
        input.value = String(brick.data[field.name] ?? "");
        widget = input;
      }
      widget.placeholder = field.label || field.name;
      widget.setAttribute("data-field", field.name);
      widget.style.cssText = "display:block;width:100%;margin-top:4px;font-size:12px;";
      if (isMultiline) {
        (widget as HTMLTextAreaElement).rows = 3;
      }
      widget.addEventListener("input", () => patchBrick(area, brick.id, field.name, widget.value));
      brickEl.appendChild(widget);
    }
  };

  // injectEditable attaches an input (or drop target) to one template
  // placed editable marker.
  const injectEditable = (doc: Document, marker: HTMLElement) => {
    const name = marker.getAttribute("data-patina-editable") ?? "";
    const kind = marker.getAttribute("data-patina-type") ?? "input";
    const value = marker.getAttribute("data-patina-value") ?? "";
    const placeholder = marker.getAttribute("data-patina-placeholder") ?? name;

    if (kind === "image") {
      // Drop target: an asset dragged from the tree sets asset_id and
      // shows the picture inside the marker.
      marker.style.display = "inline-block";
      marker.addEventListener("dragover", (event) => {
        event.preventDefault();
        if (isImageDrag(event)) {
          marker.style.outline = "2px dashed #4a7c8f";
        }
      });
      marker.addEventListener("dragleave", () => {
        marker.style.outline = "";
      });
      marker.addEventListener("drop", (event) => {
        event.preventDefault();
        marker.style.outline = "";
        const assetID = event.dataTransfer?.getData("text/patina-asset");
        const id = assetID ? String(Number(assetID)) : "";
        if (!id || id === "NaN" || !isImageDrag(event)) {
          return;
        }
        onEditableChange(name, "image", { asset_id: id });
        marker.setAttribute("data-patina-value", id);
        marker.querySelectorAll("img, .patina-empty").forEach((el) => el.remove());
        const img = doc.createElement("img");
        img.src = `/admin/api/v1/assets/${encodeURIComponent(id)}/content`;
        img.alt = "";
        img.style.cssText = "max-width:100%;display:block;";
        marker.appendChild(img);
      });
      return;
    }

    if (kind === "select") {
      // The marker already renders a native select; changes patch the
      // stored value directly.
      const select = marker.querySelector("select");
      select?.addEventListener("change", () => {
        marker.setAttribute("data-patina-value", select.value);
        onEditableChange(name, "select", { text: select.value });
      });
      return;
    }

    // Text widgets: input for one-line, textarea for multiline.
    const isMultiline = kind === "textarea" || kind === "wysiwyg";
    let widget: HTMLInputElement | HTMLTextAreaElement;
    if (isMultiline) {
      const textarea = doc.createElement("textarea");
      textarea.value = value;
      textarea.rows = 3;
      widget = textarea;
    } else {
      const input = doc.createElement("input");
      input.value = value;
      widget = input;
    }
    widget.placeholder = placeholder;
    widget.setAttribute("data-patina-field", name);
    widget.style.cssText = "display:block;width:100%;margin-top:4px;font-size:13px;";
    widget.addEventListener("input", () => {
      marker.setAttribute("data-patina-value", widget.value);
      onEditableChange(name, kind, { text: widget.value });
    });
    marker.parentNode?.insertBefore(widget, marker.nextSibling);
  };

  // inject decorates the rendered areas: one "+" toolbar with a brick
  // popup menu per area, controls on every brick element, and inputs
  // on every template placed editable marker. Safe to call repeatedly.
  const inject = () => {
    const doc = frameRef.current?.contentDocument;
    if (!doc) {
      return;
    }
    doc.querySelectorAll<HTMLElement>(".patina-area").forEach((areaEl) => {
      const area = areaEl.getAttribute("data-area") ?? "";
      if (!areas.includes(area)) {
        return;
      }
      if (!areaEl.querySelector(":scope > .patina-toolbar")) {
        const toolbar = doc.createElement("div");
        toolbar.className = "patina-toolbar";
        toolbar.style.cssText = "display:flex;gap:4px;flex-wrap:wrap;margin:0 0 8px;";
        // One "+" button with a popup menu of the registered bricks.
        const plus = doc.createElement("button");
        plus.textContent = "+ Brick";
        plus.type = "button";
        plus.style.cssText = "font-size:11px;padding:2px 8px;cursor:pointer;";
        plus.addEventListener("click", () => {
          const existing = areaEl.querySelector(".patina-brick-menu");
          if (existing) {
            existing.remove();
            return;
          }
          const menu = doc.createElement("div");
          menu.className = "patina-brick-menu";
          menu.style.cssText =
            "position:absolute;z-index:50;background:#fff;border:1px solid #cbd5d5;border-radius:6px;box-shadow:0 8px 24px rgba(0,0,0,0.18);padding:4px;min-width:220px;max-height:280px;overflow:auto;";
          const host = areaEl.closest<HTMLElement>("[data-area]") ?? areaEl;
          host.style.position = "relative";
          const rect = plus.getBoundingClientRect();
          const hostRect = host.getBoundingClientRect();
          menu.style.left = `${rect.left - hostRect.left}px`;
          menu.style.top = `${rect.bottom - hostRect.top + 4}px`;
          for (const brickType of brickTypes) {
            const item = doc.createElement("button");
            item.type = "button";
            item.style.cssText =
              "display:block;width:100%;text-align:left;padding:6px 10px;border:0;background:none;cursor:pointer;font-size:12px;border-radius:4px;";
            item.innerHTML = `<strong>${brickType.label || brickType.key}</strong>${brickType.description ? `<br><span style="color:#6b7a7a">${brickType.description}</span>` : ""}`;
            item.addEventListener("mouseenter", () => {
              item.style.background = "#eef4f4";
            });
            item.addEventListener("mouseleave", () => {
              item.style.background = "none";
            });
            item.addEventListener("click", () => {
              menu.remove();
              addBrick(area, brickType.key);
            });
            menu.appendChild(item);
          }
          host.appendChild(menu);
          const dismiss = (event: Event) => {
            if (!menu.contains(event.target as Node) && event.target !== plus) {
              menu.remove();
              doc.removeEventListener("click", dismiss, true);
            }
          };
          setTimeout(() => doc.addEventListener("click", dismiss, true), 0);
        });
        toolbar.appendChild(plus);
        if (clipboardRef.current) {
          const paste = doc.createElement("button");
          paste.textContent = "Einfügen";
          paste.style.cssText = "font-size:11px;padding:2px 6px;cursor:pointer;";
          paste.addEventListener("click", () => pasteBrick(area));
          toolbar.appendChild(paste);
        }
        areaEl.insertBefore(toolbar, areaEl.firstChild);
      }
      // Decorate brick elements that have no id yet (server-rendered
      // ones), matching them to the state by position.
      const bricks = bricksOf(area);
      const brickEls = Array.from(areaEl.querySelectorAll<HTMLElement>(":scope > .patina-brick"));
      brickEls.forEach((brickEl, index) => {
        let brick = bricks.find((candidate) => candidate.id === brickEl.dataset.brickId);
        if (!brick) {
          brick = bricks[index];
          if (!brick) {
            return;
          }
          brickEl.setAttribute("data-brick-id", brick.id);
        }
        if (brickEl.dataset.patinaInjected === "1") {
          return;
        }
        brickEl.dataset.patinaInjected = "1";
        injectBrick(areaEl, brick);
      });
    });

    // Template placed editables: attach widgets to every marker.
    doc.querySelectorAll<HTMLElement>("[data-patina-editable]").forEach((marker) => {
      if (marker.dataset.patinaInjected === "1") {
        return;
      }
      marker.dataset.patinaInjected = "1";
      injectEditable(doc, marker);
    });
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
      {clipboard && (
        <div className="clipboard-hint">
          Brick „{clipboard.type}“ in der Zwischenablage — Einfügen in der Ziel-Area.
        </div>
      )}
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
