# Formulare (`site/form`)

Formulare werden im Controller in Go definiert. Der Core übernimmt die
übrigen Schritte:

- Rendering im Template;
- Vorvalidierung im Browser und Validierung auf dem Server;
- Bot-Schutz;
- Datei-Uploads;
- optional: ein Objekt anlegen oder aktualisieren, E-Mails mit Platzhaltern versenden, Hooks ausführen.

Alle Texte dürfen Übersetzungsschlüssel sein.

Vollständiges Beispiel mit fast allen Optionen: `controllers/contact.go` +
`templates/site/documents/contact.html` im Demo-Projekt.

## Kurzbeispiel

```go
import (
	"github.com/tonkago/tonkago/site"
	"github.com/tonkago/tonkago/site/form"
)

type Contact struct{ site.Controller }

func contactForm() *form.Definition {
	return form.New("contact").
		Text("name", form.Label("form.contact.name"), form.Required(), form.Autocomplete("name")).
		Email("email", form.Label("E-Mail"), form.Required()).
		Select("topic", form.Choices("support", "Support", "sales", "Verkauf"), form.Required()).
		Textarea("message", form.Required(), form.MinLen(10)).
		File("cv", form.Accept("pdf"), form.MaxSize(5<<20), form.ToAsset("/Formulare/{form}/{year}")).
		Checkbox("privacy", form.Label("Ich akzeptiere die Datenschutzerklärung"), form.Required(), form.MapTo("-")).
		SaveObject("contact_request", "/Formulare/Kontakt/{year}", form.KeyFrom("name")).
		Mail(form.Mail{Document: "/emails/anfrage", To: []string{"office@example.com"}, ReplyToField: "email", Attach: []string{"cv"}}).
		Mail(form.Mail{Document: "/emails/danke", ToField: "email"}).
		Flash("form.contact.thanks").
		Redirect("/danke")
}

// GET: Formular bereitstellen.
func (Contact) Contact(c *site.Context) error { return c.Form(contactForm()) }

// POST: prüfen und verarbeiten.
func (Contact) ContactSubmit(c *site.FormContext) error { return c.Handle(contactForm()) }
```

```html
{{ .Form.Render }}
```

Ohne eigene Gestaltung reicht `{{ .Form.Render }}`. Für ein eigenes
Layout:

```html
{{ .Form.Start }}
  <div class="grid">{{ .Form.Field "name" }}{{ .Form.Field "email" }}</div>
  {{ .Form.Field "message" }}
  {{ .Form.Submit }}
{{ .Form.End }}
```

- `Start` gibt `<form>`, das CSRF-Token, die Erfolgsmeldung und die Fehlerbox aus.
- `End` gibt Honeypot, JS-Token und Captcha-Widget aus, danach `</form>`.
- Mehrere Formulare auf einer Seite: `{{ with .Form.Get "newsletter" }}{{ .Render }}{{ end }}`.
- `.Form.Has "name"`, `.Form.Error "feld"` und `.Form.Value "feld"` sind ebenfalls verfügbar.

### Felder in Einzelteile zerlegen

`Field` liefert Label, Eingabe, Hilfe und Fehler in einem Block. Für
ein völlig eigenes Markup gibt es die Teile einzeln (wie `form_label` und
`form_widget` in Symfony):

```html
{{ .Form.Start }}
  <div class="row">
    {{ .Form.Label "email" }}
    {{ .Form.Widget "email" }}
    {{ .Form.Help "email" }}
    {{ .Form.FieldError "email" }}
  </div>
{{ .Form.End }}
```

Oder alles in einer Variable, mit Zustand für die Klassen:

```html
{{ $f := .Form.Parts "email" }}
<div class="my-field {{ if $f.Invalid }}has-error{{ end }}">
  {{ $f.Label }}
  <div class="my-input">{{ $f.Widget }}</div>
  {{ $f.Help }}{{ $f.Error }}
</div>
```

| Teil | Inhalt |
|---|---|
| `Label` | das `<label for=…>` (bei Radio/Checkboxen ein `<span class="tonkago-form-label">`) |
| `Widget` | `input`, `select`, `textarea` bzw. die Liste der Auswahl-Optionen; bei einer einzelnen Checkbox nur die Checkbox |
| `Help` | der Hilfetext, leer ohne Hilfe |
| `Error` / `FieldError` | der Fehler-Absatz; auch leer ausgeben, die Browser-Prüfung füllt ihn |
| `ID`, `Name`, `Kind`, `Class`, `Required`, `Invalid`, `Value` | nur in `Parts`: Id der Eingabe, Feldname, Art, die Wrapper-Klassen von `Field`, Pflicht, Fehlerzustand, aktueller Wert |

`Label`, `Widget`, `Help` und `FieldError` gibt es auch pro Formular
(`{{ (.Form.Get "newsletter").Widget "email" }}`). Die Teile behalten ihre
ARIA-Verknüpfung (`aria-describedby`) und die Client-Prüfung. Ein
unbekannter Feldname ergibt leere Ausgabe (`Parts`: `nil`).

Die Definition sollte in GET und POST dieselbe Funktion liefern. Dafür
ist `contactForm()` im Beispiel eine Funktion und keine globale Variable.
Darin kann sie auch Seiten-Eigenschaften lesen (siehe Demo).

## Felder

| Methode | HTML | Wert nach der Validierung |
|---|---|---|
| `Text`, `Tel`, `URL`, `Textarea`, `Hidden` | input/textarea | `string` |
| `Email` | `type=email` | `string` (genau eine Adresse, ≤254 Zeichen) |
| `Number` | `type=number` (Komma erlaubt) | `float64` |
| `Date` | `type=date` | `string` `YYYY-MM-DD` |
| `Select`, `Radio` | select / fieldset | `string` (nur erlaubte Werte) |
| `Checkbox` | einzelne Checkbox | `bool` |
| `Checkboxes` | fieldset | `[]string` (nur erlaubte Werte, keine Duplikate) |
| `File` | `type=file` | `[]form.File` |

`form.Choices("wert", "Beschriftung", …)` erzeugt die Auswahl.

Feld-Optionen:

| Option | Wirkung |
|---|---|
| `Label`, `Placeholder`, `Help` | Texte (Übersetzungsschlüssel oder Klartext) |
| `Required()` | Pflichtfeld |
| `MinLen(n)`, `MaxLen(n)` | Länge. Standard-Maximum: 500 Zeichen, bei Textarea 10 000 |
| `Min(x)`, `Max(x)` | Zahlenbereich |
| `Pattern(regex, meldung)` | Regex, die den ganzen Wert treffen muss (Go-RE2, gleicher Ausdruck im Browser) |
| `Check(func(any) string)` | eigene Prüfung; ein nicht leerer Rückgabewert ist die Fehlermeldung |
| `SameAs("feld")` | muss dem anderen Feld entsprechen (Passwort- oder E-Mail-Bestätigung); Fehlercode `same_as` am bestätigenden Feld |
| `MinDate(d)`, `MaxDate(d)` | Datumsgrenzen für `Date` (`"2026-01-31"` oder `"today"`); auch als `min`/`max` am Datumsfeld, Codes `min_date`/`max_date` |
| `Message(code, text)` | eigene Meldung für einen Fehlercode, z. B. `min_len` |
| `Default(v)` | Startwert |
| `MapTo("feld")` | Name des Objektfelds; `"-"` = nicht speichern |
| `Autocomplete`, `Class` | HTML-Attribute |
| `Accept`, `MaxSize`, `MaxFiles`, `ToAsset` | nur für Datei-Felder, siehe unten |

### Validierung und Fehlermeldungen

Jede Regel wird **im Browser und auf dem Server** geprüft. Der Server entscheidet, die
Browser-Prüfung ist nur Komfort. Eine Eingabe, die im Browser durchrutscht, wird beim Absenden
trotzdem abgelehnt und das Formular mit den Werten und Fehlern neu angezeigt.

```go
form.New("signup").
	Text("name", form.Required(), form.MinLen(2), form.MaxLen(60)).
	Email("email", form.Required()).
	Text("email2", form.SameAs("email"), form.Message("same_as", "Die Adressen stimmen nicht überein.")).
	Number("menge", form.Min(1), form.Max(99)).
	Text("plz", form.Pattern(`\d{4}`, "Bitte eine vierstellige PLZ angeben.")).
	Date("start", form.MinDate("today")).
	Text("code", form.Check(func(v any) string {
		if strings.HasPrefix(v.(string), "X") { return "" }
		return "Der Code muss mit X beginnen."
	}))
```

- **Pflicht, Länge, Zahlenbereich, Regex, Datum, Auswahl, E-Mail, URL, Telefon** sind eingebaut. Eigene Regeln
  gehen über `Check`, Abhängigkeiten zwischen Feldern über `SameAs` oder einen `Before`-Hook.
- **Anzeige:** Jedes Feld hat seinen Fehler-Absatz (`.Form.Field` oder `.Form.FieldError "name"`, ARIA
  verknüpft, `is-invalid` am Wrapper). Über dem Formular steht eine Meldung `role="alert"`
  („Bitte die markierten Felder prüfen.“) mit allen Fehlern. Der Browser zeigt beim Tippen und Absenden
  dieselben Texte.
- **Texte:** Eingebaut sind `required`, `email`, `url`, `tel`, `number`, `date`, `min_len`, `max_len`, `min`, `max`,
  `min_date`, `max_date`, `pattern`, `choice`, `same_as`, `invalid` (de, en, fr, it, es). Überschreiben pro Feld mit
  `Message(code, text)`, pro Formular mit `Messages(map)` oder für die ganze Site über die Übersetzung
  `form.<code>` (Domain `messages`). `{n}` steht für die Grenze.
- Ein eigener Fehler aus einem Hook oder Controller: `c.Fail("feld", "Text")`.

Serverseitig gilt zusätzlich:

- Werte werden getrimmt; Steuerzeichen werden abgelehnt.
- Ein Feld darf nur einen Wert haben (außer `Checkboxes`).
- Zeilenumbrüche werden vereinheitlicht.

Der Browser prüft vorab dieselben Regeln (`/_tonkago/forms.js`). Maßgeblich bleibt der Server.

## Verarbeitung (`c.Handle`)

1. Bot-Prüfungen (siehe Sicherheit). Ein erkannter Bot bekommt eine scheinbare Erfolgsantwort. Verarbeitet wird nichts.
2. Validierung. Bei Fehlern erscheint das Formular erneut mit den Eingaben und den Meldungen. Datei-Felder müssen dann neu gewählt werden.
3. `Before`-Hooks. `s.Fail(feld, meldung)` bricht ab. Ein Hook darf `s.Values` ändern oder `s.SkipObject` bzw. `s.SkipMails` setzen.
4. Datei-Felder mit `ToAsset` werden als Assets gespeichert.
5. `SaveObject` legt ein Objekt an. Mit `site.WithObject(id)` wird stattdessen ein bestehendes, veröffentlichtes Objekt aktualisiert.
6. Mails werden versendet.
7. `After`-Hooks laufen, z. B. für Logging, CRM oder Webhooks.
8. Flash-Meldung und Redirect (nur lokale Pfade). Ohne `Redirect` geht es zurück auf die Seite.

`form.Submission` bietet:

- `String(name)`, `Bool(name)`, `Files(name)`;
- `Values` (map);
- `Language`;
- `ObjectID` und `ObjectPath` (nach dem Speichern);
- `MailData` (zusätzliche Platzhalter);
- `Flash` und `Redirect` (in Hooks überschreibbar).

`Check()` prüft die Definition. Fehler zeigen sich deshalb schon beim
ersten Aufruf und nicht erst bei einer Einsendung. Geprüft werden:

- Mail ohne Dokument oder ohne Empfänger;
- `ToField`, das kein Email-Feld ist;
- `Attach`, das auf ein Feld verweist, das kein Datei-Feld ist;
- externer Redirect;
- unbekanntes `KeyFrom`-Feld.

### Umleitung je nach Ergebnis

- **Erfolg:** `Redirect("/danke")`. In einem `After`-Hook kann die
  Zielseite abhängig von den Werten gesetzt werden:
  `s.Redirect = "/angebot"` (nur lokale Pfade).
- **Fehler:** Standardmäßig erscheint das Formular erneut, mit den
  Eingaben und den Meldungen. Mit `OnError("/fehler")` geht es
  stattdessen auf eine Seite. Das gilt für Feldfehler, Bot-Prüfungen
  und Verarbeitungsfehler (z. B. Mail-Versand). Die Meldung wird als
  Flash mitgegeben; die Eingaben gehen dabei verloren.

### Mehrstufige Formulare (Flow)

Mehrere Seiten arbeiten nacheinander am selben Objekt, z. B. für einen
Generator oder Antragsstrecken:

```go
// Seite /anfrage/1
form.New("lead-1").Flow("lead").
	Text("name", form.Required()).
	SaveObject("lead", "/Leads/{year}").          // legt den Entwurf an
	Redirect("/anfrage/2")

// Seite /anfrage/2
form.New("lead-2").Flow("lead", form.RequireFlow("/anfrage/1")).
	Number("budget", form.Required()).
	Redirect("/anfrage/3")

// Seite /anfrage/3 (letzter Schritt)
form.New("lead-3").Flow("lead", form.RequireFlow("/anfrage/1"), form.PublishOnFinish()).
	Textarea("note").
	Mail(form.Mail{Document: "/emails/lead", To: []string{"office@example.com"}}).
	Redirect("/danke")
```

- Der erste Schritt legt das Objekt als **unveröffentlichten Entwurf**
  an. Jeder weitere Schritt ergänzt dessen Felder (gleiches Mapping wie
  bei `SaveObject`, `MapTo`).
- Folgeschritte sind beim Aufruf mit den gespeicherten Werten
  vorbelegt; „Zurück“ zu einer früheren Seite funktioniert also.
- `PublishOnFinish()` veröffentlicht den Entwurf am Ende,
  `FinishFlow()` beendet den Ablauf ohne zu veröffentlichen.
- `RequireFlow(start)`: Wer eine Folgeseite ohne laufenden Ablauf
  aufruft (direkt verlinkt oder abgelaufen), landet auf der ersten
  Seite; beim Absenden mit der Meldung `flow_expired`.
- Platzhalter in Mails sehen nur die Werte des aktuellen Schritts.
  Für alle Werte: `Mail.Data` oder `s.MailData` in einem Hook setzen.

**Sicherheit:** Die Objekt-ID steht nie in der Seite oder in einem
Formularfeld. Der Server merkt sie sich in einem signierten
HttpOnly-Cookie (`tonkago-flow`, 6 Stunden ab dem letzten Schritt,
max. 5 parallele Abläufe pro Besucher). So kann niemand durch Ändern
einer ID den Entwurf eines anderen Besuchers lesen oder überschreiben.
Eigene Mehrschritt-Logik im Controller nutzt dasselbe über
`c.Flows[name]` (GET und POST) und `c.SetFlow(name, id)` (POST).

### Objekt anlegen

`SaveObject(klasse, ordner, opts…)`:

- Ordner: Platzhalter `{form}`, `{year}`, `{month}`, `{day}` (gilt auch für `ToAsset`). Fehlende Ordner werden angelegt.
- Schlüssel: aus `KeyFrom(felder…)`, z. B. `muster-max`. Ohne `KeyFrom` gilt `form-JJJJMMTT-HHMMSS`. Der Schlüssel wird bei Bedarf eindeutig gemacht.
- Status: unveröffentlicht. `Publish()` speichert das Objekt veröffentlicht.
- Felder: Formularfeld = Objektfeld, umbenennbar mit `MapTo`.
- Datei-Felder: die Asset-ID, oder eine Liste von IDs bei `MaxFiles > 1`.

Die Klasse muss existieren und die Felder kennen. Unbekannte Felder
lehnt die Objekt-Validierung ab.

Vorbelegung aus einem Objekt: `c.Form(def, site.WithObject(id))` liest
nur veröffentlichte Objekte. `site.WithValues(map)` belegt Felder direkt
vor, z. B. aus Query-Parametern.

### Mails und Platzhalter

`form.Mail` verweist auf ein E-Mail-Dokument aus dem Studio, über den
Pfad (`Document`) oder die ID (`DocumentID`).

| Feld | Bedeutung |
|---|---|
| `To`, `Cc`, `Bcc` | feste Empfänger. Ohne `To` und `ToField` gilt die Adresse „An“ des E-Mail-Dokuments |
| `ToField` | Adresse aus einem Email-Feld (Bestätigung an den Besucher) |
| `ReplyToField` | Antworten gehen an die eingegebene Adresse |
| `If` | Mail nur senden, wenn die Funktion `true` liefert (z. B. Checkbox „Kopie an mich“) |
| `Attach` | Uploads dieser Datei-Felder als Anhang (zusammen max. 20 MB) |
| `Data` | feste zusätzliche Platzhalter |

Im Betreff und in den Texten des E-Mail-Dokuments wird `{{ name }}`
ersetzt. Im Studio fügt der Button „Platzhalter“ der Wysiwyg-Toolbar
einen Platzhalter ein.

Verfügbare Platzhalter:

- jeder Feldname. Angezeigt wird das Label der Auswahl, Ja/Nein oder der Dateiname mit Größe.
- `all_fields`: Tabelle aller Felder.
- `form`, `date`, `page`, `page_path`, `object_id`, `object_path`.
- alles aus `Mail.Data` und `Submission.MailData`.

Werte werden HTML-escaped. Unbekannte Namen werden leer. Im Template des
Mail-Dokuments stehen die Werte unter `.Data.<name>`.

## Datei-Uploads

```go
File("anhang",
	form.Label("Anhang"),
	form.Accept("pdf", "jpg", "png"),   // Standard: pdf, jpg, jpeg, png, webp
	form.MaxSize(5<<20),                 // Standard 5 MB, Obergrenze 25 MB
	form.MaxFiles(3),                    // Standard 1, max. 20
	form.ToAsset("/Formulare/{form}/{year}"))
```

Ein Formular mit Datei-Feld wird automatisch als
`multipart/form-data` gesendet.

Der Server prüft:

- Anzahl, Größe und Endung;
- den **Inhalt**: PDF-Signatur, Bild-Sniffing, Textdateien als gültiges UTF-8 ohne NUL, Office- und ZIP-Container;
- bei Bildern zusätzlich das Decodieren des Headers mit einer Grenze von 50 Megapixeln.

Erlaubte Endungen: pdf, jpg/jpeg, png, gif, webp, txt, csv, docx, xlsx,
pptx, odt, ods, zip.

SVG und HTML sind bewusst nicht erlaubt (Skript-Träger). Dateinamen
werden bereinigt, z. B. `Lebenslauf Müller.pdf` → `Lebenslauf-Mueller.pdf`.

Verwendung:

- `ToAsset(ordner)` speichert die Datei als **privates** Asset. Fehlende Ordner werden angelegt, bei gleichem Namen wird ein Suffix (`-2`) angehängt. Assets ohne öffentlichen Verweis bleiben privat.
- `Mail.Attach` schickt die Datei als Anhang. Das funktioniert auch ohne Asset.
- Ohne beides bleibt die Datei nur für Hooks verfügbar (`s.Files("anhang")`).

Die Gesamtgröße eines Requests begrenzt `TONKAGO_FORM_UPLOAD_MAX_MB`
(Standard 20).

### Assets und Objekte direkt im Controller

Auch ohne Formular-Definition stehen in der Submit-Action
(`site.FormContext`) zur Verfügung:

- `c.Assets.Upload(c, site.AssetUpload{Folder, Filename, Data})`: Upload als System. Endung und Inhalt werden wie oben geprüft. Das Asset ist privat.
- `c.Objects`: `Create`, `Update`, `Publish`, `EnsureFolder`, `UniqueKey` und mehr, mit Klassen-Validierung.

In der GET-Action (`site.Context`) ist `c.Objects` nur lesend.

Eingaben aus Requests müssen dabei selbst validiert werden. Am
einfachsten über eine `form.Definition`.

## Sicherheit gegen Bots

| Schutz | Standard | Abschalten / Ändern |
|---|---|---|
| CSRF-Token (signiert, an das Cookie gebunden) | immer | – |
| Rate-Limit pro Client-IP | immer | – |
| Honeypot (unsichtbares Feld, Name pro Formular per HMAC) | an | `NoHoneypot()` |
| Zeitfalle (Zeitstempel aus dem signierten Token) | 3 s | `MinDuration(d)` |
| JS-Token (setzt `forms.js` beim Absenden) | aus | `RequireJS()` (Besucher ohne JS können nicht senden) |
| Link-Grenze in Texten | 3 | `MaxLinks(n)`, `-1` = aus |
| Wortsperre | – | `Block("casino", …)` |
| Captcha | aus | `Captcha()` |

Reaktion auf einen Treffer:

- Honeypot: scheinbarer Erfolg, nichts wird verarbeitet, der Treffer wird geloggt.
- Zeitfalle, JS, Captcha, Links und Wortsperre: eine Meldung an der Fehlerbox des Formulars.
- Ist ein Captcha verlangt, aber nicht konfiguriert, wird nicht gesendet (fail closed) und ein Fehler geloggt.

### Captcha

Die Prüfung läuft serverseitig beim Anbieter mit einem Timeout von 5 s.
Geprüft werden Erfolg und Hostname, bei reCAPTCHA v3 zusätzlich Action
(= Formularname) und Score.

| Variable | Werte |
|---|---|
| `TONKAGO_CAPTCHA_PROVIDER` | `recaptcha-v3`, `recaptcha-v2`, `turnstile`, `hcaptcha` |
| `TONKAGO_CAPTCHA_SITE_KEY` | öffentlicher Schlüssel |
| `TONKAGO_CAPTCHA_SECRET` | geheimer Schlüssel |
| `TONKAGO_CAPTCHA_MIN_SCORE` | nur v3, Standard `0.5` |

Das Widget bzw. Skript des Anbieters bindet `End` automatisch ein.
Hinweis: Die Content-Security-Policy muss die Domain des Anbieters
erlauben, sofern eine gesetzt ist.

## Mehrsprachigkeit

Jeder Text (Label, Placeholder, Help, Meldungen, Flash, Submit-Label,
`Pattern`-Meldung) wird für die Sprache des Dokuments nachgeschlagen.
Gibt es den Schlüssel, gilt die Übersetzung; sonst wird der Text
unverändert ausgegeben. `form.Label("form.contact.name")` und
`form.Label("Name")` funktionieren also beide.

Fehlermeldungen, Reihenfolge:

1. `Message(code, …)` am Feld;
2. `Messages(map)` an der Definition;
3. Übersetzungsschlüssel `form.<code>` (z. B. `form.required`);
4. eingebaute Texte (de, en, fr, it, es).

`{n}` steht für die Grenze (Länge, Anzahl, Größe).

Codes: `required`, `email`, `url`, `tel`, `number`, `date`, `min_len`,
`max_len`, `min`, `max`, `pattern`, `choice`, `invalid`, `spam`,
`too_fast`, `captcha`, `captcha_unavailable`, `js`, `file_type`,
`file_size`, `file_count`, `file_invalid`, `file_again`, sowie die
UI-Texte `submit`, `choose`, `yes`, `no`, `invalid_summary`,
`failed` (Verarbeitungsfehler bei `OnError`) und `flow_expired`.

## Gestaltung

`End` bindet `/_tonkago/forms.css` einmal pro Seite ein. Das CSS ist
neutral und über Variablen anpassbar, z. B. `--tf-border`,
`--tf-error`, `--tf-radius`, `--tf-gap`.

`Unstyled()` lässt das Stylesheet weg. `FormClass("…")` setzt eine
Klasse auf `<form>`, `Class("…")` setzt eine Klasse auf den Feld-Wrapper.

Feld-IDs folgen dem Schema `tf-<form>-<feld>`. Fehler werden über
`aria-invalid` und `aria-describedby` angebunden. Die Fehlerbox hat
`role=alert`.

## Vorschau im Studio

In der Vorschau und im Editor wird das Formular deaktiviert dargestellt.
Absenden ist dort nicht möglich.

## Grenzen

- POST ist nur auf Seiten möglich, deren Controller eine Submit-Action
  hat. Auf unbekannten Hosts (Domain keiner Site zugeordnet) nimmt der
  Core POST nur für `/` an. Für lokale Tests deshalb eine Domain der
  Site verwenden, z. B. über `/etc/hosts`.
- Das Template der Seite bestimmt das Dokument. Ein Action-Controller
  liefert nur die Vorgabe `site/documents/<action>.html` für neue
  Seiten.
- Generator im Studio (Formulare ohne Go-Code zusammenklicken): nicht
  im Core, später als Bundle denkbar.
