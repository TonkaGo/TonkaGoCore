# Documentation

[Build a page, filter objects, paginate and process a form](template-cookbook.md)

![How TonkaGo works: visitors, editors and developers use one server](images/how-tonkago-works.png)

**New here?** [How TonkaGo works](how-it-works.md) explains the picture. [Getting started](getting-started.md) builds a news section in six
steps, with a template, a brick, a class and a route.

**Editors:** The
[guide to the studio](https://github.com/TonkaGo/TonkaGoStudio#guide) explains how
to use it.

## I want to …

| Goal | Page |
|---|---|
| put an editable field into a template | [editables.md](editables.md) |
| look up a function | [function-reference.md](function-reference.md) |
| build my own content block | [bricks.md](bricks.md) |
| manage products, people or dates | [data-objects.md](data-objects.md) |
| add a contact form | [forms.md](forms.md) |
| send an e-mail | [emails.md](emails.md) |
| create a thousand pages from data | [routes.md](routes.md) |
| output images in matching sizes | [assets.md](assets.md) |
| give someone access to one section only | [permissions.md](permissions.md) |
| import data from outside | [CSV](data-objects.md#csv-import-and-export) or [api.md](api.md) |
| run a second website | [documents.md](documents.md#multiple-websites) |
| update to a new release | [deployment.md](deployment.md#updating-tonkago) |

## Content

| Page | Content |
|---|---|
| [documents.md](documents.md) | pages, drafts, versions, schedule, workflows, multiple websites |
| [data-objects.md](data-objects.md) | classes, all field types, objects in templates and Go, CSV |
| [class-fields.md](class-fields.md) | locked fields and admin mode |
| [assets.md](assets.md) | upload, thumbnails, videos, metadata |
| [emails.md](emails.md) | templates, sending, log |
| [translations.md](translations.md) | translating texts, fallback languages, catalogs |
| [permissions.md](permissions.md) | users, roles, rights, sign-in |

## Build a website

| Page | Content |
|---|---|
| [getting-started.md](getting-started.md) | introduction with one continuous example |
| [frontend.md](frontend.md) | theme with Vite, SCSS and JavaScript, email templates |
| [editables.md](editables.md) | editable fields and their options |
| [bricks.md](bricks.md) | your own content blocks |
| [controllers.md](controllers.md) | Go logic for pages and bricks, layouts, areas |
| [routes.md](routes.md) | addresses with placeholders, links, page numbers |
| [forms.md](forms.md) | forms, validation, bot protection, uploads |
| [function-reference.md](function-reference.md) | every function for templates and controllers with an example |
| [template-helpers.md](template-helpers.md) | the template functions explained |
| [trees.md](trees.md) | property menus, tree readers, sorting and filters for templates and controllers |
| [concurrency.md](concurrency.md) | Concurrent editing, local load test and recovery results |
| [performance.md](performance.md) | tree, listing, search and translation measurements |
| [image-editable-implementation.md](image-editable-implementation.md) | the image field in detail |

## Extend

| Page | Content |
|---|---|
| [bundles.md](bundles.md) | extensions as a Go module |
| [bundle-integration.md](bundle-integration.md) | tabs, menus and actions in the studio |
| [events.md](events.md) | sending and receiving events |
| [api.md](api.md) | JSON API with examples |
| [tonka-icon-system.md](tonka-icon-system.md) | icons of the studio |

## Operate

| Page | Content |
|---|---|
| [deployment.md](deployment.md) | configuration, Docker, Kubernetes, updates, backups |
| [security.md](security.md) | security updates, report a hole |
| [maintenance.md](maintenance.md) | lock a website, maintenance page during updates |
| [cli.md](cli.md) | console commands |
| [error-handling.md](error-handling.md) | errors, status codes, logging |

## Work on the core

| Page | Content |
|---|---|
| [connections.md](connections.md) | what is connected to what: addresses, packages and bundles, with a map |
| [../ARCHITECTURE.md](../ARCHITECTURE.md) | binding architecture |
| [../THREAT-MODEL.md](../THREAT-MODEL.md) | threat model |
| [git.md](git.md) | repositories, commits, releases |

## Project maintenance

[Project tool](project-tool.md) · [Version numbers](versions.md) · [Versioned SQL and Go migrations](updates.md) · [Bundle actions](events.md) · [Editables](editables.md)

## Editorial and operational guides

- [Properties and inheritance](properties.md)
- [Notes and team communication](notes.md)
- [Scheduled publishing](scheduling.md)
- [Cron jobs](cron-jobs.md)
