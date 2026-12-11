# OpenPrintTag PC

[English](#english) · [Deutsch](#deutsch)

## English

PC interface for reading, editing and writing Prusa OpenPrintTag filament tags.
A Flipper Zero (Momentum firmware) running the `openprinttag.fap` app serves as the NFC device,
connected via **USB** or **Bluetooth**.

The interface is available in English and German: switch with **EN | DE** in the page header
(the choice is remembered in the browser; English is the default). Error and status messages
from the server follow the selected language.

### Why a Flipper Zero?

Fixed NFC tag readers – including Prusa's official ones – are built in at one place, so you have to bring the
spool to the reader. The Flipper is mobile: the reader/writer comes to the spool, wherever it is. More in the
[main README](../README.md#why-a-flipper-zero).

### Where it runs

The app runs on **Windows** (tested) and **Linux** (Python 3.10+). It runs on the computer the Flipper is
attached to – plugged in by USB or within Bluetooth range – and serves its page only on that computer
(http://127.0.0.1:8765). To use the Flipper at a Prusa Connect server instead, use the
[Connect extension](../openprinttag-connect/README.md).

### Getting started

1. Put the app on the Flipper (in the `openprinttag` folder: `ufbt launch`); it is then located at
   `/ext/apps/NFC/openprinttag.fap`.
2. Double-click `start.bat`. On the first start a Python environment is created (Python 3.10+ required).
   Then the browser opens http://127.0.0.1:8765.
3. On the left choose the USB port or Bluetooth device, then **Connect**. The app starts on the Flipper
   by itself ("OpenPrintTag PC mode"). Close qFlipper/lab.flipper.net first and keep the Flipper unlocked.
4. **Read tag**, hold the tag to the back of the Flipper, edit the fields, **Write to tag**.

### Bluetooth

Turn on Bluetooth on the Flipper and pair the Flipper with Windows once: Settings → Bluetooth & devices →
Add device → Bluetooth → choose the Flipper and enter the PIN the Flipper shows (the app itself
cannot enter a PIN). Then use "Bluetooth → Scan" in the app and connect.

### Features

- All fields of the OpenPrintTag specification (material, colors, properties, weights, temperatures,
  spool, dates, UUIDs, resin) plus the usage region (remaining weight).
- Unknown fields are preserved; empty tags are formatted when writing.
- Only changed blocks are written and read back; the SLIX2 counter block is left untouched.
- Optional UID check (only write to the same tag).
- Default values by material type, UUID calculation, import `.bin`/Flipper `.nfc`, export `.bin`/`.json`.
- User interface in English and German (EN | DE switch in the header).

### Development

    .venv\Scripts\python.exe -m pytest tests

UI texts live in `opt_pc/static/app.js` (`STR`, `LABELS`); server messages in `opt_pc/i18n.py`
(the browser sends its language in the `X-Lang` header).
The codec uses Prusa's reference code (`opt_pc/vendor/openprinttag`, MIT).

## Deutsch

PC-Oberfläche zum Lesen, Bearbeiten und Schreiben von Prusa-OpenPrintTag-Filamenttags.
Als NFC-Gerät dient ein Flipper Zero (Momentum-Firmware) mit der App `openprinttag.fap`,
verbunden über **USB** oder **Bluetooth**.

Die Oberfläche gibt es auf Englisch und Deutsch: Umschalten mit **EN | DE** in der Kopfzeile
(die Wahl merkt sich der Browser; Standard ist Englisch). Fehler- und Statusmeldungen des
Servers folgen der gewählten Sprache.

### Warum ein Flipper Zero?

Feste NFC-Tag-Reader – auch die offiziellen von Prusa – sind an einer Stelle verbaut; die Spule muss zum
Reader. Der Flipper ist mobil: Der Reader/Writer kommt zur Spule, wo immer sie gerade ist. Mehr dazu in der
[Haupt-README](../README.md#warum-ein-flipper-zero).

### Wo sie läuft

Die App läuft unter **Windows** (getestet) und **Linux** (Python 3.10+). Sie läuft auf dem Rechner, an dem
der Flipper hängt – per USB eingesteckt oder in Bluetooth-Reichweite – und zeigt ihre Seite nur auf diesem
Rechner (http://127.0.0.1:8765). Soll der Flipper an einem Prusa-Connect-Server hängen, ist die
[Connect-Erweiterung](../openprinttag-connect/README.md) das Richtige.

### Start

1. Die App auf den Flipper bringen (im Ordner `openprinttag`: `ufbt launch`), sie liegt dann unter
   `/ext/apps/NFC/openprinttag.fap`.
2. `start.bat` doppelklicken. Beim ersten Start wird eine Python-Umgebung angelegt (Python 3.10+ nötig).
   Danach öffnet sich der Browser auf http://127.0.0.1:8765.
3. Links USB-Port oder Bluetooth-Gerät wählen, **Verbinden**. Die App startet auf dem Flipper
   von selbst („OpenPrintTag PC mode“). qFlipper/lab.flipper.net vorher schließen, Flipper entsperrt lassen.
4. **Tag lesen**, Tag an die Rückseite des Flippers halten, Felder bearbeiten, **Auf Tag schreiben**.

### Bluetooth

Bluetooth am Flipper einschalten und den Flipper einmal in Windows koppeln: Einstellungen → Bluetooth und Geräte →
Gerät hinzufügen → Bluetooth → Flipper wählen und die PIN eingeben, die der Flipper anzeigt (die App selbst
kann keine PIN eingeben). Danach in der App „Bluetooth → Suchen“ und verbinden.

### Funktionen

- Alle Felder der OpenPrintTag-Spezifikation (Material, Farben, Eigenschaften, Gewichte, Temperaturen,
  Spule, Daten, UUIDs, Resin) plus Verbrauchsbereich (Restgewicht).
- Unbekannte Felder bleiben erhalten; leere Tags werden beim Schreiben formatiert.
- Nur geänderte Blöcke werden geschrieben und zurückgelesen; der SLIX2-Zählerblock bleibt unberührt.
- Optionale UID-Prüfung (nur auf denselben Tag schreiben).
- Standardwerte nach Materialtyp, UUID-Berechnung, Import `.bin`/Flipper-`.nfc`, Export `.bin`/`.json`.
- Oberfläche auf Englisch und Deutsch (Umschalter EN | DE in der Kopfzeile).

### Entwicklung

    .venv\Scripts\python.exe -m pytest tests

UI-Texte stehen in `opt_pc/static/app.js` (`STR`, `LABELS`), Servermeldungen in `opt_pc/i18n.py`
(der Browser schickt seine Sprache im Header `X-Lang`).
Der Codec nutzt den Referenzcode von Prusa (`opt_pc/vendor/openprinttag`, MIT).
