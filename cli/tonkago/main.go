// Command tonkago manages the bundles and versions of a TonkaGo project. It
// runs on the computer of the developer, outside the application, and leaves
// the work to Go modules, Docker and the scripts of the project.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

const usage = `Usage: tonkago <command>

  require <bundle>[@version] ...  add bundles to this project
  remove <bundle> ...             take bundles out of this project
  update [part ...] [options]     raise TonkaGo to the newest version

A bundle is ai, forms, headless, newsletter, pim, seo, shop or the import path
of another Go package such as github.com/company/bundle.

  tonkago require shop newsletter
  tonkago require forms@2026.12.0
  tonkago update shop --check

require and remove change the project and build it. They do not touch the
running site: bash scripts/update.sh puts the result online.`

func main() {
	// Ctrl+C ends the running step, so that changed files can go back.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:])
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		fmt.Println(usage)
		return nil
	}
	command, args := args[0], args[1:]
	switch command {
	case "help", "--help", "-h":
		fmt.Println(usage)
		return nil
	case "require", "remove", "update":
	default:
		return fmt.Errorf("unknown command %q\n\n%s", command, usage)
	}
	p, err := findProject()
	if err != nil {
		return err
	}
	if command == "update" {
		return p.run(ctx, "bash", append([]string{"scripts/upgrade.sh"}, args...)...)
	}

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.Usage = func() { fmt.Println(usage) }
	trust := false
	if command == "require" {
		flags.BoolVar(&trust, "trust", false, "add a bundle of another author without asking")
	}
	var names []string
	for len(args) > 0 {
		if err := flags.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if args = flags.Args(); len(args) > 0 {
			names, args = append(names, args[0]), args[1:]
		}
	}
	if len(names) == 0 {
		return fmt.Errorf("name a bundle, for example: tonkago %s shop", command)
	}
	if command == "remove" {
		return p.remove(ctx, names)
	}
	return p.require(ctx, names, trust)
}
