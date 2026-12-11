# OpenPrintTag für Flipper Zero (Momentum FW)

Liest, bearbeitet und schreibt Prusa **OpenPrintTag** NFC-Tags (ISO 15693 / NFC-V, NXP ICODE SLIX2).
Gebaut gegen das Momentum-SDK `mntm-012` (API 87.1).

## Installation
- `dist/openprinttag.fap` auf die SD-Karte nach `apps/NFC/` kopieren, **oder**
- Flipper per USB verbinden und im Projektordner `ufbt launch` ausführen.

Neu bauen:
```
ufbt update --index-url=https://up.momentum-fw.dev/firmware/directory.json --channel=release
ufbt
```

## Funktionen
| Menü | Was es tut |
|---|---|
| Read tag | Tag lesen, Layout (CC → NDEF → `application/vnd.openprinttag` → meta/main/aux) parsen |
| View data | Alle Felder lesbar inkl. Restgewicht (actual/nominal weight − consumed) |
| Edit material (main) | Alle 60 Main-Felder: Enums (Materialtyp …), Tags/Zertifikate (Mehrfachauswahl), Farben (RGBA), Lab, Temperaturen, Gewichte, Datum (YYYYMMDD), UUIDs, GTIN … |
| Edit usage (aux) | consumed_weight, workgroup, Lagerort, Kaufpreis/-datum … |
| Write to tag | Schreibt nur geänderte 4-Byte-Blöcke und liest jeden zur Prüfung zurück. Hat der Tag kein OpenPrintTag-Layout, wird er wie mit Prusas `nfc_initialize.py` formatiert (aux 32 B, Zählerblock 79 bleibt unberührt) |
| New empty data | Leerer Datensatz (Material class = FFF) |
| Save / Load file | `.opt`-Rohabbild in `apps_data/openprinttag/`; Laden kann auch `.nfc`-Dumps der Flipper-NFC-App |

Unbekannte Felder/Enum-Werte bleiben beim Zurückschreiben erhalten (wie von der Spezifikation verlangt).
Meta-Sektion und Regionsgrößen werden nie verändert.

## Hinweise
- Mit Passwort geschützte Tags (`protect_page_unlockable`): der Main-Bereich ist schreibgeschützt; das Schreiben bricht dann mit einer Meldung ab. Aux bleibt beschreibbar.
- Wenn du Daten auf einen *anderen* Tag schreibst, wird `instance_uuid` entfernt (sie gehört zur UID des Original-Tags).
- Kommazahlen werden wie in der Prusa-Referenz als half/float32 gespeichert (z. B. 1.24 → 1.2402).

## Dateien
- `opt_core.c` – CBOR-Codec, NDEF/TLV-Layout, Initialisierung (plattformunabhängig, gegen Prusas Testvektoren getestet)
- `opt_fields.c` – Felddefinitionen und Enum-Tabellen
- `opt_nfc.c` – NFC-V lesen/schreiben (eigener WRITE-SINGLE-BLOCK-Frame, da mntm-012 keine Write-API exportiert)
- `opt_scenes.c`, `opt_app.c` – UI
