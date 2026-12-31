# Admin API

The studio talks to the server through a JSON API under `/admin/api/v1`. You can
use it for your own tools, for example for imports. For logic on the website,
[controllers](controllers.md) are the better way, for studio extensions
[bundles](bundles.md).

The interface is described in
[`openapi/admin-v1.yaml`](../openapi/admin-v1.yaml). The file covers the most
important calls, but not all of them yet.

## Sign in

There are no API keys. You sign in with a user and receive a session cookie and a
CSRF token. Writing calls need both. Create a separate user with narrow
[rights](permissions.md) for scripts.

```bash
BASE=http://localhost:8080/admin/api/v1

# Sign in: store the cookie, remember the CSRF token
CSRF=$(jq -n --arg u "$CMS_USER" --arg p "$CMS_PASSWORD" '{username:$u, password:$p}' \
  | curl -s -c cookies.txt -H 'Content-Type: application/json' -d @- "$BASE/auth/login" \
  | jq -r .csrf_token)

# Read
curl -s -b cookies.txt "$BASE/classes" | jq '.[].name'

# Write
curl -s -b cookies.txt -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' \
  -d '{"kind":"folder","key":"products","parent_id":null}' "$BASE/objects"

# Sign out
curl -s -b cookies.txt -H "X-CSRF-Token: $CSRF" -X POST "$BASE/auth/logout"
rm cookies.txt
```

If the user has an active second factor, the password alone is not enough.

## Example: create and publish an object

```bash
api() { curl -s -b cookies.txt -H "X-CSRF-Token: $CSRF" -H 'Content-Type: application/json' "$@"; }

ID=$(api -d '{"kind":"object","key":"chair-1","parent_id":null,"class":"product",
  "data":{"title":"Chair","price":129.9}}' "$BASE/objects" | jq -r .id)

# change single fields
api -X PATCH -d '{"price":119}' "$BASE/objects/$ID"

# publish; the version numbers are in .versions[].number of GET /objects/{id}
api -d '{"base_version":2}' "$BASE/objects/$ID/publish"
```

`base_version` is the state you have seen. Creating the object gives version 1,
every change adds one.

`PUT /objects/{id}` replaces all data and requires `base_version`. If someone
else has saved in the meantime, the server answers with `409` and nothing is
lost.

## Example: create a page

A page needs the website and a parent document. Valid types are `document`,
`snippet`, `email`, `link` and `folder`.

```bash
DOC=$(api -d '{"site_id":1,"parent_id":1,"key":"news","type":"document",
  "template":"site/documents/news.html","language":"en","nav_name":"News"}' \
  "$BASE/documents" | jq -r .id)

api -d '{"editables":[{"name":"headline","type":"input","data":{"text":"Latest news"}}]}' \
  "$BASE/documents/$DOC/publish"
```

> `publish` and `save` store exactly the fields in `editables`. Whatever is
> missing is empty afterwards. Call `save` instead of `publish` for a draft.

## Example: upload a file

```bash
curl -s -b cookies.txt -H "X-CSRF-Token: $CSRF" \
  -F "file=@image.jpg" "$BASE/assets/upload"
```

## Areas

| Path | Content |
|---|---|
| `/auth` | sign-in, profile, passkeys, second factor |
| `/documents`, `/sites`, `/document-templates`, `/controllers` | pages, websites, templates |
| `/assets`, `/thumbnails`, `/video-thumbnails` | files and image sizes |
| `/objects`, `/classes`, `/fieldcollections`, `/select-options`, `/quantity-values`, `/fieldtypes` | data objects and their structure |
| `/elements/{kind}/{id}` | properties, tags, notes, schedule, lock, workflow of one element |
| `/tags`, `/notes`, `/predefined-properties`, `/workflows`, `/dependencies` | the matching lists and definitions, usage |
| `/bricks`, `/editables` | available bricks and editable types |
| `/dashboard`, `/dashboard/server`, `/dashboard/updates`, `/dashboard/versions`, `/notifications` | start page, database size and server load (administrators), newer versions of the installed parts and all installed versions (administrators), notifications |
| `/search` | search |
| `/translations`, `/languages` | translations and languages |
| `/users`, `/roles`, `/permissions` | users and rights |
| `/emails`, `/email-templates` | e-mail log and templates |
| `/routes`, `/redirects`, `/settings`, `/website-settings` | addresses and settings |
| `/jobs`, `/event-log`, `/error-log`, `/recyclebin`, `/cache/clear`, `/extensions/reload` | maintenance |
| `/schema/export`, `/schema/import` | transfer the whole structure |
| `/events` | changes as server-sent events |

Calls that bundles add are found under `/admin/plugins/<bundle>/`.

## Errors

```json
{
  "error": {
    "code": "validation_failed",
    "message": "…",
    "fields": { "data.title": ["required"] }
  }
}
```

| Status | Meaning |
|---|---|
| 400, 422 | invalid input, details in `fields` |
| 401 | not signed in |
| 403 | no right, or wrong CSRF token |
| 404 | does not exist or is not visible |
| 409 | conflict, for example an outdated state |
| 429 | too many attempts |

More: [error-handling.md](error-handling.md).

## Calls from another web application

Browser calls from another origin are blocked. To allow them:

```bash
TONKAGO_CORS_ALLOWED_ORIGINS=https://tools.example.com
```

Separate several origins with a comma. Only allow origins you trust: they can act
with the rights of the signed-in person.

## Document cache

`GET /documents/{id}/cache` requires a signed-in user with document view
access in the matching site. The response includes `mode`, `generated_at`,
`reason`, `site`, `can_page` and `can_site`. An empty reason means the
initial eligibility checks passed. The renderer makes the final decision.

`POST /documents/{id}/cache` requires the session CSRF token. Send one
JSON action such as `{"action":"warm"}`. The server derives the domain,
path and site from the stored document.

| Action | Required rights | Effect |
| --- | --- | --- |
| `clear` | View and publish | Invalidate the document on all hosts |
| `site` | View, publish and site-scoped `settings.manage` | Invalidate HTML for this site |
| `warm` | View and publish | Regenerate the published page on the main domain |

Only a successful warm returns `stored: true`. A skipped warm returns
a reason such as `form`, `controller`, `brick`, `route`, `disabled`,
`domain`, `unpublished` or `skipped`. The operation never publishes
changes. Invalid actions return 400. Missing permissions or CSRF return 403.

## Profile pictures

| Call | Right | Effect |
|---|---|---|
| `PUT /auth/me/avatar` | signed in, CSRF token | Stores the request body as the own picture and returns its hash as `avatar`. |
| `DELETE /auth/me/avatar` | signed in, CSRF token | Removes the own picture. |
| `GET /users/{id}/avatar` | the user, or `users.manage` | Returns the PNG. |

The body is the image itself: JPEG, PNG, GIF or WebP, at most 5 MB and 4096
pixels per side. The content decides, not the name or the declared type. SVG is
refused. The picture is cut to a square around its centre. Metadata and any
bytes behind the image are lost because the server encodes a new file.
User responses carry the hash in `avatar`, empty without a picture. Append it to
the address (`?v=<hash>`) to load a new picture.
