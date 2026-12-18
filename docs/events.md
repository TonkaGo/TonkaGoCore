# Event-Bus

Der Event-Bus verteilt alles, was im System passiert, an Abonnenten:
Suche, Automationen (KI-Bundle), eigene Bundles und das Projekt. Er
ersetzt die frühere Zustellung über den Studio-Hub, die bei Last Events
verwerfen konnte.

## Wie es funktioniert

1. **Before-Events** sind die bekannten Lifecycle-Hooks (`WithHook`,
   `HookProvider`). Sie laufen synchron vor einer Änderung und können
   sie mit einem Fehler verhindern (Veto). Sie werden nicht gespeichert.
2. **After-Events** schreibt der Host zuerst in die Outbox-Tabelle
   `event_log` (Migration `0078`).
3. Ein Zustell-Worker übergibt die Events in id-Reihenfolge an jede
   Subscription. Pro Abonnent merkt sich `event_cursors` die Position.
   - Die Zustellung übersteht Neustarts. Garantie: mindestens einmal.
   - Läuft ein Handler mit Fehler, wird dasselbe Event später erneut
     zugestellt (Backoff 2 s, 4 s, 8 s …). Nach 5 Versuchen wird es
     übersprungen und protokolliert.
   - Bei mehreren Instanzen stellt dank Advisory-Lock nur eine zu.
   - Die Zustellung läuft etwa 2 s hinter dem Schreiben her. Ein Event,
     dessen Transaktion noch offen ist, wird so nicht übersprungen.
4. Eine **neue Subscription** beginnt nach dem neuesten Event. Sie
   spielt die Historie nicht ab.
5. Das Log wird nach 30 Tagen bereinigt.

## Ereignisse

| Name | Wann | Daten (`data`) |
|---|---|---|
| `document.create`, `document.save`, `document.publish`, `document.unpublish`, `document.delete`, `document.move`, `document.rename` | Seiten-Lebenszyklus (gleiche Punkte wie die Hooks) | `save`: `changes` (geänderte Editables); `move`/`rename`: `old_path` |
| `object.*` (gleiche Aktionen) | Objekte | `save`: `changes` (geänderte Felder); `move`/`rename`: `old_path` |
| `asset.*` (gleiche Aktionen) | Assets | `move`/`rename`: `old_path` |
| `document.convert`, `document.lock` | Typwechsel, Bearbeitungssperre | wie im Studio-Event |
| `form.submitted` | Formular abgeschickt | `form`, `object_id`, `path` (keine Feldwerte) |
| `newsletter.confirmed`, `newsletter.unsubscribed` | Double-Opt-in bestätigt, Abmeldung (Newsletter-Bundle) | – |
| `newsletter.campaign.scheduled`, `.started`, `.paused`, `.resumed`, `.completed`, `.cancelled`, `.failed` | Kampagne geplant, gestartet, pausiert, fortgesetzt, abgeschlossen, abgebrochen; `failed` = vom Versand selbst angehalten (Newsletter-Bundle) | `campaign_id`, `site_id`, `document_id`, `status`, `subject`, `recipients`, `sent`, `failed` (Anzahlen), `reason` (bei Pause), `scheduled_at` |
| `mail.sent`, `mail.failed` | Mail versendet, fehlgeschlagen | `document_id`, `subject`, `recipients` (Anzahl), `status`, `system` |
| `page.not_found` | Seite mit 404 beantwortet | `path`, `host` |
| `search.no_results` | Suche ohne Treffer (erste Seite) | `query` (max. 100 Zeichen) |
| `job.failed` | Cron-Job oder Hintergrund-Job fehlgeschlagen | `job`, `bundle` bzw. `job_id`, `error` |
| `security.login`, `security.login_failed`, `security.password_change_failed` | Anmeldung | `username`, `ip`, `locked` |
| `custom.*` | eigene Ereignisse aus Controllern | frei (JSON, max. 16 KB) |
| `<bundle>.*` | eigene Ereignisse aus Bundles | frei |

Jedes Event hat außerdem `kind`, `element_id`, `path`, `user_id`,
`source` (`core`, `public`, `controller`, `bundle`), `origin`, `depth`
und `time`.

### Sicherheitsereignisse

- `security.*` sehen im Studio nur Admins.
- Sie gehen nur an Subscriptions mit `Security: true`. Ein `*` schließt
  sie aus, die Automationen erhalten sie also nie.

### Schutz vor Missbrauch und Schleifen

- **Rate-Limit:** Öffentliche Events (404, Suche, Formular)
  und Controller-Events sind pro Name begrenzt: Burst 120, danach 2 pro
  Sekunde. Mehr wird verworfen.
- **Kettentiefe:** Arbeit, die ein Event auslöst, markiert ihren Kontext
  mit `WithEventOrigin`. Events daraus tragen die Herkunft und
  Tiefe + 1. Ab Tiefe 8 verwirft der Bus sie. Die Automationen begrenzen
  selbst auf 3.
- **Größe:** `data` darf höchstens 16 KB groß sein, sonst steht dort
  nur `{"truncated": true}`.

## Eigene Ereignisse aus Controllern

```go
func (Shop) Checkout(c *site.Context) error {
	// … Bestellung speichern …
	_ = c.Emit("order.paid", map[string]any{"order": orderID, "total": total})
	return c.Render()
}
```

- Der Name wird zu `custom.order.paid`.
- Format des Namens: Kleinbuchstaben mit Punkten.
- Vorschauen senden nichts.
- `site.FormContext` hat dieselbe Methode.

## Bundles

- **Empfangen:** Das Interface `tonkago.EventSubscriber` liefert
  `EventSubscriptions() []tonkago.EventSubscription`, jeweils mit
  `Name`, `Pattern` und `Handle`.
- **Senden:** Über `bundle.EventHost` (Typprüfung auf den Host):
  `EmitEvent(ctx, "shop.order.paid", data)`. Die Host-Namensräume
  `document`, `object`, `asset`, `security`, `form`, `mail`, `page`,
  `search`, `job`, `system` und `custom` sind gesperrt.
- **Muster** sind eine Komma-Liste aus exakten Namen, `bereich.*` und
  `*`. Zum Prüfen gibt es `tonkago.MatchEventPattern`.
- **Handler** sollen schnell sein, mit einem Timeout von 30 s.
  - Längere Arbeit in eine eigene Warteschlange legen, so wie es die
    Automationen tun.
  - Weil Events mehrfach ankommen können, muss die Verarbeitung
    idempotent sein, zum Beispiel über die `id` des Events.

Im Projekt geht das mit `tonkago.WithEventSubscription(...)`.

## Studio

- **Verwaltung → Wartung → Ereignis-Log:**
  - Zeigt die neuesten Events, filterbar nach Name (`document.*`,
    `form.submitted`).
  - Ein Klick öffnet das betroffene Element.
- **Recht:** `events.view` (Rollen & Rechte).
- **Nur für Admins:** Sicherheitsereignisse und der Zustand der
  Abonnenten (offen, Fehler).

### API

- `GET /admin/api/v1/event-log?name=&kind=&element=&before=&limit=`
- `GET /admin/api/v1/event-log/subscribers` (nur Admin)
