# Block-/Scheduled-Block-Grundlage (nicht integriert)

`internal/core/block_schedule.go` enthält ausschließlich eine zeitliche
Intervallberechnung, kein Editable und kein Speicherformat. Ein Intervall
ist `[start, end)`; Grenzen sind optional. Nichtleere Grenzen müssen ein
RFC3339-Zeitpunkt mit Sekunden, explizitem bekanntem Offset und höchstens
neun Nachkommastellen sein. `-00:00`, lokale Uhrzeiten ohne Offset und
gleiche oder vertauschte Grenzen werden abgelehnt. `VisibleAt` und
`NextTransition` nehmen die Zeit vom Aufrufer entgegen; sie lesen keine
Systemuhr. `NextTransition` liefert die nächste Grenze strikt nach dieser
Zeit, auch für aktuell unsichtbare Inhalte.

## Integrationsblocker

Ein echtes Block-Editable ist noch nicht sicher anschließbar:

* `DocumentView` adressiert Editables bisher über flache Namen. `.Area`
  ist ein eigenes Areabrick-Format (`areas:<name>`, `type=block`), dessen
  Bricks Daten direkt im Area-JSON halten. Es gibt keinen Block-Scope für
  wiederholte Template-Editables. Einen weiteren Typ `block` oder einen
  `areas:`-Namen dafür zu verwenden, würde beide Formate verwechseln.
* `DocumentTab` serialisiert beim Autosave/Speichern/Publish den gesamten
  Stand; der Editor verwaltet flache Editables und Areas getrennt. Neue
  Zeilen, die er nicht verlustfrei liest und zurückschreibt, können beim
  nächsten vollständigen Save verloren gehen. Löschen und Duplizieren
  einer Blockzeile müssen sämtliche Nachfahren atomar behandeln.
* Validierung, Sanitizer und Abhängigkeits-/Löschschutz sind nach
  Editable-Typ bzw. Area-Form spezialisiert. Verschachteltes JSON würde
  insbesondere WYSIWYG-Sanitizing und Referenzprüfungen umgehen; die
  Rechteprüfung muss auch für Inhalte versteckter Zeilen gelten.
* Der SSR-Cache wird vor dem Laden des Dokuments gelesen und sendet
  `Cache-Control: public, max-age=60`. Ein Renderwechsel durch Zeitablauf
  invalidiert ihn nicht. Auch externe Caches können damit veraltete
  Inhalte ausliefern.

## Erforderliche nächste Schritte

1. Einen eindeutigen Block-Typ und ein versioniertes, streng validiertes
   Strukturformat festlegen, das ausschließlich Reihenfolge, stabile,
   kollisionsfreie Zeilen-IDs und optionale Zeitgrenzen beschreibt.
   Unterinhalte als typisierte Editable-Zeilen behalten und jeden
   Block-/Zeilenpfad reversibel und kollisionsfrei namespacen; bestehende
   Namen dürfen nicht überlagert werden. Verschachtelte Blöcke, fehlende
   oder fremde Nachfahren, doppelte IDs/Namen und Größen-/Tiefengrenzen
   explizit prüfen. Unbekannte Daten niemals still verwerfen.
2. Renderer-Scopes und Editor gemeinsam anschließen: Zeilen hinzufügen,
   verschieben, löschen und kopieren; verschachtelte Inhalte und deren
   Typen vollständig erhalten. Entwurf, Autosave, Publish, Restore,
   Tabwechsel und konkurrierende Schreibvorgänge prüfen. Das Template
   muss für jede Zeile einen eigenen Scope und stabile Marker erhalten.
   Editmode zeigt auch außerhalb des Intervalls liegende Zeilen.
3. Bestehende typbezogene Validierung, Berechtigungsprüfung, Sanitizer,
   Abhängigkeitsanzeige und Löschschutz für alle zugehörigen Zeilen in
   Draft und Live ausführen. Tests für bösartiges HTML und geschützte
   Referenzen in tiefen und zeitlich versteckten Zeilen ergänzen.
4. Im UI lokale Datum-/Uhrzeiteingaben mit expliziter Zeitzone auflösen;
   nicht existierende und mehrdeutige DST-Zeiten erfordern eine explizite
   Behandlung. Zeitpunkte als solche verlustfrei roundtrippen, nicht als
   Tagesdatum oder implizite Server-Zeitzone.
5. Cache zuerst konservativ für betroffene Seiten einschließlich
   HTTP-/Proxy-Caching deaktivieren. Für spätere kontrollierte Freigabe
   alle Grenzen einschließlich versteckter Zeilen berücksichtigen, eine
   einheitliche Renderzeit verwenden und nach dem Rendern erneut prüfen:
   wurde eine Grenze währenddessen überschritten, neu rendern oder nicht
   cachen. SSR-TTL und HTTP-/Proxy-Lebensdauer dürfen niemals über die
   nächste Grenze hinausreichen; auch Cache-Hits benötigen die tatsächlich
   verbleibende Lebensdauer statt eines festen `max-age`. Bei Publish und
   Änderungen bestehende Cacheeinträge invalidieren.
6. End-to-end Tests mit kontrollierter Uhr für Start/Ende, unterschiedliche
   Offsets und DST, Grenzübertritt während Rendering, Cache-Hits und
   HTTP-Header ergänzen; dazu verschachtelten Inhalt, Kopieren/Löschen,
   Sortierung und vollständige Speicher-/Restore-Roundtrips testen.

Diese Grundlage aktiviert weder Block noch Scheduled Block und bietet
keine Template- oder Studio-Oberfläche.
