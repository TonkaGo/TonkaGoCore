# Fehlerbehandlung in TonkaGo

Dieses Dokument beschreibt, wie Fehler im TonkaGo CMS behandelt,
gemappt und ausgegeben werden.

## Inhaltsverzeichnis

1. [Architektur-Übersicht](#1-architektur-übersicht)
2. [Sentinel-Fehler im Core](#2-sentinel-fehler-im-core)
3. [Service-Fehler](#3-service-fehler)
4. [API-Fehlerformat (JSON)](#4-api-fehlerformat-json)
5. [HTTP-Status-Mapping](#5-http-status-mapping)
6. [Feld-Validierung](#6-feld-validierung)
7. [Hook-Vetos](#7-hook-vetos)
8. [Datenverlust-Warnungen](#8-datenverlust-warnungen)
9. [Template-Fehler](#9-template-fehler)
10. [Logging](#10-logging)

---

## 1. Architektur-Übersicht

TonkaGo folgt einem klaren Schichtenmodell für Fehlerbehandlung:

```
┌─────────────────────────────────────────┐
│  HTTP Handler (admin/api.go)            │  ← mapServiceError()
│  mappt Fehler auf Status + JSON         │
├─────────────────────────────────────────┤
│  Services (internal/service/)           │  ← ValidationError, etc.
│  geben domänenspezifische Fehler        │
├─────────────────────────────────────────┤
│  Core (internal/core/)                  │  ← Sentinel-Fehler
│  ErrNotFound, ErrForbidden, etc.        │
└─────────────────────────────────────────┘
```

**Prinzipien:**
- Services geben **Sentinel-Fehler** aus dem `core`-Paket zurück
- Handler-Layer mappt Fehler per `errors.Is`/`errors.As` auf HTTP-Status
- **Kein `panic`** im Produktivcode (außer bei Initialisierung)
- Fehler werden mit `fmt.Errorf("…: %w", err)` umhüllt

---

## 2. Sentinel-Fehler im Core

Das `core`-Paket definiert die zentralen Sentinel-Fehler:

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

**Verwendung in Services:**

```go
// Objekt nicht gefunden
return nil, core.ErrNotFound

// Keine Berechtigung
return nil, core.ErrForbidden

// Konflikt (z.B. Schlüssel existiert bereits)
return nil, fmt.Errorf("%w: Schlüssel '%s' existiert bereits", core.ErrConflict, key)

// Ungültige Eingabe
return nil, fmt.Errorf("%w: Link-Ziel fehlt", core.ErrInvalid)
```

---

## 3. Service-Fehler

Das `service`-Paket definiert typisierte Fehler für spezifische Fälle:

### ValidationError

```go
// internal/service/errors.go
type ValidationError struct {
    Message string
    Fields  map[string][]string
}

func (e *ValidationError) Error() string { return e.Message }
```

**Verwendung:**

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

**Verwendung:**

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

## 4. API-Fehlerformat (JSON)

Jede API-Antwort mit Fehler folgt diesem Schema:

```json
{
  "error": {
    "code": "validation_failed",
    "message": "Titel ist erforderlich.",
    "fields": {
      "title": ["required"]
    }
  }
}
```

**Felder:**
- `code`: Maschinell lesbarer Fehlercode (z.B. `not_found`, `forbidden`)
- `message`: Menschlich lesbare Fehlermeldung (auf Deutsch)
- `fields`: Optionale Feld-spezifische Fehler (bei Validierungsfehlern)

**Beispiele:**

```json
{ "error": { "code": "not_found", "message": "Nicht gefunden." } }
{ "error": { "code": "forbidden", "message": "Keine Berechtigung dafür." } }
{ "error": { "code": "invalid_credentials", "message": "Ungültige Zugangsdaten." } }
{ "error": { "code": "conflict", "message": "Schlüssel 'ueber-uns' existiert bereits." } }
```

---

## 5. HTTP-Status-Mapping

Die zentrale Funktion `mapServiceError()` in `internal/admin/api.go` mappt Fehler:

| Fehler | HTTP-Status | Code |
|--------|-------------|------|
| `core.ErrForbidden` | 403 | `forbidden` |
| `core.ErrNotFound` | 404 | `not_found` |
| `core.ErrConflict` | 409 | `conflict` |
| `core.ErrInvalid` | 400 | `bad_request` |
| `service.ErrInvalidCredentials` | 401 | `invalid_credentials` |
| `service.RateLockedError` | 401 | `invalid_credentials` |
| `fields.ValidationErrors` | 400 | `validation_failed` |
| `service.ValidationError` | 400 | `validation_failed` |
| Unbekannt | 500 | `internal_error` |

**Implementierung:**

```go
func mapServiceError(err error) (int, string, string, map[string][]string) {
    switch {
    case errors.Is(err, core.ErrForbidden):
        return http.StatusForbidden, "forbidden", "Keine Berechtigung dafür.", nil
    case errors.Is(err, core.ErrNotFound):
        return http.StatusNotFound, "not_found", "Nicht gefunden.", nil
    // ...
    }
    return http.StatusInternalServerError, "internal_error", "internal server error", nil
}
```

---

## 6. Feld-Validierung

### ValidationErrors (fields-Paket)

```go
// internal/core/fields/schema.go
type ValidationErrors struct {
    Errors map[string][]string
}

func (v *ValidationErrors) Push(field, code string) {
    v.Errors[field] = append(v.Errors[field], code)
}
```

**Verwendung:**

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

## 7. Hook-Vetos

Bundles können Mutationen über `Before`-Hooks ablehnen:

```go
// internal/core/errors.go
type HookVetoError struct {
    Message string
}

func (e *HookVetoError) Error() string { return "hook veto: " + e.Message }
func (e *HookVetoError) Unwrap() error { return ErrHookVeto }
```

**Verwendung in einem Bundle:**

```go
func (b *MyBundle) Before(ctx tonkago.Event) error {
    if ctx.Action == "delete" && ctx.Kind == "document" {
        return &tonkago.HookVetoError{
            Message: "Seiten mit veröffentlichten Unterseiten können nicht gelöscht werden.",
        }
    }
    return nil
}
```

**API-Antwort:**

```json
{
  "error": {
    "code": "conflict",
    "message": "Seiten mit veröffentlichten Unterseiten können nicht gelöscht werden."
  }
}
```

---

## 8. Datenverlust-Warnungen

Bei Klassen-Updates, die gespeicherte Daten verlieren würden, antwortet die API mit **422 Unprocessable Entity**:

```go
type DataLossWarning struct {
    Message string
    Changes []string
    Reasons []string
}
```

**API-Antwort:**

```json
{
  "error": {
    "code": "data_loss",
    "message": "Klassen-Update würde Daten verlieren."
  },
  "changes": ["field 'price' wird entfernt"],
  "reasons": ["Feld wird in der neuen Klassendefinition nicht mehr benötigt"]
}
```

Das Studio zeigt diese Warnungen in einem Bestätigungsdialog an.

---

## 9. Template-Fehler

### Fehlendes Template

```go
// internal/render/engine.go
var ErrTemplateMissing = fmt.Errorf("template missing")
```

**Behavior:**
- Öffentliche Route: **404 Not Found**
- Studio-Vorschau: Fehlermeldung im Editor

### Render-Fehler

```go
type Error struct {
    Message string
    Err     error
}
```

**Behavior:**
- **500 Internal Server Error**
- Fehler wird geloggt, aber nicht dem Benutzer gezeigt

---

## 10. Logging

Alle unerwarteten Fehler werden mit `slog` geloggt:

```go
slog.ErrorContext(r.Context(), "admin request failed", "error", err)
slog.ErrorContext(r.Context(), "document render failed", "error", renderErr)
slog.Warn("document template missing", "path", path, "template", template)
```

**Was wird geloggt:**
- Alle 500er-Fehler (mit Request-Kontext)
- Unerwartete Fehler in Services
- Template-Fehler (mit Pfad und Template-Name)

**Was wird NICHT geloggt:**
- Erwartbare 404er (fehlende Seiten)
- Validierungsfehler (400er)
- Berechtigungsfehler (403er)

---

## Best Practices

### Für Service-Entwickler

1. **Sentinel-Fehler verwenden:**
   ```go
   return nil, core.ErrNotFound
   return nil, fmt.Errorf("%w: Details hier", core.ErrInvalid)
   ```

2. **ValidationError für Eingabe-Validierung:**
   ```go
   return &ValidationError{
       Message: "E-Mail ist erforderlich.",
       Fields:  map[string][]string{"email": {"required"}},
   }
   ```

3. **Fehler umhüllen, nicht ersetzen:**
   ```go
   if err != nil {
       return fmt.Errorf("objekt laden: %w", err)
   }
   ```

### Für Handler-Entwickler

1. **`respondError()` verwenden:**
   ```go
   if err != nil {
       respondError(w, r, err)
       return
   }
   ```

2. **Nicht selbst Fehler mappen** — das übernimmt `mapServiceError()`

### Für Bundle-Entwickler

1. **HookVetoError für Vetos:**
   ```go
   return &tonkago.HookVetoError{Message: "Warum die Aktion abgelehnt wurde."}
   ```

2. **Fehler als JSON zurückgeben:**
   ```go
   writeJSON(w, http.StatusBadRequest, map[string]any{
       "error": map[string]any{
           "code": "validation_failed",
           "message": "Feld 'x' ist ungültig.",
       },
   })
   ```

---

## Siehe auch

- `ARCHITECTURE.md` §14 (API-Konventionen)
- `internal/core/errors.go` (Sentinel-Fehler)
- `internal/service/errors.go` (Service-Fehler)
- `internal/admin/api.go` (Fehler-Mapping)
