# Image Editable Implementation - ReferenceCMS-Style Layout

## Overview

The Image Editable in TonkaGo Studio has been redesigned to match ReferenceCMS's intuitive interface with:
- Settings panel at the top (alt text, title, link)
- Image preview in the center
- Context menu (⋮) with 7 actions
- Drag & Drop support for files from PC
- Full upload and asset selection integration

## Implementation Details

### UI Structure (IframeLayoutEditor.tsx)

The image editable is injected into the iframe document with the following hierarchy:

```
marker (data-tonkago-editable, data-tonkago-type="image")
├── settingsBox
│   ├── alt input
│   ├── title input
│   └── link input (with internal link selector)
├── imageContainer
│   ├── img (or empty hint)
│   ├── menuBtn (⋮)
│   └── dropdownMenu (7 actions)
└── altInput (simple input at bottom)
```

### Context Menu Actions (⋮)

1. **✂ Zuschnitt** - Open crop editor
2. **📍 Marker** - Open marker/hotspots editor
3. **🔍 Öffnen** - Open asset in new tab
4. **🌳 Im Baum** - Select and jump to in tree
5. **🔎 Suche** - Open asset selector modal
6. **⬆ Hochladen** - Upload file from PC
7. **🗑 Leer** - Clear image

### Upload Flow

1. User clicks "⬆ Hochladen" in context menu
2. Iframe sends `tonkago-upload-asset` postMessage to parent
3. Parent component triggers hidden `<input type="file">`
4. User selects file from disk
5. Parent calls `uploadAsset(csrfToken, null, file)` API
6. API returns Asset object with ID
7. Parent sends `tonkago-image-uploaded` postMessage back to iframe
8. Iframe listener updates `data-tonkago-value` attribute
9. `injectEditable()` is called to re-render with new image

### Drag & Drop Flow

1. User drags file from PC onto image container
2. `dragover` event highlights container
3. `drop` event checks for external files via `event.dataTransfer.files`
4. Iframe sends `tonkago-upload-asset-files` postMessage with file metadata
5. Parent receives message and triggers file input dialog
6. Rest follows same upload flow as above

### Asset Selection Flow

1. User clicks "🔎 Suche" in context menu
2. Iframe sends `tonkago-select-image` postMessage
3. Parent opens asset selector modal
4. User picks an asset with internal URL `/asset/<id>`
5. Parent extracts `<id>` from URL
6. Parent sends `tonkago-image-selected` postMessage with assetId
7. Iframe listener updates the asset and re-injects the editable

### postMessage Events

**From Iframe → Parent:**
```javascript
{
  type: "tonkago-upload-asset",
  // User wants to upload a file
}

{
  type: "tonkago-upload-asset-files",
  files: [{ name, size, type }, ...]
  // Drag & drop from PC
}

{
  type: "tonkago-select-image",
  // User wants to pick from asset tree
}

{
  type: "tonkago-select-asset",
  id: <assetId>
  // Show asset in tree
}

{
  type: "tonkago-crop-asset",
  id: <assetId>
  // Open crop editor
}

{
  type: "tonkago-marker-asset",
  id: <assetId>
  // Open marker editor
}

{
  type: "tonkago-open-asset",
  id: <assetId>
  // Open in new tab
}
```

**From Parent → Iframe:**
```javascript
{
  type: "tonkago-image-uploaded",
  assetId: <id>,
  filename: <name>
  // Upload successful
}

{
  type: "tonkago-image-selected",
  assetId: <id>
  // Asset picked from selector
}
```

### Data Structure

The image editable stores data as:
```javascript
{
  asset_id: "123",    // Asset ID
  alt: "...",         // Alt text
  title: "...",       // Title attribute
  link: "/..."        // Internal link target
}
```

This is serialized to `data-tonkago-data` attribute on the marker element.

## Browser Compatibility

- Drag & Drop API: Chrome, Firefox, Safari, Edge (all modern versions)
- postMessage: All browsers
- File Input: All browsers

## Security Considerations

1. **Origin Check**: postMessage validates `event.origin === window.location.origin`
2. **CSRF Token**: All uploads require valid X-CSRF-Token header
3. **User Permissions**: Asset upload respects user role restrictions
4. **File Validation**: Only image files are accepted (checked server-side)
5. **Cross-Origin Limitation**: Files from iframe drag & drop must be re-selected via dialog (browser security)

## Testing

### Unit Tests
- Located in `studio/src/studio/features/documents/__tests__/`
- Test postMessage handlers
- Test asset upload flow
- Test editable data structure

### E2E Tests
- **test-image-upload.sh**: Tests asset upload API
- **test-image-e2e.sh**: Full workflow including:
  - Login
  - File upload
  - Asset retrieval
  - Document creation
  - postMessage integration verification

Run tests with:
```bash
bash scripts/test-image-e2e.sh
```

## Known Limitations

1. **Cross-Origin File Drop**: Due to browser security, files dragged from PC to iframe cannot be directly read. The parent component triggers a file dialog instead.

2. **Alt Text Display**: Alt text changes update the img tag immediately, but are only persisted when the document is saved.

3. **Crop Editor**: The crop editor opens an asset tab but actual cropping logic is not yet implemented.

4. **Marker Editor**: Marker/hotspots editor is not yet implemented.

## Future Enhancements

1. Implement actual crop editor with canvas-based image manipulation
2. Implement marker/hotspots editor for creating interactive regions
3. Add image metadata display (dimensions, file size, format)
4. Add image optimization options (quality, format, responsive sizes)
5. Add batch upload support (multiple files at once)
6. Implement custom field types for image collections

## Related Files

- **IframeLayoutEditor.tsx**: Main implementation (~1200 lines)
- **assets.ts**: Asset upload API
- **authStore.ts**: CSRF token management
- **test-image-upload.sh**: Upload API test
- **test-image-e2e.sh**: Full E2E test suite
