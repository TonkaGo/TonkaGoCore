# Admin-API

Das Studio spricht mit dem Server über eine JSON-API unter `/admin/api/v1`. Du
kannst sie für eigene Werkzeuge nutzen, zum Beispiel für Importe. Für Logik auf
der Website sind [Controller](controllers.md) der bessere Weg, für
Studio-Erweiterungen [Bundles](bundles.md).

Die Schnittstelle ist in [`openapi/admin-v1.yaml`](../openapi/admin-v1.yaml)
beschrieben. Die Datei deckt die wichtigsten, aber noch nicht alle Aufrufe ab.

## Anmelden

Es gibt keine API-Schlüssel. Man meldet sich mit einem Benutzer an und bekommt
ein Sitzungs-Cookie und ein CSRF-Token. Schreibende Aufrufe brauchen beides.
Lege für Skripte einen eigenen Benutzer mit knappen [Rechten](permissions.md) an.

```bash
BASE=http://localhost:8080/admin/api/v1

# Anmelden: Cookie speichern, CSRF-Token merken
CSRF=$(jq -n --arg u "$CMS_USER" --arg p "$CMS_PASSWORD" '{username:$u, password:$p}' \
  | curl -s -c cookies.txt -H 'Content-Type: application/json' -d @- "$BASE/auth/login" \
  | jq -r .csrf_token)

# Lesen
curl -s -b cookies.txt "$BASE/classes" | jq '.[].name'

# Schreiben
curl -s -b cookies.txt -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"kind":"folder","key":"produkte","parent_id":null}' "$BASE/objects"

# Abmelden
curl -s -b cookies.txt -H "X-CSRF-Token: $CSRF" -X POST "$BASE/auth/logout"
rm cookies.txt
```

Ist für den Benutzer ein zweiter Faktor aktiv, reicht das Passwort nicht.

## Beispiel: Objekt anlegen und veröffentlichen

```bash
api() { curl -s -b cookies.txt -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' "$@"; }

ID=$(api -d '{"kind":"object","key":"stuhl-1","parent_id":null,"class":"product",
  "data":{"title":"Stuhl","price":129.9}}' "$BASE/objects" | jq -r .id)

# einzelne Felder ändern
api -X PATCH -d '{"price":119}' "$BASE/objects/$ID"

# veröffentlichen; version kommt aus der Antwort von GET /objects/{id}/versions
api -d '{"base_version":2}' "$BASE/objects/$ID/publish"
```

`base_version` ist der Stand, den du gesehen hast. Das Anlegen ergibt Version 1,
jede Änderung zählt eins weiter.

`PUT /objects/{id}` ersetzt alle Daten und verlangt `base_version`. Hat
inzwischen jemand anderes gespeichert, antwortet der Server mit `409`, und es
geht nichts verloren.

## Beispiel: Seite anlegen

Eine Seite braucht die Website und ein übergeordnetes Dokument. Gültige Typen sind
`document`, `snippet`, `email`, `link` und `folder`.

```bash
DOC=$(api -d '{"site_id":1,"parent_id":1,"key":"news","type":"document",
  "template":"site/documents/news.html","language":"de","nav_name":"News"}' \
  "$BASE/documents" | jq -r .id)

api -d '{"editables":[{"name":"headline","type":"input","data":{"text":"Neuigkeiten"}}]}' \
  "$BASE/documents/$DOC/publish"
```

> `publish` und `save` speichern genau die Felder in `editables`. Was fehlt, ist
> danach leer. Für einen Entwurf `save` statt `publish` aufrufen.

## Beispiel: Datei hochladen

```bash
curl -s -b cookies.txt -H "X-CSRF-Token: $CSRF" \
  -F "file=@bild.jpg" "$BASE/assets/upload"
```

## Bereiche

| Pfad | Inhalt |
|---|---|
| `/auth` | Anmeldung, Profil, Passkeys, zweiter Faktor |
| `/documents`, `/sites`, `/document-templates`, `/controllers` | Seiten, Websites, Vorlagen |
| `/assets`, `/thumbnails`, `/video-thumbnails` | Dateien und Bildgrössen |
| `/objects`, `/classes`, `/fieldcollections`, `/select-options`, `/quantity-values`, `/fieldtypes` | Datenobjekte und ihre Struktur |
| `/elements/{kind}/{id}` | Eigenschaften, Tags, Notizen, Zeitplan, Sperre, Workflow eines Elements |
| `/tags`, `/notes`, `/predefined-properties`, `/workflows`, `/dependencies` | Listen und Definitionen dazu, Verwendung |
| `/bricks`, `/editables` | verfügbare Bausteine und Feldarten |
| `/dashboard`, `/notifications` | Startseite und Benachrichtigungen |
| `/search` | Suche |
| `/translations`, `/languages` | Übersetzungen und Sprachen |
| `/users`, `/roles`, `/permissions` | Benutzer und Rechte |
| `/emails`, `/email-templates` | E-Mail-Log und Vorlagen |
| `/routes`, `/redirects`, `/settings`, `/website-settings` | Adressen und Einstellungen |
| `/jobs`, `/event-log`, `/recyclebin`, `/cache/clear`, `/extensions/reload` | Wartung |
| `/schema/export`, `/schema/import` | gesamte Struktur übertragen |
| `/events` | Änderungen als Server-Sent Events |

Eigene Aufrufe von Bundles liegen unter `/admin/plugins/<bundle>/`.

## Fehler

```json
{
  "error": {
    "code": "validation_failed",
    "message": "…",
    "fields": { "data.title": ["required"] }
  }
}
```

| Status | Bedeutung |
|---|---|
| 400, 422 | Eingabe ungültig, Details in `fields` |
| 401 | nicht angemeldet |
| 403 | kein Recht oder CSRF-Token falsch |
| 404 | nicht vorhanden oder nicht sichtbar |
| 409 | Konflikt, zum Beispiel veralteter Stand |
| 429 | zu viele Versuche |

Mehr: [error-handling.md](error-handling.md).

## Aufruf aus einer anderen Webanwendung

Browser-Aufrufe von einer anderen Adresse sind gesperrt. Freigeben:

```bash
TONKAGO_CORS_ALLOWED_ORIGINS=https://tools.example.com
```

Mehrere Adressen trennt ein Komma. Gib nur Adressen frei, denen du vertraust: Sie
können mit den Rechten der angemeldeten Person handeln.
