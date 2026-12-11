# OpenPrintTag PC

PC-Oberfläche zum Lesen, Bearbeiten und Schreiben von Prusa-OpenPrintTag-Filamenttags.
Als NFC-Gerät dient ein Flipper Zero (Momentum-Firmware) mit der App `openprinttag.fap`,
verbunden über **USB** oder **Bluetooth**.

## Start

1. Die App auf den Flipper bringen (im Ordner `openprinttag`: `ufbt launch`), sie liegt dann unter
   `/ext/apps/NFC/openprinttag.fap`.
2. `start.bat` doppelklicken. Beim ersten Start wird eine Python-Umgebung angelegt (Python 3.10+ nötig).
   Danach öffnet sich der Browser auf http://127.0.0.1:8765.
3. Links USB-Port oder Bluetooth-Gerät wählen, **Verbinden**. Die App startet auf dem Flipper
   von selbst („OpenPrintTag PC mode“). qFlipper/lab.flipper.net vorher schließen, Flipper entsperrt lassen.
4. **Tag lesen**, Tag an die Rückseite des Flippers halten, Felder bearbeiten, **Auf Tag schreiben**.

## Bluetooth

Bluetooth am Flipper einschalten und den Flipper einmal in Windows koppeln: Einstellungen → Bluetooth und Geräte →
Gerät hinzufügen → Bluetooth → Flipper wählen und die PIN eingeben, die der Flipper anzeigt (die App selbst
kann keine PIN eingeben). Danach in der App „Bluetooth → Suchen“ und verbinden.

## Funktionen

- Alle Felder der OpenPrintTag-Spezifikation (Material, Farben, Eigenschaften, Gewichte, Temperaturen,
  Spule, Daten, UUIDs, Resin) plus Verbrauchsbereich (Restgewicht).
- Unbekannte Felder bleiben erhalten; leere Tags werden beim Schreiben formatiert.
- Nur geänderte Blöcke werden geschrieben und zurückgelesen; der SLIX2-Zählerblock bleibt unberührt.
- Optionale UID-Prüfung (nur auf denselben Tag schreiben).
- Standardwerte nach Materialtyp, UUID-Berechnung, Import `.bin`/Flipper-`.nfc`, Export `.bin`/`.json`.

## Entwicklung

    .venv\Scripts\python.exe -m pytest tests

Der Codec nutzt den Referenzcode von Prusa (`opt_pc/vendor/openprinttag`, MIT).
