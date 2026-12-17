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

### Why a Python start script and a local web page, not an .exe?

There is deliberately no ready-made `.exe` and no build step for one:

- **One code base for Windows and Linux.** `start.bat` (plus a Python environment) works on both; an `.exe` would
  only cover Windows and Linux would need its own binary.
- **Nothing to trust blindly.** The app talks to the Flipper over USB/Bluetooth and holds the Connect token and
  bridge key in memory. Started from source, you can see exactly what runs; a prebuilt binary has to be taken on faith.
- **No Windows warnings.** Unsigned PyInstaller `.exe` files often trigger SmartScreen warnings and antivirus false
  positives; code signing costs money and is hard to justify for an open-source project.
- **Little maintenance.** A build needs CI, releases, signing and tests on every target, plus native pieces
  (serial port, Bluetooth) that PyInstaller handles badly. A script only needs `git pull`.
- **A self-built `.exe` would not help.** Building it yourself still requires Python 3.10+, the environment and
  PyInstaller, which is the same hurdle as `start.bat`, plus one more step. `start.bat` is already a double-click.
- **A local web page instead of a desktop window.** The interface is served only on this computer
  (http://127.0.0.1:8765) and opened in your browser. That needs no GUI toolkit, looks the same everywhere and is
  reachable from nothing else on the network.

A prebuilt `.exe` would only make sense as a ready-made download for people without Python, and then together with
a proper release process (e.g. GitHub Actions) and possibly code signing.

### Getting started

1. Put the app on the Flipper (in the `openprinttag` folder: `ufbt launch`); it is then located at
   `/ext/apps/NFC/openprinttag.fap`.
2. Double-click `start.bat`. On the first start a Python environment is created (Python 3.10+ required).
   Then the browser opens http://127.0.0.1:8765.
3. On the left choose the USB port or Bluetooth device, then **Connect**. The app starts on the Flipper
   by itself ("OpenPrintTag PC mode"). Close qFlipper/lab.flipper.net first and keep the Flipper unlocked.
4. **Read tag**, hold the tag to the back of the Flipper, edit the fields, **Write to tag**.

**Desktop shortcut:** run `create-shortcut.bat` once. The shortcut "OpenPrintTag PC" starts the app without a
console window and opens it as its own window (Edge/Chrome app mode: no tabs, no address bar). The first
start (environment setup) is shown in a console. Clicking it again while the app runs just brings up the window
again. To stop the app, end `pythonw.exe` in the Task Manager (or run `start.bat --console` and close its console).

### Bluetooth

Turn on Bluetooth on the Flipper and pair the Flipper with Windows once: Settings → Bluetooth & devices →
Add device → Bluetooth → choose the Flipper and enter the PIN the Flipper shows (the app itself
cannot enter a PIN). Then use "Bluetooth → Scan" in the app and connect.

### Bridge to Prusa Connect

The Flipper does not have to be at the printer. Link this app to the Connect server and it works both ways:

- **Connect uses this Flipper.** Connect's page reads and writes tags through the Flipper that is plugged into
  (or near) this computer. It shows up there as `bridge:…`.
- **Tags go both ways.** *Send tag to Connect* puts the tag of this page into Connect's editor; *Get tag from
  Connect* takes Connect's editor tag into this page.

This computer connects *out* to Connect (HTTPS long polling), so it can sit behind any router; Connect needs no
way in. In the app, card **Prusa Connect bridge**: enter the module address on the server
(`https://<server>/api/v1/modules/<namespace>`) an API token of the server with at least the **operate**
scope (Connect → account → API credentials) and the **bridge key**, a second secret that you set in the module's
options on the server (`bridge_key`, 16 characters or more; without it the bridge is off). Token and key stay in
memory and are never shown again. Alternatively start with `--bridge-url <address>` and the environment variables
`OPT_BRIDGE_TOKEN` and `OPT_BRIDGE_KEY`.
Connect the Flipper first, then tick *Let Connect use this Flipper*. Use https: over plain http the token
travels unencrypted (the app warns). Only one Flipper is attached to a module at a time; a Flipper connected
on the Connect server itself is replaced, and a bridge that stays silent for 30 seconds is dropped.

### Other NFC readers (off by default)

Besides the Flipper, a home-built reader that speaks the serial
[reader protocol](../docs/multi-reader/READER-PROTOCOL.md) (draft) can be used. This is **off** unless you allow
serial ports: `python run.py --reader-port COM7` (repeatable) or the environment variable
`OPENPRINTTAG_READER_PORTS` (comma or space separated). Only such a port is ever opened, and only while the system
lists it and it is not a Flipper; the reader must answer the INFO handshake within a second. Allowed ports that are
present are offered by `/api/ports` (`readers`) and connected with `{"type": "reader", "port": ...}`; `/api/status`
reports `readers_enabled`. Nothing here is tested on real reader hardware yet, see
[docs/multi-reader](../docs/multi-reader/CONCEPT.md).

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

### Warum ein Python-Startskript und eine lokale Webseite statt einer .exe?

Es gibt bewusst keine fertige `.exe` und keinen Build-Vorgang dafür:

- **Ein Code-Stand für Windows und Linux.** `start.bat` (plus Python-Umgebung) läuft auf beiden; eine `.exe`
  gäbe es nur für Windows, für Linux bräuchte es ein eigenes Binary.
- **Nichts, was man blind glauben muss.** Die App spricht per USB/Bluetooth mit dem Flipper und hält Connect-Token
  und Bridge-Schlüssel im Arbeitsspeicher. Aus dem Quellcode gestartet sieht man genau, was läuft; ein fertiges
  Binary muss man einfach glauben.
- **Keine Windows-Warnungen.** Ungesignierte PyInstaller-`.exe` lösen oft SmartScreen-Warnungen und
  Virenscanner-Fehlalarme aus; eine Code-Signatur kostet Geld und ist für ein Open-Source-Projekt schwer zu rechtfertigen.
- **Wenig Wartung.** Ein Build braucht CI, Releases, Signatur und Tests auf jedem Zielsystem, dazu native Teile
  (serielle Schnittstelle, Bluetooth), mit denen PyInstaller schlecht zurechtkommt. Ein Skript braucht nur `git pull`.
- **Ein selbst gebautes `.exe` brächte nichts.** Wer selbst baut, braucht trotzdem Python 3.10+, die Umgebung und
  PyInstaller, also dieselbe Hürde wie bei `start.bat`, plus einen Schritt mehr. `start.bat` ist schon ein Doppelklick.
- **Lokale Webseite statt Desktop-Fenster.** Die Oberfläche wird nur auf diesem Rechner ausgeliefert
  (http://127.0.0.1:8765) und im Browser geöffnet. Dafür braucht es kein GUI-Toolkit, sie sieht überall gleich aus
  und ist aus dem Netzwerk nicht erreichbar.

Eine fertige `.exe` wäre nur als Download für Leute ohne Python sinnvoll, dann zusammen mit einem richtigen
Release-Prozess (z. B. GitHub Actions) und möglichst Code-Signatur.

### Start

1. Die App auf den Flipper bringen (im Ordner `openprinttag`: `ufbt launch`), sie liegt dann unter
   `/ext/apps/NFC/openprinttag.fap`.
2. `start.bat` doppelklicken. Beim ersten Start wird eine Python-Umgebung angelegt (Python 3.10+ nötig).
   Danach öffnet sich der Browser auf http://127.0.0.1:8765.
3. Links USB-Port oder Bluetooth-Gerät wählen, **Verbinden**. Die App startet auf dem Flipper
   von selbst („OpenPrintTag PC mode“). qFlipper/lab.flipper.net vorher schließen, Flipper entsperrt lassen.
4. **Tag lesen**, Tag an die Rückseite des Flippers halten, Felder bearbeiten, **Auf Tag schreiben**.

**Desktop-Verknüpfung:** einmal `create-shortcut.bat` ausführen. Die Verknüpfung „OpenPrintTag PC“ startet die App
ohne Konsolenfenster und öffnet sie als eigenes Fenster (Edge/Chrome-App-Modus: ohne Tabs und Adressleiste). Der
erste Start (Einrichtung der Umgebung) wird in einer Konsole angezeigt. Erneutes Anklicken, während die App läuft,
zeigt nur das Fenster wieder an. Zum Beenden `pythonw.exe` im Task-Manager beenden (oder `start.bat --console` nutzen und
dessen Konsole schließen).

### Bluetooth

Bluetooth am Flipper einschalten und den Flipper einmal in Windows koppeln: Einstellungen → Bluetooth und Geräte →
Gerät hinzufügen → Bluetooth → Flipper wählen und die PIN eingeben, die der Flipper anzeigt (die App selbst
kann keine PIN eingeben). Danach in der App „Bluetooth → Suchen“ und verbinden.

### Bridge zu Prusa Connect

Der Flipper muss nicht am Drucker sein. Diese App mit dem Connect-Server verbinden, dann geht es in beide Richtungen:

- **Connect nutzt diesen Flipper.** Die Connect-Seite liest und schreibt Tags über den Flipper, der an diesem
  Rechner steckt (oder in Reichweite ist). Dort erscheint er als `bridge:…`.
- **Tags gehen in beide Richtungen.** *Tag an Connect senden* legt den Tag dieser Seite in den Editor von Connect;
  *Tag von Connect holen* übernimmt den Editor-Tag von Connect in diese Seite.

Dieser Rechner verbindet sich *nach außen* zu Connect (HTTPS-Long-Polling), er kann also hinter jedem Router
stehen; Connect braucht keinen Zugang nach innen. In der App, Karte **Prusa-Connect-Bridge**: die Modul-Adresse auf
dem Server (`https://<Server>/api/v1/modules/<Namespace>`) ein API-Token des Servers mit mindestens dem Scope
**operate** (Connect → Konto → API-Zugänge) und den **Bridge-Schlüssel** eintragen, ein zweites Geheimnis, das du in
den Modul-Optionen auf dem Server setzt (`bridge_key`, mindestens 16 Zeichen; ohne ihn ist die Bridge aus). Token und
Schlüssel bleiben im Arbeitsspeicher und werden nicht mehr angezeigt. Alternativ mit `--bridge-url <Adresse>` starten
und `OPT_BRIDGE_TOKEN` und `OPT_BRIDGE_KEY` als Umgebungsvariablen übergeben. Erst den Flipper verbinden, dann *Connect diesen Flipper nutzen lassen* anhaken.
https verwenden: Über http geht das Token unverschlüsselt (die App warnt). Pro Modul ist immer nur ein Flipper
angebunden; ein am Connect-Server selbst verbundener Flipper wird ersetzt, und eine Bridge, die 30 Sekunden
schweigt, wird getrennt.

### Andere NFC-Leser (standardmäßig aus)

Neben dem Flipper kann ein Eigenbau-Leser genutzt werden, der das serielle
[Reader-Protokoll](../docs/multi-reader/READER-PROTOCOL.md) (Entwurf) spricht. Das ist **aus**, solange keine
seriellen Ports freigegeben sind: `python run.py --reader-port COM7` (mehrfach möglich) oder die Umgebungsvariable
`OPENPRINTTAG_READER_PORTS` (durch Komma oder Leerzeichen getrennt). Nur ein solcher Port wird geöffnet, nur solange
das System ihn listet und er kein Flipper ist; der Leser muss den INFO-Handshake innerhalb einer Sekunde beantworten.
Freigegebene, vorhandene Ports liefert `/api/ports` (`readers`), verbunden wird mit `{"type": "reader", "port": ...}`;
`/api/status` meldet `readers_enabled`. Noch nicht an echter Leser-Hardware getestet, siehe
[docs/multi-reader](../docs/multi-reader/CONCEPT.md).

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
