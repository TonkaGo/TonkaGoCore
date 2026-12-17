# Gesperrte Klassenfelder und Admin-Modus

Ein Feld einer Klasse kann **gesperrt** werden („nicht editierbar“). Das Studio zeigt es dann
schreibgeschützt an, und die Studio-API lehnt Änderungen ab. Nur **Code** (Controller, Bundles,
Importe über `bundlehost`) oder ein Admin im **Admin-Modus** darf es ändern.

## Sperren

- Klasseneditor → Feld wählen → Häkchen **Gesperrt (nicht editierbar)**, oder in der Klassendefinition
  `"locked": true`.
- Felder vom Typ `newsletterconfirmed` (Double-Opt-in-Bestätigung) sind **immer** gesperrt. Die
  Bestätigung soll nur der Bestätigungslink setzen.

```json
{ "name": "sku", "type": "input", "locked": true }
```

## Was gilt wo

| Schreibender | Gesperrtes Feld |
|---|---|
| Code ohne Studio-Kontext (`bundlehost`, eigene Services) | frei änderbar |
| Studio (Speichern, Patch, Neu anlegen, Grid, CSV-Import) | unverändert gespeichert; ein abweichender Wert ergibt einen Fehler |
| Studio im Admin-Modus mit Recht `objects.admin_mode` | änderbar |

Ein fehlendes gesperrtes Feld im Speichern-Body wird mit dem gespeicherten Wert ergänzt. Beim Anlegen
muss es leer bleiben. Ein Wiederherstellen einer alten Version und Vererbung (Overrides) gehen nicht durch
diese Prüfung.

## Admin-Modus

1. Im Rollen-Editor das Recht **Gesperrte Objektfelder im Admin-Modus ändern** (`objects.admin_mode`)
   vergeben. Admins haben es immer.
2. Im Objekt unten **Mehr → Admin-Modus aktivieren**. Ein Hinweis erscheint, die gesperrten Felder (und
   Grid-Zellen) sind editierbar. **Mehr → Admin-Modus beenden** schaltet zurück.
3. Der Modus gilt nur im Speicher des Browsers (nach einem Neuladen aus). Der Browser sendet den Header
   `X-Tonkago-Admin-Mode: 1`. Der Server prüft zusätzlich das Recht, der Header allein genügt nicht.
