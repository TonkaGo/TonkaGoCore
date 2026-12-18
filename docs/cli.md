# Konsole (CLI)

`tonkago` ist ein Single-Binary. Das Skeleton bootet dieselbe CLI über
die öffentliche API `tonkago.Run`; jeder Befehl steht auch im Projekt-
Binary zur Verfügung. In Docker:

```bash
docker exec tonkago-demo-tonkago-1 /app/tonkago <befehl>
```

## Befehle

```
tonkago serve
tonkago migrate [status|up|down|redo|apply]   (tonkago migrate help)
tonkago version
tonkago user create <username> <email> <display-name> [--admin]
tonkago user reset-password <username>
tonkago user list
tonkago cache clear
tonkago extensions reload
tonkago translations install [--overwrite]
tonkago assets cleanup-orphans [--apply]
tonkago references migrate
tonkago help
```

| Befehl | Bedeutung |
|---|---|
| `serve` | Server starten (Web, Studio, Jobs). |
| `migrate` | Migrationen anwenden/prüfen; `status`, `up`, `down`, `redo`, `apply`. Bundle-Migrationen werden automatisch mitgezogen. |
| `version` | Version des Binarys (per `-ldflags` überschreibbar). |
| `user create` | Benutzer anlegen; `--admin` für Admin-Rechte. |
| `user reset-password` | Passwort zurücksetzen. |
| `user list` | Benutzer auflisten. |
| `cache clear` | Redis-Cache leeren. |
| `extensions reload` | Projekt-Dateien (Bricks, Templates) ohne Neustart neu laden; validiert vorab. |
| `translations install [--overwrite]` | Ausgelieferte Übersetzungskataloge in die DB übernehmen; nur fehlende Keys, mit `--overwrite` auch vorhandene ersetzen. |
| `assets cleanup-orphans [--apply]` | Verwaiste Assets finden; erst mit `--apply` löschen. |
| `references migrate` | Inhaltsreferenzen nachziehen. |

## Passwort-Vergabe

Passwörter werden **nie** als Argument gelesen, sondern aus der
Umgebungsvariable `TONKAGO_USER_PASSWORD`:

```bash
TONKAGO_USER_PASSWORD='…' docker exec -e TONKAGO_USER_PASSWORD tonkago-demo-tonkago-1 \
  /app/tonkago user create max max@example.com "Max Mustermann" --admin
```