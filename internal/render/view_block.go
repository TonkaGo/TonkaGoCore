package render

import (
	"fmt"
	"html/template"
	"math"
	"regexp"
	"slices"
	"strconv"
)

// EditableBlock is an ordered list of repeated items.
// Controls and item wrappers are empty on the public page.
type EditableBlock struct {
	Controls template.HTML
	Items    []BlockItem
}

// BlockItem is one repetition. Its Editable namespace belongs to this item
// alone: {{ .Editable.Input "title" }} stores "films.<ID>.title".
type BlockItem struct {
	ID         string
	Start, End template.HTML
	Editable   DocumentEditables
}

var blockID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// Block places a repeated group of editables. Options (all optional):
//
//	min, max  number of items the Studio accepts for publishing
//	label     name of one item shown in the editor
//
// Stored items are never truncated after a template change.
func (e DocumentEditables) Block(name string, options ...Options) (EditableBlock, error) {
	const kind = "core/block"
	var block EditableBlock
	attrs, err := e.blockAttributes(name, options)
	if err != nil {
		return block, err
	}
	name = e.scope + name
	for _, id := range e.blockItemIDs(name, kind) {
		block.Items = append(block.Items, e.blockItem(name, id))
	}
	if e.v.editmode {
		block.Controls = e.v.renderTyped(kind, name, options, attrs...)
		// A blank item rendered by the same template lets the Studio add items
		// without saving first. Its placeholder is outside the ID alphabet and
		// differs per nesting level, so only this level is replaced.
		blank := e.blockItem(name, fmt.Sprintf("@block%d@", e.depth))
		blank.Start = template.HTML(`<template data-tonkago-block-template="`+template.HTMLEscapeString(name)+`">`) + blank.Start
		blank.End += "</template>"
		block.Items = append(block.Items, blank)
	}
	return block, nil
}

// blockAttributes validates the options and returns them as marker attributes.
func (e DocumentEditables) blockAttributes(name string, options []Options) ([]string, error) {
	var attrs []string
	bounds := map[string]int{}
	for _, key := range []string{"min", "max"} {
		value := e.v.option(options, key)
		if value == nil {
			continue
		}
		n, err := strconv.Atoi(fmt.Sprint(value))
		if err != nil || n < 0 || n > math.MaxInt32 {
			return nil, fmt.Errorf("block %q: invalid %s", name, key)
		}
		bounds[key] = n
		attrs = append(attrs, fmt.Sprintf(`data-tonkago-block-%s="%d"`, key, n))
	}
	if limit, ok := bounds["max"]; ok && bounds["min"] > limit {
		return nil, fmt.Errorf("block %q: min exceeds max", name)
	}
	if label := e.v.optionString(options, "label"); label != "" {
		attrs = append(attrs, `data-tonkago-block-label="`+template.HTMLEscapeString(label)+`"`)
	}
	return attrs, nil
}

// blockItemIDs returns the stored order without invalid or repeated IDs.
func (e DocumentEditables) blockItemIDs(name, kind string) []string {
	if row, ok := e.v.editables[name]; !ok || !sameEditableType(row.Type, kind) {
		return nil
	}
	stored, _ := e.v.stored(name)["items"].([]any)
	var ids []string
	for _, raw := range stored {
		if id, ok := raw.(string); ok && blockID.MatchString(id) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (e DocumentEditables) blockItem(name, id string) BlockItem {
	item := BlockItem{ID: id, Editable: DocumentEditables{v: e.v, scope: name + "." + id + ".", depth: e.depth + 1}}
	if e.v.editmode {
		item.Start = template.HTML(`<div data-tonkago-block-parent="` + template.HTMLEscapeString(name) + `" data-tonkago-block-item="` + id + `">`)
		item.End = "</div>"
	}
	return item
}
