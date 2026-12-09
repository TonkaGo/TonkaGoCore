# Tonka Icon System

Das Tonka Icon System ist ein zentrales, erweiterbares Icon-Management für das TonkaGo CMS Studio.

## Übersicht

Alle Icons im Studio sind zentral in `studio/src/studio/ui/tonka-icons.ts` definiert. Dies ermöglicht:
- **Konsistente Verwendung**: Ein Icon hat überall gleiche Darstellung
- **Einfache Erweiterung**: Neue Icons hinzufügen ohne Code-Änderungen in Komponenten
- **Zukünftige Icon Font**: Kann später auf webfont-basierte Ligatures migriert werden

## Aktuelle Icons

| Name | Verwendung | Datei |
|------|-----------|-------|
| `pencil` | Link bearbeiten in Editables | IframeLayoutEditor.tsx |
| `folder-open` | Internes Ziel öffnen in Link-Editables | IframeLayoutEditor.tsx |

## Verwendung

### In iframe-Editoren (direktes DOM)
```typescript
// In IframeLayoutEditor.tsx
const svgString = getTonkaIcon("pencil");
button.innerHTML = `<svg>...${svgString}</svg>`;
```

### In React-Komponenten
```typescript
import { TonkaIcon } from "../../ui/TonkaIcon";

export function MyComponent() {
  return <TonkaIcon name="pencil" title="Edit" size={18} />;
}
```

## Icon hinzufügen

1. **SVG-Pfad vorbereiten**
2. **In `tonka-icons.ts` eintragen**
3. **Verwenden mit `getTonkaIcon()` oder `<TonkaIcon />`**

## Icon Font Integration (zukünftig)

Vorbereitet für webfont-basierte Icon Ligatures.
