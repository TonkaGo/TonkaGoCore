# Benutzer, Rollen und Rechte

Grundsatz: **Was nicht erlaubt ist, ist verboten.** Benutzer bekommen Rechte über
Rollen. Wer mehrere Rollen hat, darf alles, was eine davon erlaubt.
Administratoren dürfen alles.

## Zwei Arten von Rechten

### Arbeitsbereiche: was man an Inhalten darf

Eine Rolle bekommt Rechte auf einen **Pfad** und alles darunter, getrennt für
Dokumente, Assets und Objekte.

| Recht | Erlaubt |
|---|---|
| Auflisten | Element im Baum sehen |
| Ansehen | öffnen |
| Erstellen | darunter neue anlegen |
| Speichern | ändern, Versionen löschen |
| Veröffentlichen | online stellen und zurückziehen |
| Umbenennen | umbenennen und verschieben |
| Löschen | in den Papierkorb legen |

### Globale Rechte: welche Funktionen man nutzt

| Schlüssel | Erlaubt |
|---|---|
| `users.manage` | Benutzer und Rollen |
| `classes.manage` | Klassen, Feldsammlungen |
| `languages.manage` | Sprachen |
| `assets.upload` | Dateien hochladen |
| `settings.manage` | Systemeinstellungen, Routen, Weiterleitungen, Wartung |
| `objects.admin_mode` | [gesperrte Objektfelder](class-fields.md) ändern |
| `theme.files` | Templates, Layout, Theme-CSS/JS und Bricks bearbeiten |
| `events.view` | Ereignis-Log ansehen (Sicherheitsereignisse sehen nur Admins) |

Bundles ergänzen eigene Rechte, zum Beispiel `newsletters.manage`, `seo.manage`
oder `ai.content`. Sie erscheinen im Rollen-Editor in einer eigenen Gruppe.

Zusätzlich kann eine Rolle festlegen, **welche Klassen** man anlegen darf. Ohne
Angabe sind alle erlaubt.

## Beispiel: Redaktion für einen Bereich

Eine Person soll News schreiben, aber nicht veröffentlichen:

| Bereich | Pfad | Rechte |
|---|---|---|
| Dokumente | `/news` | Auflisten, Ansehen, Erstellen, Speichern |
| Assets | `/news` | Auflisten, Ansehen, Erstellen |
| Objekte | `/news` | Auflisten, Ansehen, Erstellen, Speichern |

Dazu das globale Recht **Assets hochladen** und als erlaubte Klasse `News`.

Für die Freigabe eine zweite Rolle mit **Veröffentlichen** auf denselben Pfaden
anlegen. Den Stand der Abstimmung zeigt ein
[Workflow](documents.md#workflows).

## Benutzer anlegen

Im Studio unter **Benutzer & Rechte** oder auf der Konsole:

```bash
export TONKAGO_USER_PASSWORD='…'
tonkago user create anna anna@example.com "Anna Muster"          # normale Person
tonkago user create root root@example.com "Admin" --admin        # Administrator
tonkago user reset-password anna
```

**Passwörter** brauchen mindestens 12 Zeichen, ein Sonderzeichen und drei
Zeichenarten. Häufige Passwörter, Tastaturmuster und der eigene Name werden
abgelehnt.

## Anmeldung absichern

| Methode | Einrichten |
|---|---|
| Passkey (Fingerabdruck, Sicherheitsschlüssel) | jede Person im Profil; braucht eine echte Domain |
| Code per E-Mail als zweiter Faktor | jede Person im Profil |
| Firmenkonto (OpenID Connect) | `TONKAGO_OIDC_*`, siehe [deployment.md](deployment.md#authentication-oidc-passkeys-second-factor) |
| Passwort ganz abschalten | `TONKAGO_PASSWORD_LOGIN_DISABLED=true` |

**Gerät verloren?** Ein Administrator setzt den zweiten Faktor unter
**Benutzer → Person → 2FA zurücksetzen** zurück.

## Rechte im eigenen Code

Controller der Website laufen mit Systemrechten: Sie prüfen selbst, was ein
Besucher darf. Bundle-Seiten im Studio prüfen mit `host.Can` bzw. den Rechten im
Manifest, siehe [bundles.md](bundles.md#feine-rechte-eigene-rechte-gruppe).
