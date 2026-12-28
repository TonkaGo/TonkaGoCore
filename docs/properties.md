# Properties

A property is a named value on an element. Use an [editable](editables.md)
for a headline or image that an editor places directly in a template. Use a
property for shared metadata such as a navigation root or gallery folder.

## Set a property in Studio

1. Open the document, asset or object and choose **Properties**.
2. Choose a predefined property or add a key and select a type. Keep the key
   stable when templates depend on it.
3. For a reference, select or drag the appropriate element from the tree.
   Enable inheritance only when descendants should receive this value.
4. Save the property. Open a child and check the resolved value. A local
   value overrides the inherited one. Before removing an override, check
   which value will become visible from its ancestors.

For a multilingual menu, put an inheritable document reference called
`navigation_root` on each language root. Point each one at its own tree.
Test the public result in each site and language, including unpublished
children. See [tree readers and sorting](trees.md) for filtered lists.

## Properties in the template

`{{ .Doc.Property "key" }}` returns the resolved property of the document (own + inherited, next ancestor wins; missing → `nil`). Fields: `Key`, `Type`, `Data`, `Inheritable`. For reference types (`document`, `asset`, `object`), additionally `ID` and the resolved `Path` is set. If a reference points to a **folder** (page/asset/object folder — pullable into the property in the studio via drag&drop or picker), `IsFolder` is true and `Children` contains the direct children (`ID`, `Key`, `Path`, `Type`, `Published`) for looping through:

```html
{{ with .Doc.Property "gallery" }}
  {{ if .IsFolder }}
    {{ range .Children }}<img src="{{ .Path }}" alt="{{ .Key }}">{{ end }}
  {{ else if .Path }}
    <a href="{{ .Path }}">{{ .Path }}</a>
  {{ end }}
{{ end }}
```

Use `.Doc.Asset.Thumbnail` for an image rendition. The `HTML` field includes responsive markup. The `URL` field returns a single address.

```html
{{ with .Doc.Property "gallery" }}
  {{ if .IsFolder }}
    {{ range .Children }}
      {{ with $.Doc.Asset.Thumbnail .ID "teaser" }}
        {{ .HTML }}
      {{ end }}
    {{ end }}
  {{ end }}
{{ end }}
```

Alternatively, the URL directly (without `<picture>`):

```html
{{ range .Children }}<img src="{{ ($.Doc.Asset.Thumbnail .ID "teaser").URL }}" alt="">{{ end }}
```

The preset name (`"teaser"`) must correspond to a defined thumbnail configuration.

Brick templates can use the same `{{ .Doc.Property "key" }}` resolver.

Images and files of a property need no further reference. The page signs the
address when it outputs the file through `.Doc.Asset` or, in a controller,
`c.AssetURL` and `c.ThumbnailURL`. See [who can open a file](assets.md#who-can-open-a-file).

## Troubleshooting

Check the key and the type first. For a missing image, verify the reference,
the publication state and the thumbnail preset. A folder can contain other
kinds of assets. Use the image reader for a mixed folder. Reference fields
link existing elements. Removing a property does not delete its target.
