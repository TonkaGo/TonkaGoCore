package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
)

type updateOptions struct{ check, prepare, yes bool }

// errStop ends an update before the build, without a failure.
var errStop = errors.New("stopped")

// update raises the parts, or everything, and puts the result online.
func (p project) update(ctx context.Context, parts []string, o updateOptions) error {
	get, err := p.upgrades(parts)
	if err != nil {
		return err
	}
	question := "Build, back up and update the site now?"
	if o.prepare {
		question = "Change and build the project now?"
	}
	err = p.change(ctx, change{get: get, message: "Update TonkaGo", approve: func(lines []string) error {
		if len(lines) == 0 {
			fmt.Println("Nothing to update.")
			return errStop
		}
		fmt.Println("Changes: https://" + coreModule + "/blob/main/CHANGELOG.md")
		if o.check {
			return errStop
		}
		if o.yes {
			return nil
		}
		if confirm(question) != nil {
			return errors.New("not confirmed; --yes answers the question")
		}
		return nil
	}})
	if errors.Is(err, errStop) {
		return nil
	}
	if err != nil {
		return err
	}
	if o.prepare {
		fmt.Println("The project is ready. Run your tests, then put it online with: bash scripts/update.sh")
		return nil
	}
	return p.run(ctx, "bash", "scripts/update.sh")
}

// upgrades names the modules of the parts for go get.
func (p project) upgrades(parts []string) ([]string, error) {
	module, err := os.ReadFile(p.path("go.mod"))
	if err != nil {
		return nil, err
	}
	installed := modules(module)
	source, err := os.ReadFile(p.path(bundlesFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var bundles []string
	if err == nil {
		if bundles, err = registered(source); err != nil {
			return nil, err
		}
	}

	var paths []string
	if len(parts) == 0 {
		for name := range installed {
			if official(name) {
				paths = append(paths, name)
			}
		}
		for _, name := range bundles {
			if !official(name) {
				paths = append(paths, name)
			}
		}
		slices.Sort(paths)
	}
	for _, part := range parts {
		path := part
		switch short := strings.TrimPrefix(strings.ToLower(part), "tonkago/"); {
		case short == "core":
			path = coreModule
		case short == "studio":
			path = textModule
		case known[short] != "":
			path = owner + known[short]
		}
		if installed[path] == "" && !slices.Contains(bundles, path) {
			return nil, fmt.Errorf("this project does not use %q", part)
		}
		paths = append(paths, path)
	}
	for i, path := range paths {
		paths[i] = path + "@upgrade"
	}
	return paths, nil
}
