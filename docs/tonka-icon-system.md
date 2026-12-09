# Tonka Icon System

Das Tonka Icon System ist ein zentrales, erweiterbares Icon-Management für das TonkaGo CMS Studio.

## Übersicht

Die Link-Icons sind in `studio/src/studio/ui/tonka-icons.ts` als Ligaturen
der lokal ausgelieferten Material-Symbols-Schrift definiert. Andere
Studio-Bereiche sind noch nicht vollständig auf diese Registry umgestellt.

## Aktuelle Icons

| Name | Verwendung | Datei |
|------|-----------|-------|
| `pencil` | Link bearbeiten in Editables | IframeLayoutEditor.tsx |
| `folder-open` | Internes Ziel öffnen in Link-Editables | IframeLayoutEditor.tsx |

## Verwendung

### In iframe-Editoren (direktes DOM)
```typescript
// In IframeLayoutEditor.tsx
button.textContent = getTonkaIcon("pencil");
```
Der Iframe muss die Schrift und Ligatur-Stile selbst laden; der
Dokumenteditor verwendet dazu die von Vite aufgelöste Schrift-URL.

### In React-Komponenten
```typescript
import { TonkaIcon } from "../../ui/TonkaIcon";

export function MyComponent() {
  return <TonkaIcon name="pencil" title="Edit" size={18} />;
}
```

## Icon hinzufügen

1. Prüfen, ob die Ligatur in `material-symbols-subset.woff2` enthalten ist;
   andernfalls die Schrift um das Symbol erweitern.
2. Name und Ligatur in `tonka-icons.ts` eintragen.
3. Mit `getTonkaIcon()` oder `<TonkaIcon />` verwenden.
