package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// keyExistsError names the taken path. It matches site.ErrKeyExists and
// core.ErrConflict.
type keyExistsError struct{ path string }

func (e *keyExistsError) Error() string { return site.ErrKeyExists.Error() + ": " + e.path }

func (e *keyExistsError) Is(target error) bool {
	return target == site.ErrKeyExists || target == core.ErrConflict
}

// pageCreate is one Create call of a controller. The steps come from
// the kind of entry; the rules for a taken key are the same for all.
type pageCreate[T, R any] struct {
	// find returns the entry with the key, nil when it is free.
	find func(key string) (*T, error)
	// unique returns the next free key.
	unique func() (string, error)
	create func(key string) (R, error)
	update func(existing *T) (R, error)
}

// run creates the entry. Another request may take the key between the check
// and the insert; the database refuses that, and the rules apply again.
func (p pageCreate[T, R]) run(parentPath, key string, options site.CreateOptions) (R, error) {
	var none R
	for {
		if options.UniqueKey {
			free, err := p.unique()
			if err != nil {
				return none, err
			}
			key = free
		} else {
			existing, err := p.find(key)
			if err != nil {
				return none, err
			}
			if existing != nil && options.Update {
				return p.update(existing)
			}
			if existing != nil {
				return none, &keyExistsError{path: strings.TrimSuffix(parentPath, "/") + "/" + key}
			}
		}
		created, err := p.create(key)
		if !errors.Is(err, core.ErrConflict) {
			return created, err
		}
		if taken, findErr := p.find(key); findErr != nil || taken == nil {
			return none, errors.Join(err, findErr) // another conflict
		}
	}
}

// splitCreatePath checks the path and options of a Create call and returns
// the path of the parent ("/" for the top level) and the key.
func splitCreatePath(path string, options []site.CreateOption) (parent, key string, collected site.CreateOptions, err error) {
	collected = site.CollectCreateOptions(options...)
	if collected.UniqueKey && collected.Update {
		return "", "", collected, errors.New("create: UniqueKey and Update exclude each other")
	}
	slash := strings.LastIndex(path, "/")
	if !strings.HasPrefix(path, "/") || slash == len(path)-1 {
		return "", "", collected, fmt.Errorf("create: the path %q must look like /folder/key", path)
	}
	parent = path[:slash]
	if parent == "" {
		parent = "/"
	}
	return parent, path[slash+1:], collected, nil
}

// guardSystemDeletion deletes an entry only when nothing outside refers to
// it, like the Studio without "delete anyway".
func guardSystemDeletion(ctx context.Context, dependencies *DependenciesService, kind string, id int64, path string, action func() error) error {
	if dependencies == nil {
		return action()
	}
	return dependencies.guardDeletion(ctx, kind, id, path, action)
}
