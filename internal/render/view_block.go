package render

import (
	"fmt"
	"html/template"
	"regexp"
	"strconv"
)

// EditableBlock describes an ordered group of stable child field names.
// Controls and item wrappers are empty on the public page.
type EditableBlock struct {
	Controls template.HTML
	Items    []BlockItem
}

type BlockItem struct {
	ID         string
	Start, End template.HTML
}

var blockID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Block renders the existing core/block storage format. Optional min and max
// constrain the Studio editor. Never truncate content after a template change.
func (e DocumentEditables) Block(name string, options ...Options) (EditableBlock, error) {
	var block EditableBlock
	minItems, maxItems := 0, 0
	var attrs []string
	for _, key := range []string{"min", "max"} {
		value := e.v.option(options, key)
		if value == nil {
			continue
		}
		n, err := strconv.Atoi(fmt.Sprint(value))
		if err != nil || n < 0 || n > 2147483647 {
			return block, fmt.Errorf("block %q: invalid %s", name, key)
		}
		if key == "min" {
			minItems = n
		} else {
			maxItems = n
		}
		attrs = append(attrs, fmt.Sprintf(`data-tonkago-block-%s="%d"`, key, n))
	}
	if minItems > maxItems && e.v.option(options, "max") != nil {
		return block, fmt.Errorf("block %q: min exceeds max", name)
	}
	const kind = "core/block"
	var ids []any
	if row, ok := e.v.editables[name]; ok && sameEditableType(row.Type, kind) {
		ids, _ = e.v.stored(name)["items"].([]any)
	}
	seen := make(map[string]bool)
	escaped := template.HTMLEscapeString(name)
	for _, raw := range ids {
		id, ok := raw.(string)
		if !ok || !blockID.MatchString(id) || seen[id] {
			continue
		}
		seen[id] = true
		item := BlockItem{ID: id}
		if e.v.editmode {
			item.Start = template.HTML(`<div data-tonkago-block-parent="` + escaped + `" data-tonkago-block-item="` + id + `">`)
			item.End = "</div>"
		}
		block.Items = append(block.Items, item)
	}
	if e.v.editmode {
		block.Controls = e.v.renderTyped(kind, name, options, attrs...)
		// Render a blank row through the same template so adding a row needs no save.
		// A placeholder outside the ID alphabet cannot collide with a stored row.
		block.Items = append(block.Items, BlockItem{ID: "@block@", Start: template.HTML(`<template data-tonkago-block-template="` + escaped + `"><div data-tonkago-block-parent="` + escaped + `" data-tonkago-block-item="@block@">`), End: "</div></template>"})
	}
	return block, nil
}
