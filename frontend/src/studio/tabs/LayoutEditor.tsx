// Layout view of the DocumentTab: shows the editable areas defined by
// the template as blocks; each area lists its bricks with add, sort,
// remove, cut/copy/paste and HTML5 drag & drop reordering
// (ARCHITECTURE.md §6.2).
import { useState } from "react";

interface Props {
  areas: string[];
  areaData: Record<string, { bricks: BrickInstance[] }>;
  onChange: (areaData: Record<string, { bricks: BrickInstance[] }>) => void;
}

// LayoutEditor edits the brick areas of one document.

interface BrickInstance {
  id: string;
  type: string;
  data: Record<string, unknown>;
}

interface Props {
  areas: string[];
  // areas-data maps "areas:<area>" -> {"bricks": [...]} as stored JSONB
  areaData: Record<string, { bricks: BrickInstance[] }>;
  onChange: (areaData: Record<string, { bricks: BrickInstance[] }>) => void;
}

// LayoutEditor edits the brick areas of one document.
export function LayoutEditor({ areas, areaData, onChange }: Props) {
  const [selectedBrick, setSelectedBrick] = useState<string | null>(null);
  const [clipboard, setClipboard] = useState<BrickInstance | null>(null);
  const [error] = useState<string | null>(null);

  const bricksOf = (area: string): BrickInstance[] => areaData[`areas:${area}`]?.bricks ?? [];

  const write = (area: string, bricks: BrickInstance[]) => {
    onChange({ ...areaData, [`areas:${area}`]: { bricks } });
  };

  const addBrick = (area: string, type: string) => {
    const instance: BrickInstance = {
      id: `b${Date.now()}${Math.floor(Math.random() * 1000)}`,
      type,
      data: {},
    };
    write(area, [...bricksOf(area), instance]);
    setSelectedBrick(instance.id);
  };

  const removeBrick = (area: string, brickID: string) => {
    write(area, bricksOf(area).filter((brick) => brick.id !== brickID));
    if (selectedBrick === brickID) {
      setSelectedBrick(null);
    }
  };

  const moveBrick = (area: string, index: number, direction: -1 | 1) => {
    const bricks = [...bricksOf(area)];
    const target = index + direction;
    if (target < 0 || target >= bricks.length) {
      return;
    }
    [bricks[index], bricks[target]] = [bricks[target], bricks[index]];
    write(area, bricks);
  };

  const reorder = (area: string, from: number, to: number) => {
    const bricks = [...bricksOf(area)];
    if (to < 0 || to >= bricks.length) {
      return;
    }
    const [moved] = bricks.splice(from, 1);
    bricks.splice(to, 0, moved);
    write(area, bricks);
  };

  const cutBrick = (area: string, brickID: string) => {
    const brick = bricksOf(area).find((candidate) => candidate.id === brickID);
    if (brick) {
      setClipboard(brick);
      removeBrick(area, brickID);
    }
  };

  const copyBrick = (area: string, brickID: string) => {
    const brick = bricksOf(area).find((candidate) => candidate.id === brickID);
    if (brick) {
      setClipboard({ ...brick, id: `b${Date.now()}${Math.floor(Math.random() * 1000)}` });
    }
  };

  const pasteBrick = (area: string) => {
    if (!clipboard) {
      return;
    }
    write(area, [...bricksOf(area), clipboard]);
    setClipboard(null);
  };

  const patchBrick = (area: string, brickID: string, field: string, value: string) => {
    write(
      area,
      bricksOf(area).map((brick) => (brick.id === brickID ? { ...brick, data: { ...brick.data, [field]: value } } : brick)),
    );
  };

  // Built-in brick fields until the backend registry rides on the
  // fieldtypes endpoint (kept simple for v1).
  const fieldNames = (type: string): string[] => {
    const builtIn: Record<string, string[]> = {
      headline: ["text"],
      richtext: ["text"],
      image: ["asset_id", "caption"],
      link: ["label", "target"],
      gallery: ["asset_ids"],
    };
    return builtIn[type] ?? [];
  };

  return (
    <div className="layout-editor">
      {error && <p role="alert">{error}</p>}
      <div className="brick-types">
        <span className="hint">Brick hinzufügen:</span>
        {["headline", "richtext", "image", "link", "gallery"].map((type) => (
          <button
            key={type}
            type="button"
            onClick={() => areas.length > 0 && addBrick(areas[0], type)}
            title={`Brick „${type}“ in der ersten Area hinzufügen`}
          >
            + {type}
          </button>
        ))}
      </div>
      {areas.map((area) => (
        <div key={area} className="brick-area" data-area={area}>
          <div className="brick-area-head">
            <h3>Area: {area}</h3>
            <button type="button" disabled={!clipboard} onClick={() => pasteBrick(area)}>
              Einfügen
            </button>
          </div>
          <div className="brick-area-body">
            {bricksOf(area).length === 0 && <p className="hint">Leer — Bricks über die Buttons oben hinzufügen.</p>}
            {bricksOf(area).map((brick, index) => (
              <div
                key={brick.id}
                className={`brick ${selectedBrick === brick.id ? "brick-selected" : ""}`}
                draggable
                onDragStart={(event) => event.dataTransfer.setData("text/tonkago-brick", String(index))}
                onDragOver={(event) => event.preventDefault()}
                onDrop={(event) => {
                  event.preventDefault();
                  const from = Number(event.dataTransfer.getData("text/tonkago-brick"));
                  if (!Number.isNaN(from)) {
                    reorder(area, from, index);
                  }
                }}
              >
                <div className="brick-head">
                  <strong>{brick.type}</strong>
                  <span className="brick-actions">
                    <button type="button" onClick={() => moveBrick(area, index, -1)} aria-label="nach oben">↑</button>
                    <button type="button" onClick={() => moveBrick(area, index, 1)} aria-label="nach unten">↓</button>
                    <button type="button" onClick={() => copyBrick(area, brick.id)}>Kopieren</button>
                    <button type="button" onClick={() => cutBrick(area, brick.id)}>Ausschneiden</button>
                    <button type="button" onClick={() => removeBrick(area, brick.id)} className="context-danger">Entfernen</button>
                  </span>
                </div>
                {selectedBrick === brick.id &&
                  fieldNames(brick.type).map((field) => (
                    <label key={field}>
                      {field}
                      <input
                        value={String(brick.data[field] ?? "")}
                        onChange={(event) => patchBrick(area, brick.id, field, event.target.value)}
                      />
                    </label>
                  ))}
              </div>
            ))}
          </div>
        </div>
      ))}
      {clipboard && <p className="hint">Kopiert: {clipboard.type} — in einer Area einfügen.</p>}
      <p className="hint">
        Die Bereiche sind im Template vordefiniert. Bricks können per Drag & Drop sortiert und zwischen
        Bereichen ausgeschnitten und eingefügt werden.
      </p>
    </div>
  );
}
