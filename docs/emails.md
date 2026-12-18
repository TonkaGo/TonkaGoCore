# E-Mails

E-Mails sind Dokumente: Redakteure gestalten sie im Studio, dein Code verschickt
sie. Der Core sendet einzelne Mails. Newsletter an viele Empfänger übernimmt das
Bundle [TonkaGoNewsletter](https://github.com/TonkaGo/TonkaGoNewsletter).

## Versand einrichten

```bash
TONKAGO_SMTP_HOST=smtp.example.com
TONKAGO_SMTP_PORT=587
TONKAGO_SMTP_USERNAME=…
TONKAGO_SMTP_PASSWORD=…
TONKAGO_SMTP_FROM=website@example.com
```

Zum Testen:

- `TONKAGO_MAIL_DEBUG_TO=ich@example.com` leitet **alle** Mails an diese Adresse
  um, auch Kopien.
- [Mailpit](deployment.md#local-email-tests-with-mailpit) fängt Mails lokal ab.

## Vorlage

`templates/site/emails/welcome.html`:

```html
<h1>{{ .Doc.Editable.Input "headline" }}</h1>
{{ .Doc.Editable.Wysiwyg "text" }}
<p>Ihre Bestellnummer: {{ .Data.order }}</p>
```

Im Studio ein Dokument vom Typ **E-Mail** anlegen, die Vorlage wählen und unter
**E-Mail-Einstellungen** Betreff, Absender, Empfänger, CC, BCC und
Antwortadresse eintragen.

**Platzhalter:** Im Betreff und in den Texten ersetzt TonkaGo `{{ name }}` durch
den Wert aus `Data`. Im Template steht derselbe Wert unter `.Data.name`. Werte
werden maskiert, unbekannte Platzhalter bleiben leer. Beim Testversand
aus dem Studio gibt es keine Daten, dort bleiben die Platzhalter sichtbar.

**Inky:** Tags wie `<container>`, `<row>` und `<button>` werden beim Versand in
tabellenbasiertes HTML übersetzt, siehe
[template-helpers.md](template-helpers.md#inky-email-markup-optional).

## Senden

Aus einem Formular, ohne eigenen Code: siehe
[forms.md](forms.md#mails-und-platzhalter).

Aus einem Controller:

```go
_, err := c.Email.Send(c, site.EmailMessage{
	DocumentPath: "/emails/bestellung",
	Recipients:   []string{c.Field("email")},
	Data:         map[string]any{"name": c.Field("name"), "order": "A-1001"},
	Attachments: []site.EmailAttachment{
		{Filename: "agb.pdf", ContentType: "application/pdf", Data: pdf},
	},
})
```

| Feld | Ohne Angabe |
|---|---|
| `Recipients` | Empfänger „An“ des Dokuments |
| `Cc`, `Bcc`, `ReplyTo` | Werte des Dokuments |
| Absender | Dokument, dann Website, dann `TONKAGO_SMTP_FROM` |

Anhänge sind zusammen bis 20 MB möglich. Das Dokument muss veröffentlicht sein.

**Unklarer Ausgang:** Bricht die Verbindung nach der Übergabe ab, meldet `Send`
einen `*site.DeliveryUnknown`. Die Mail kann trotzdem angekommen sein. Sende in
dem Fall nicht automatisch erneut.

Im Studio: **Mehr → Test senden** schickt an eine Testadresse, **E-Mail jetzt
senden** an die eingetragenen Empfänger.

## E-Mail-Log

**Verwaltung → Kommunikation → E-Mail-Log** zeigt jede Mail mit Status,
Empfängern, Parametern und Vorschau. Passwörter, Tokens und Einmal-Links sind
durch `•••` ersetzt, Anhänge nur mit Namen aufgeführt.

Aufbewahrt werden die neuesten 100 000 Mails. Anzahl und Alter lassen sich unter
**Systemeinstellungen → Versionen** ändern. Das Log enthält personenbezogene
Daten, setze bei Bedarf ein Höchstalter.

## Ereignisse

`mail.sent` und `mail.failed` stehen auf dem [Event-Bus](events.md) bereit, zum
Beispiel für Benachrichtigungen.

## Wenn nichts ankommt

| Prüfen | Wo |
|---|---|
| Steht die Mail im Log, mit welchem Status? | E-Mail-Log |
| Ist eine Umleitung aktiv? | `TONKAGO_MAIL_DEBUG_TO` |
| Lehnt der Server unverschlüsselte Verbindungen ab? | `TONKAGO_SMTP_REQUIRE_TLS` |
| Landet sie im Spam? | SPF, DKIM und DMARC der Absenderdomain |
