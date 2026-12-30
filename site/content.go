package site

import "errors"

// ErrKeyExists reports that Create found an entry with the same path. Use
// UniqueKey or Update to avoid it, or show the visitor a message:
//
//	if errors.Is(err, site.ErrKeyExists) {
//		c.Fail("number", "This number is already taken.")
//		return nil
//	}
var ErrKeyExists = errors.New("an entry with this path already exists")

// ErrReadOnly reports that a controller tried to change content while a
// page is only previewed in the Studio or an e-mail is rendered. Check
// c.Preview before writing in a page action.
var ErrReadOnly = errors.New("content cannot be changed while a preview or an e-mail is rendered")

// CreateOption changes what Create of objects, assets and documents does.
// Without options a taken path is ErrKeyExists and a new entry stays
// unpublished.
type CreateOption func(*CreateOptions)

// CreateOptions are the collected options of one Create call.
type CreateOptions struct {
	UniqueKey bool
	Update    bool
	Published bool
}

// UniqueKey takes the next free key when the path is taken: entry, entry-2,
// entry-3 ... Files keep their extension: photo-2.jpg.
func UniqueKey() CreateOption { return func(o *CreateOptions) { o.UniqueKey = true } }

// Update updates the entry with this path when there is one, like
// Update: only the given fields change. The file of an asset is replaced.
func Update() CreateOption { return func(o *CreateOptions) { o.Update = true } }

// Published makes the object or document live right away.
func Published() CreateOption { return func(o *CreateOptions) { o.Published = true } }

// CollectCreateOptions evaluates the options of a Create call (host side
// and test doubles).
func CollectCreateOptions(options ...CreateOption) CreateOptions {
	var collected CreateOptions
	for _, option := range options {
		option(&collected)
	}
	return collected
}
