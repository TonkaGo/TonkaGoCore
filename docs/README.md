# Dokumentation

Übersicht über die TonkaGo-Dokumentation (Core-Repo). Projekt-
spezifische READMEs liegen in den einzelnen Repos (Skeleton,
TonkaGoStudio, Bundles).

## Grundlagen

| Dokument | Inhalt |
|---|---|
| [../README.md](../README.md) | Einstieg, Schnellstart |
| [../ARCHITECTURE.md](../ARCHITECTURE.md) | Architektur-Überblick |
| [../THREAT-MODEL.md](../THREAT-MODEL.md) | Bedrohungsmodell |

## Inhalt & Darstellung

| Dokument | Inhalt |
|---|---|
| [editables.md](editables.md) | Editables: Typen, Konfiguration, Nutzung in Templates |
| [bricks.md](bricks.md) | Bricks (Area-Erweiterungen): Manifest, Feldtypen, `render.html` |
| [class-fields.md](class-fields.md) | Klassen-Felder |
| [template-helpers.md](template-helpers.md) | Template-Helper-Funktionen |
| [forms.md](forms.md) | Formulare: Aufbau, CSRF/Spam, Verarbeitung |
| [controllers.md](controllers.md) | Action-Controller, Layouts, Areas |
| [routes.md](routes.md) | Routen ohne Dokument (feste URL-Muster) |
| [translations.md](translations.md) | Übersetzungen: Kataloge, Installation |
| [tonka-icon-system.md](tonka-icon-system.md) | Icon-System |
| [image-editable-implementation.md](image-editable-implementation.md) | Bild-Editable: Umsetzung |

## Erweiterbarkeit

| Dokument | Inhalt |
|---|---|
| [bundles.md](bundles.md) | Bundles als kompilierte Go-Erweiterungen |
| [bundle-integration.md](bundle-integration.md) | Bundle-Integration ins Studio: Tabs, Menüs, Aktionen, Widgets |
| [events.md](events.md) | Event-Bus: Ereignisse, Subscriptions, Outbox, Rate-Limits |

## Betrieb

| Dokument | Inhalt |
|---|---|
| [cli.md](cli.md) | Kommandozeile: serve, migrate, user, translations, … |
| [deployment.md](deployment.md) | Installation, Docker, Updates, Migrationen, Backups, Sicherheit |
| [error-handling.md](error-handling.md) | Fehlerbehandlung |
| [git.md](git.md) | Git-Integration |

## Intern

| Dokument | Inhalt |
|---|---|
| [studio-analyse.md](studio-analyse.md) | Studio-Analyse (Arbeitsstand, kein Nutzerdok) |