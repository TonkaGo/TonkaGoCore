# Tonka icon system

The Tonka icon system is the central, extensible icon management of the TonkaGo
studio.

## Overview

Interface icons use the Material Symbols Outlined font, which the studio ships
itself (`studio/src/studio/ui/material-symbols-outlined.woff2`). React
components use `Icon` with the ligature name. For the document preview, the
names are registered in `studio/src/studio/ui/tonka-icons.ts`. Project content
and values such as size specifications are not affected.

## Registered icons

The registry maps a Tonka name to a ligature. Two examples from the link
editable in the document editor:

| Name | Use | File |
|------|-----|------|
| `pencil` | edit the link in the editable | `IframeLayoutEditor.tsx` |
| `folder-open` | open the internal target of the link | `IframeLayoutEditor.tsx` |

`tonka-icons.ts` contains the complete list. An unknown name does not throw an
error; `getTonkaIcon()` then returns the name itself as the ligature.

## Usage

### In iframe editors (direct DOM)
```typescript
// In studio/src/studio/features/documents/editorChrome.ts
icon.textContent = getTonkaIcon(name);
```
The iframe must load the font and the ligature styles itself. The document
editor uses the font URL resolved by Vite for this.

### In React components
```typescript
import { TonkaIcon } from "../../ui/TonkaIcon";

export function MyComponent() {
  return <TonkaIcon name="pencil" title="Edit" size={18} />;
}
```

## Add an icon

1. Check that the ligature exists in Material Symbols. The shipped font contains
   the full set; `studio/src/studio/ui/materialSymbolNames.ts` lists all names.
   To get newer symbols, refresh the font and the list with
   `scripts/material-symbols-subset.sh`.
2. In React, use `Icon` with the ligature. For the document preview, also add
   the name and the ligature to `tonka-icons.ts` (or call
   `registerTonkaIcon(name, { ligature })`).
3. Use iframe icons through `getTonkaIcon()` and give icon buttons a label.
