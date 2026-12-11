# OpenPrintTag for Flipper Zero

[English](#english) · [Deutsch](#deutsch)

---

## English

Read, edit and write Prusa **OpenPrintTag** NFC filament tags with a **Flipper Zero**: on the Flipper
itself, from a PC, or from **Prusa Connect** on a Raspberry Pi.

OpenPrintTag is Prusa's open format for NFC tags on filament spools (NFC-V / ISO 15693, NXP ICODE SLIX2).
It stores the material, colour, temperatures, weights and how much filament is left.

### What is in this repository

| Folder | What it is | Runs on |
|---|---|---|
| [`openprinttag/`](openprinttag/) | Flipper Zero app: read, view, edit and write tags directly on the Flipper | Flipper Zero, Momentum firmware |
| [`openprinttag-pc/`](openprinttag-pc/) | PC app with a web interface; the Flipper is the NFC reader/writer over USB or Bluetooth | Windows, Linux (Python 3.10+) |
| [`openprinttag-connect/`](openprinttag-connect/) | Extension for **Prusa Connect Local**: the tag editor in Connect, linked to the spools of the Materials module | wherever Prusa Connect Local runs (Raspberry Pi, Linux, Windows) – on a local device the Flipper is plugged into or near |

The PC app and the Connect extension both use the Flipper app in its PC mode, so install the Flipper app first.

### Features

- All fields of the OpenPrintTag specification: material, colours, properties, weights, temperatures,
  spool, dates, UUIDs, resin, plus the usage area (consumed / remaining weight).
- Unknown fields are kept when writing; blank tags are formatted like Prusa's reference tool.
- Only changed blocks are written and read back for verification; the SLIX2 counter block is never touched.
- Optional UID check: only write back to the same tag.
- Import `.bin` and Flipper `.nfc` dumps, export `.bin`.
- Connect extension: add a tag as a Materials spool, link tags to spools, sync the remaining weight,
  pair the Flipper over Bluetooth from the page (Linux).

### Quick start

1. **Flipper app** – build and install it with
   `ufbt launch` in [`openprinttag/`](openprinttag/) (the app lands in `apps/NFC/`). Details: [openprinttag/README.md](openprinttag/README.md).
2. **PC app** – double-click `openprinttag-pc/start.bat`; the browser opens on http://127.0.0.1:8765.
   Details: [openprinttag-pc/README.md](openprinttag-pc/README.md).
3. **Prusa Connect** – install the extension in Connect (Extensions) or from a release folder.
   Details: [openprinttag-connect/README.md](openprinttag-connect/README.md).

Every part's interface is available in English (default) and German; the guides in the subfolders are bilingual too.

### Status

| | |
|---|---|
| Flipper app | tested on hardware (Momentum `mntm-012`) |
| PC app over USB | tested on hardware: read, write, edit |
| Connect extension over USB | tested on Windows with Prusa Connect Local 0.1.0-beta.3 |
| Bluetooth | tested on hardware: Windows and Raspberry Pi |

### License

[MIT](LICENSE) © 2026 Fynnoverse.

The OpenPrintTag field definitions and the reference codec come from Prusa Research
([OpenPrintTag](https://github.com/prusa3d/OpenPrintTag)), also MIT. OpenPrintTag, Prusa and Prusa Connect
are trademarks of Prusa Research a.s.; this project is not affiliated with or endorsed by Prusa Research.
Flipper Zero is a trademark of Flipper Devices Inc.

---

## Deutsch

Prusa-**OpenPrintTag**-NFC-Tags auf Filamentspulen lesen, bearbeiten und schreiben – mit einem
**Flipper Zero**: direkt auf dem Flipper, vom PC aus oder in **Prusa Connect** auf einem Raspberry Pi.

OpenPrintTag ist Prusas offenes Format für NFC-Tags auf Filamentspulen (NFC-V / ISO 15693, NXP ICODE SLIX2).
Darauf stehen Material, Farbe, Temperaturen, Gewichte und wie viel Filament noch übrig ist.

### Inhalt des Repositorys

| Ordner | Was es ist | Läuft auf |
|---|---|---|
| [`openprinttag/`](openprinttag/) | Flipper-Zero-App: Tags direkt am Flipper lesen, anzeigen, bearbeiten und schreiben | Flipper Zero, Momentum-Firmware |
| [`openprinttag-pc/`](openprinttag-pc/) | PC-App mit Weboberfläche; der Flipper dient per USB oder Bluetooth als Lese-/Schreibgerät | Windows, Linux (Python 3.10+) |
| [`openprinttag-connect/`](openprinttag-connect/) | Erweiterung für **Prusa Connect Local**: der Tag-Editor in Connect, verknüpft mit den Spulen des Materials-Moduls | überall, wo Prusa Connect Local läuft (Raspberry Pi, Linux, Windows) – auf einem lokalen Gerät, an dem der Flipper hängt oder in dessen Nähe er ist |

PC-App und Connect-Erweiterung nutzen die Flipper-App in ihrem PC-Modus – die Flipper-App also zuerst installieren.

### Funktionen

- Alle Felder der OpenPrintTag-Spezifikation: Material, Farben, Eigenschaften, Gewichte, Temperaturen,
  Spule, Daten, UUIDs, Resin, dazu der Verbrauchsbereich (verbrauchtes / restliches Gewicht).
- Unbekannte Felder bleiben beim Schreiben erhalten; leere Tags werden wie mit Prusas Referenzwerkzeug formatiert.
- Nur geänderte Blöcke werden geschrieben und zur Prüfung zurückgelesen; der SLIX2-Zählerblock bleibt unberührt.
- Optionale UID-Prüfung: nur auf denselben Tag zurückschreiben.
- Import von `.bin` und Flipper-`.nfc`-Dumps, Export als `.bin`.
- Connect-Erweiterung: Tag als Materials-Spule anlegen, Tags mit Spulen verknüpfen, Restgewicht abgleichen,
  Flipper per Bluetooth direkt auf der Seite koppeln (Linux).

### Schnellstart

1. **Flipper-App** – bauen und installieren mit `ufbt launch` in
   [`openprinttag/`](openprinttag/) (die App landet in `apps/NFC/`). Details: [openprinttag/README.md](openprinttag/README.md).
2. **PC-App** – `openprinttag-pc/start.bat` doppelklicken; der Browser öffnet sich auf http://127.0.0.1:8765.
   Details: [openprinttag-pc/README.md](openprinttag-pc/README.md).
3. **Prusa Connect** – Erweiterung in Connect unter Extensions installieren oder aus einem Release-Ordner.
   Details: [openprinttag-connect/README.md](openprinttag-connect/README.md).

Alle Teile sind auf Englisch (Standard) und Deutsch bedienbar; auch die Anleitungen in den Unterordnern sind zweisprachig.

### Stand

| | |
|---|---|
| Flipper-App | auf Hardware getestet (Momentum `mntm-012`) |
| PC-App über USB | auf Hardware getestet: lesen, schreiben, bearbeiten |
| Connect-Erweiterung über USB | unter Windows mit Prusa Connect Local 0.1.0-beta.3 getestet |
| Bluetooth | auf Hardware getestet: Windows und Raspberry Pi |

### Lizenz

[MIT](LICENSE) © 2026 Fynnoverse. Rechtlich verbindlich ist der englische Text in [LICENSE](LICENSE).

Die OpenPrintTag-Felddefinitionen und der Referenz-Codec stammen von Prusa Research
([OpenPrintTag](https://github.com/prusa3d/OpenPrintTag)), ebenfalls MIT. OpenPrintTag, Prusa und Prusa Connect
sind Marken der Prusa Research a.s.; dieses Projekt steht in keiner Verbindung zu Prusa Research und wird
nicht von ihr unterstützt. Flipper Zero ist eine Marke der Flipper Devices Inc.
