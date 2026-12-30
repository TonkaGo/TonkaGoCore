# Error handling in TonkaGo

This document describes how errors in the TonkaGo CMS are handled, mapped and output.

## Table of contents

1. [Architecture](#1-architecture)
2. [Core sentinel errors](#2-core-sentinel-errors)
3. [Service errors](#3-service-errors)
4. [API error format (JSON)](#4-api-error-format-json)
5. [HTTP status mapping](#5-http-status-mapping)
6. [Field validation](#6-field-validation)
7. [Hook vetoes](#7-hook-vetoes)
8. [Data loss warnings](#8-data-loss-warnings)
9. [Template errors](#9-template-errors)
10. [Logging](#10-logging)

## 1. Architecture

TonkaGo follows a clear layer model for error handling:

```
┌─────────────────────────────────────────┐
│  HTTP Handler (admin/api.go)            │  ← mapServiceError()
│  maps errors to HTTP status and JSON         │
├─────────────────────────────────────────┤
│  Services (internal/service/)           │  ← ValidationError, etc.
│  return domain-specific errors          │
├─────────────────────────────────────────┤
│  Core (internal/core/)                  │  ← sentinel errors
│  ErrNotFound, ErrForbidden, etc.        │
└─────────────────────────────────────────┘
```

**Principles:**
- Services return **Sentinel error** from the `core` package
- Handler layer maps error via `errors.Is`/`errors.As` to HTTP status
- **No `panic`** in the production code (except for initialization)
- Errors are wrapped with `fmt.Errorf("…: %w", err)`

---

## 2. Core sentinel errors

The `core` package defines the central sentinel errors:

```go
// internal/core/errors.go
var (
    ErrNotFound  = errors.New("not found")
    ErrForbidden = errors.New("forbidden")
    ErrConflict  = errors.New("conflict")
    ErrInvalid   = errors.New("invalid")
    ErrHookVeto  = errors.New("hook veto")
)
```

**Use in Services:**

```go
// Object not found
return nil, core.ErrNotFound

// Permission denied
return nil, core.ErrForbidden

// Conflict (z.B. key already exists)
return nil, fmt.Errorf("%w: Key '%s' already exists", core.ErrConflict, key)

// Invalidation
return nil, fmt.Errorf("%w: Link-Ziel fehlt", core.ErrInvalid)
```

---

## 3. Service errors

The `service` package defines typed errors for specific cases:

### ValidationError

```go
// internal/service/errors.go
type ValidationError struct {
    Message string
    Fields  map[string][]string
}

func (e *ValidationError) Error() string { return e.Message }
```

**Use:**

```go
return &ValidationError{
    Message: "Dateiname muss 1 bis 255 Zeichen haben.",
    Fields:  map[string][]string{"filename": {"invalid"}},
}
```

### RateLockedError

```go
type RateLockedError struct {
    Until time.Time
}

func (e *RateLockedError) Error() string {
    return "too many failed attempts — temporarily locked"
}
```

**Use:**

```go
return nil, service.ErrRateLocked(time.Now().Add(15 * time.Minute))
```

### PasswordError, ConfigError, SessionError, RenderError

```go
type PasswordError struct { Message string }
type ConfigError struct { Message string }
type SessionError struct { Message string }
type RenderError struct { Message string }
```

---

## 4. API error format (JSON)

Any API response with errors follows this scheme:

```json
{
  "error": {
    "code": "validation_failed",
    "message": "Title is required.",
    "fields": {
      "title": ["required"]
    }
  }
}
```

**fields:**
- `code`: Machine readable error code (z.B, `not_found`, `forbidden`)
- `message`: Human readable error message (in German)
- `fields`: Optional field-specific errors (for validation errors)

**Examples:**

```json
{ "error": { "code": "not_found", "message": "Not found." } }
{ "error": { "code": "forbidden", "message": "Permission denied." } }
{ "error": { "code": "invalid_credentials", "message": "Invalid credentials." } }
{ "error": { "code": "conflict", "message": "Key 'about-us' already exists." } }
```

---

## 5. HTTP status mapping

The central function `mapServiceError()` in `internal/admin/api.go` maps error:

| Error | HTTP status | Code code |
|--------|-------------|------|
| `core.ErrForbidden` | 403 | `forbidden` |
| `core.ErrNotFound` | 404 | `not_found` |
| `core.ErrConflict` | 409 | `conflict` |
| `core.ErrInvalid` | 400 | `bad_request` |
| `service.ErrInvalidCredentials` | 401 | `invalid_credentials` |
| `service.RateLockedError` | 401 | `invalid_credentials` |
| `fields.ValidationErrors` | 400 | `validation_failed` |
| `service.ValidationError` | 400 | `validation_failed` |
| Unknown | 500 | `internal_error` |

**Implementation:**

```go
func mapServiceError(err error) (int, string, string, map[string][]string) {
    switch {
    case errors.Is(err, core.ErrForbidden):
        return http.StatusForbidden, "forbidden", "Permission denied.", nil
    case errors.Is(err, core.ErrNotFound):
        return http.StatusNotFound, "not_found", "Not found.", nil
    // ...
    }
    return http.StatusInternalServerError, "internal_error", "internal server error", nil
}
```

---

## 6. Field validation

### ValidationErrors (fields package)

```go
// internal/core/fields/schema.go
type ValidationErrors struct {
    Errors map[string][]string
}

func (v *ValidationErrors) Push(field, code string) {
    v.Errors[field] = append(v.Errors[field], code)
}
```

**Use:**

```go
errs := &fields.ValidationErrors{Errors: make(map[string][]string)}
if title == "" {
    errs.Push("title", "required")
}
if len(title) > 255 {
    errs.Push("title", "too_long")
}
if !errs.IsEmpty() {
    return nil, errs
}
```

### SchemaError

```go
type SchemaError struct {
    Message string
}
```

---

## 7. Hook vetoes

Bundles can reject mutations via `Before` hooks:

```go
// internal/core/errors.go
type HookVetoError struct {
    Message string
}

func (e *HookVetoError) Error() string { return "hook veto: " + e.Message }
func (e *HookVetoError) Unwrap() error { return ErrHookVeto }
```

**Use in a bundle:**

```go
func (b *MyBundle) Before(ctx tonkago.Event) error {
    if ctx.Action == "delete" && ctx.Kind == "document" {
        return &tonkago.HookVetoError{
            Message: "Pages with published children cannot be deleted.",
        }
    }
    return nil
}
```

**API response:**

```json
{
  "error": {
    "code": "conflict",
    "message": "Pages with published children cannot be deleted."
  }
}
```

---

## 8. Data loss warnings

For class updates that would lose stored data, the API responds with **422 Unprocessable Entity**:

```go
type DataLossWarning struct {
    Message string
    Changes []string
    Reasons []string
}
```

**API response:**

```json
{
  "error": {
    "code": "data_loss",
    "message": "Updating this class would discard data."
  },
  "changes": ["field 'price' will be removed"],
  "reasons": ["The new class definition no longer needs the field"]
}
```

The studio displays these warnings in a confirmation dialog.

---

## 9. Template errors

### Missing template

```go
// internal/render/engine.go
var ErrTemplateMissing = fmt.Errorf("template missing")
```

**Behavior:**
- Public Route: **404 Not Found**
- Studio preview: error message in the editor

### Render error

```go
type Error struct {
    Message string
    Err     error
}
```

**Behavior:**
- **500 Internal Server Error**
- Error is logged, but not shown to the user

### Error in a brick

A brick that fails, in its template or in its Go action, does not stop the page:

- Visitors see the page without this brick. The page is not cached, so the brick
  returns as soon as the cause is gone.
- The studio preview shows a notice in its place with the line in `render.html`.
  The brick can be edited, moved and removed as usual.
- The log contains `brick skipped` with the brick key (`kind`) and the line.
- Emails are the exception: they are not sent with a part missing.

---

## 10. Logging

All unexpected errors are logged with `slog`:

```go
slog.ErrorContext(r.Context(), "admin request failed", "error", err, "route", pattern)
slog.ErrorContext(r.Context(), "document render failed", "error", renderErr)
slog.Warn("document template missing", "path", path, "template", template)
```

**What is logged:**
- All 500 errors (with request context)
- Unexpected errors in services
- Template error (with path and template name)

**What is NOT logged:**
- Expected 404s (missing pages)
- Validation error (400s)
- Authorization error (403er)

---

### Error log in the Studio

Administrators find warnings and errors of the server under
**Administration → Logs → Error Log** (`GET /admin/api/v1/error-log`, filters
`level`, `search`, `from`, `until`; `before` and `before_id` for older entries).

- The entries pass the same privacy filter as the server log. Error texts,
  request data and personal data are never stored, only the type of the cause,
  the SQLSTATE of database errors, the route pattern, IDs and the place in the code.
- Equal messages of a day share one entry with a counter. IDs in the details
  belong to the last occurrence.
- Entries are written every five seconds and removed 30 days after the last
  occurrence. At most 10,000 entries are kept.
- The log works independently of `TONKAGO_LOG`. While the database is down,
  entries wait in memory (up to 500 different ones); the server log has them all.

Use constant messages with `slog.WarnContext` or `slog.ErrorContext` and pass
`"error", err`. New attributes stay private until
`internal/bootstrap/logging.go` approves them.

## Best practices

### For service developers

1. ** Use sentinel errors:**
   ```go
   return nil, core.ErrNotFound
   return nil, fmt.Errorf("%w: Details hier", core.ErrInvalid)
   ```

2. **ValidationError for input validation:**
   ```go
   return &ValidationError{
       Message: "Email is required.",
       Fields:  map[string][]string{"email": {"required"}},
   }
   ```

3. **Wrapping errors, not replacing them:**
   ```go
   if err != nil {
       return fmt.Errorf("objekt laden: %w", err)
   }
   ```

### For handler authors

1. ** Use `respondError()`:**
   ```go
   if err != nil {
       respondError(w, r, err)
       return
   }
   ```

2. **Don't fold errors yourself** - this is taken over by `mapServiceError()`

### For Bundle Developers

1. **HookVetoError for Vetos:**
   ```go
   return &tonkago.HookVetoError{Message: "Reason for rejecting the action."}
   ```

2. **Return errors as JSON:**
   ```go
   writeJSON(w, http.StatusBadRequest, map[string]any{
       "error": map[string]any{
           "code": "validation_failed",
           "message": "Field 'x' is invalid.",
       },
   })
   ```

---

## Related documentation

- `ARCHITECTURE.md` §14 (API Conventions)
- `internal/core/errors.go` (Sentinel error)
- `internal/service/errors.go` (Service Error)
- `internal/admin/api.go` (error mapping)

## Message language

Write every error text, job name and label in English in the code. The
translations are rows in `internal/messages/messages.json`: the English text
(for texts with values the format string) is the key, followed by German,
French, Italian and Spanish. Translations keep the format verbs in the same
order.

`writeAPIError` and `respondError` translate the message for the reader: the
Studio language of the signed-in user, before sign-in the browser language,
otherwise English. Services return the English error and never look at the
language. For a text in a normal response call `localize(r, text)`. Bundle
pages get the same translations through `bundle.Translator` when the bundle
has no row of its own.

The test `TestServerMessagesHaveTranslations` fails for a new message without
a row. Texts for website visitors do not belong here, see
[forms](forms.md) and [translations](translations.md).

### Error log sources

GET /admin/api/v1/error-log accepts an optional origin filter. Omit it for
all errors and warnings or use system for records with no bundle identity,
or bundle:<key> for an exact match. The first page returns bundles from all
retained entries. The permission check is administrator-only. Event and
email logs have their own APIs and are independent.
