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

- **One code base for Windows and Linux.** The same Python code runs on both; an `.exe` would
  only cover Windows and Linux would need its own binary.
- **Nothing to trust blindly.** The app talks to the Flipper over USB/Bluetooth and holds the Connect token and
  bridge key. Started from source, you can see exactly what runs; a prebuilt binary has to be taken on faith.
- **No Windows warnings.** Unsigned PyInstaller `.exe` files often trigger SmartScreen warnings and antivirus false
  positives; code signing costs money and is hard to justify for an open-source project.
- **Little maintenance.** A build needs CI, releases, signing and tests on every target, plus native pieces
  (serial port, Bluetooth) that PyInstaller handles badly. A script only needs `git pull`.
- **A self-built `.exe` would not help.** Building it yourself still requires Python 3.10+, the environment and
  PyInstaller, which is the same hurdle as `start.bat`, plus one more step. `start.bat` is already a double-click.
- **A local web page instead of a desktop window.** The interface is served only on this computer
  (http://127.0.0.1:8765) and shown by your browser. That needs no GUI toolkit, looks the same everywhere and is
  reachable from nothing else on the network.

A prebuilt `.exe` would only make sense as a ready-made download for people without Python, and then together with
a proper release process (e.g. GitHub Actions) and possibly code signing.

### Getting started

1. Put the app on the Flipper with the [web installer](https://fynnoverse.github.io/openprinttag-flipper/) (or see the [Flipper app](../openprinttag/README.md#installation)); it is then located at
   `/ext/apps/NFC/openprinttag.fap`.
2. Get the files with [Git](https://git-scm.com/downloads) (more, also without Git: [main README](../README.md#getting-the-files)):

   ```sh
   git clone https://github.com/Fynnoverse/openprinttag-flipper.git
   cd openprinttag-flipper/openprinttag-pc
   ```

3. **Windows:** double-click `start.bat` in the folder `openprinttag-pc`. On the first start a Python environment is created (Python 3.10+ required).
   Then the app opens in its own window (Edge/Chrome app mode: no tabs, no address bar), or in the browser if
   neither is installed. **Linux:** see [below](#linux).
4. On the left choose the USB port or Bluetooth device, then **Connect**. The app starts on the Flipper
   by itself ("OpenPrintTag PC mode"). Close qFlipper/lab.flipper.net first and keep the Flipper unlocked.
   Next time **Reconnect to …** takes the last device with one click; with **Connect automatically** the page does
   that by itself when it is opened.
5. **Read tag**, hold the tag to the back of the Flipper, edit the fields, **Write to tag**.

**Desktop shortcut:** run `create-shortcut.bat` once. The shortcut "OpenPrintTag PC" starts the app without a
console window. The first start (environment setup) is shown in a console. The app runs only once:
starting it again brings the open window to the front (Windows), or opens it again if it was closed.

**Stopping the app (Windows):** closing the window does not stop it; the Flipper and the bridge stay active. Right-click
the icon in the notification area → **Quit OpenPrintTag PC**. `start.bat --console` shows the log in a console, where
Ctrl+C stops the app.

#### Updating

Quit the app, then run in the folder `openprinttag-flipper`:

```sh
git pull
```

Start the app again. `git switch rc` changes to the release candidate (newer, less tested), `git switch main` back to the
last release; run `git pull` after switching. If the app does not start after an update, install its packages again, in the
folder `openprinttag-pc`: on Windows (cmd) `"%LOCALAPPDATA%\OpenPrintTagPC\venv\Scripts\python.exe" -m pip install -r requirements.txt`,
on Linux `.venv/bin/pip install -r requirements.txt`.

#### Linux

In the `openprinttag-pc` folder:

```sh
python3 -m venv .venv
.venv/bin/pip install -r requirements.txt
.venv/bin/python run.py          # --window opens an app window instead of a browser tab
```

Later only the last line is needed; Ctrl+C stops the app. For USB your user needs access to the serial port (usually
the group `dialout`).

### Bluetooth

Turn on Bluetooth on the Flipper and pair the Flipper with the computer once. Windows: Settings → Bluetooth & devices →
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
(the extension's page in Connect shows it ready to copy), an API token of the server with at least the **operate**
scope (Connect → account → API credentials) and the **bridge key**, a second secret that you set in the module's
options on the server (`bridge_key`, 16 characters or more; without it the bridge is off). On Windows the
link is kept for the next start, with token and key encrypted for your Windows account; **Unlink** deletes it. On Linux
nothing is stored and you link again after a start. If Connect uses its own certificate, the app shows the fingerprint and
asks whether to trust it. Alternatively start with `--bridge-url <address>` and the environment variables
`OPT_BRIDGE_TOKEN` and `OPT_BRIDGE_KEY`.
With *Keep in sync with Connect* ticked, the Flipper is shared as soon as it is connected and tags go to
Connect by themselves. Use https: over plain http the token
travels unencrypted (the app warns). Only one Flipper is attached to a module at a time; a Flipper connected
on the Connect server itself is replaced, and a bridge that stays silent for 30 seconds is dropped.

While linked, the page also has what Connect's OpenPrintTag page has: the card **Materials** (link a tag to a
spool, add it as a spool, take the remaining weight over in either direction, fill the editor from a spool), the
printer slot, and brand and material suggestions from the catalogue. The app asks Connect with your token; the
tag links are the ones the extension keeps, so both show the same. It needs Prusa's Materials module.

### Features

- All fields of the OpenPrintTag specification (material, colors, properties, weights, temperatures,
  spool, dates, UUIDs, resin) plus the usage region (remaining weight).
- Unknown fields are preserved; empty tags are formatted when writing.
- Only changed blocks are written and read back; the SLIX2 counter block is left untouched.
- Optional UID check (only write to the same tag).
- Default values by material type, UUID calculation, import `.bin`/Flipper `.nfc`, export `.bin`/`.json`.
- User interface in English and German (EN | DE switch in the header).

### Development

Run the tests on Windows (cmd), with the environment `start.bat` created:

    "%LOCALAPPDATA%\OpenPrintTagPC\venv\Scripts\python.exe" -m pytest tests

On Linux: `.venv/bin/python -m pytest tests`.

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

- **Ein Code-Stand für Windows und Linux.** Derselbe Python-Code läuft auf beiden; eine `.exe`
  gäbe es nur für Windows, für Linux bräuchte es ein eigenes Binary.
- **Nichts, was man blind glauben muss.** Die App spricht per USB/Bluetooth mit dem Flipper und kennt Connect-Token
  und Bridge-Schlüssel. Aus dem Quellcode gestartet sieht man genau, was läuft; ein fertiges
  Binary muss man einfach glauben.
- **Keine Windows-Warnungen.** Ungesignierte PyInstaller-`.exe` lösen oft SmartScreen-Warnungen und
  Virenscanner-Fehlalarme aus; eine Code-Signatur kostet Geld und ist für ein Open-Source-Projekt schwer zu rechtfertigen.
- **Wenig Wartung.** Ein Build braucht CI, Releases, Signatur und Tests auf jedem Zielsystem, dazu native Teile
  (serielle Schnittstelle, Bluetooth), mit denen PyInstaller schlecht zurechtkommt. Ein Skript braucht nur `git pull`.
- **Ein selbst gebautes `.exe` brächte nichts.** Wer selbst baut, braucht trotzdem Python 3.10+, die Umgebung und
  PyInstaller, also dieselbe Hürde wie bei `start.bat`, plus einen Schritt mehr. `start.bat` ist schon ein Doppelklick.
- **Lokale Webseite statt Desktop-Fenster.** Die Oberfläche wird nur auf diesem Rechner ausgeliefert
  (http://127.0.0.1:8765) und vom Browser angezeigt. Dafür braucht es kein GUI-Toolkit, sie sieht überall gleich aus
  und ist aus dem Netzwerk nicht erreichbar.

Eine fertige `.exe` wäre nur als Download für Leute ohne Python sinnvoll, dann zusammen mit einem richtigen
Release-Prozess (z. B. GitHub Actions) und möglichst Code-Signatur.

### Start

1. Die App mit dem [Web-Installer](https://fynnoverse.github.io/openprinttag-flipper/) auf den Flipper bringen (oder siehe [Flipper-App](../openprinttag/README.md#installation-1)), sie liegt dann unter
   `/ext/apps/NFC/openprinttag.fap`.
2. Dateien mit [Git](https://git-scm.com/downloads) holen (mehr dazu, auch ohne Git: [Haupt-README](../README.md#dateien-holen)):

   ```sh
   git clone https://github.com/Fynnoverse/openprinttag-flipper.git
   cd openprinttag-flipper/openprinttag-pc
   ```

3. **Windows:** `start.bat` im Ordner `openprinttag-pc` doppelklicken. Beim ersten Start wird eine Python-Umgebung angelegt (Python 3.10+ nötig).
   Danach öffnet sich die App in einem eigenen Fenster (Edge/Chrome-App-Modus: ohne Tabs und Adressleiste) oder im
   Browser, wenn beide fehlen. **Linux:** siehe [unten](#linux-1).
4. Links USB-Port oder Bluetooth-Gerät wählen, **Verbinden**. Die App startet auf dem Flipper
   von selbst („OpenPrintTag PC mode“). qFlipper/lab.flipper.net vorher schließen, Flipper entsperrt lassen.
   Beim nächsten Mal nimmt **Erneut mit … verbinden** das letzte Gerät mit einem Klick; mit **Automatisch verbinden**
   macht die Seite das beim Öffnen von selbst.
5. **Tag lesen**, Tag an die Rückseite des Flippers halten, Felder bearbeiten, **Auf Tag schreiben**.

**Desktop-Verknüpfung:** einmal `create-shortcut.bat` ausführen. Die Verknüpfung „OpenPrintTag PC“ startet die App
ohne Konsolenfenster. Der erste Start (Einrichtung der Umgebung) wird in einer Konsole angezeigt. Die App läuft nur einmal:
Ein weiterer Start holt das offene Fenster nach vorn (Windows) oder öffnet es wieder, wenn es geschlossen war.

**App beenden (Windows):** Das Schließen des Fensters beendet sie nicht; Flipper und Bridge bleiben aktiv. Rechtsklick auf
das Symbol im Infobereich → **OpenPrintTag PC beenden**. `start.bat --console` zeigt das Log in einer Konsole, dort
beendet Strg+C die App.

#### Aktualisieren

App beenden, dann im Ordner `openprinttag-flipper`:

```sh
git pull
```

App wieder starten. `git switch rc` wechselt zur Vorabversion (neuer, weniger getestet), `git switch main` zurück zur letzten
Veröffentlichung; nach dem Wechsel `git pull` ausführen. Startet die App nach einem Update nicht, ihre Pakete neu installieren,
im Ordner `openprinttag-pc`: unter Windows (cmd) `"%LOCALAPPDATA%\OpenPrintTagPC\venv\Scripts\python.exe" -m pip install -r requirements.txt`,
unter Linux `.venv/bin/pip install -r requirements.txt`.

#### Linux

Im Ordner `openprinttag-pc`:

```sh
python3 -m venv .venv
.venv/bin/pip install -r requirements.txt
.venv/bin/python run.py          # --window öffnet ein App-Fenster statt eines Browser-Tabs
```

Später genügt die letzte Zeile; Strg+C beendet die App. Für USB braucht dein Benutzer Zugriff auf den seriellen Port
(meist über die Gruppe `dialout`).

### Bluetooth

Bluetooth am Flipper einschalten und den Flipper einmal mit dem Rechner koppeln. Windows: Einstellungen → Bluetooth und Geräte →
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
dem Server (die Seite der Erweiterung in Connect zeigt sie zum Kopieren an), ein API-Token des Servers mit mindestens dem Scope
**operate** (Connect → Konto → API-Zugänge) und den **Bridge-Schlüssel** eintragen, ein zweites Geheimnis, das du in
den Modul-Optionen auf dem Server setzt (`bridge_key`, mindestens 16 Zeichen; ohne ihn ist die Bridge aus). Unter
Windows bleibt die Verknüpfung für den nächsten Start gespeichert, Token und Schlüssel verschlüsselt für dein
Windows-Konto; **Trennen** löscht sie. Unter Linux wird nichts gespeichert, dort nach jedem Start neu verbinden. Nutzt
Connect ein eigenes Zertifikat, zeigt die App den Fingerabdruck und fragt, ob sie ihm vertrauen soll. Alternativ mit `--bridge-url <Adresse>` starten
und `OPT_BRIDGE_TOKEN` und `OPT_BRIDGE_KEY` als Umgebungsvariablen übergeben. Ist *Mit Connect synchron halten* angehakt,
wird der Flipper geteilt, sobald er verbunden ist, und Tags gehen von selbst an Connect.
https verwenden: Über http geht das Token unverschlüsselt (die App warnt). Pro Modul ist immer nur ein Flipper
angebunden; ein am Connect-Server selbst verbundener Flipper wird ersetzt, und eine Bridge, die 30 Sekunden
schweigt, wird getrennt.

Solange verknüpft, hat die Seite auch das, was die OpenPrintTag-Seite in Connect hat: die Karte **Materials**
(Tag mit einer Spule verknüpfen, als Spule anlegen, Restgewicht in beide Richtungen übernehmen, Editor aus einer
Spule füllen), den Drucker-Slot sowie Vorschläge für Marke und Material aus dem Katalog. Die App fragt Connect mit
deinem Token; die Tag-Verknüpfungen sind die der Erweiterung, beide zeigen also dasselbe. Nötig ist Prusas
Materials-Modul.

### Funktionen

- Alle Felder der OpenPrintTag-Spezifikation (Material, Farben, Eigenschaften, Gewichte, Temperaturen,
  Spule, Daten, UUIDs, Resin) plus Verbrauchsbereich (Restgewicht).
- Unbekannte Felder bleiben erhalten; leere Tags werden beim Schreiben formatiert.
- Nur geänderte Blöcke werden geschrieben und zurückgelesen; der SLIX2-Zählerblock bleibt unberührt.
- Optionale UID-Prüfung (nur auf denselben Tag schreiben).
- Standardwerte nach Materialtyp, UUID-Berechnung, Import `.bin`/Flipper-`.nfc`, Export `.bin`/`.json`.
- Oberfläche auf Englisch und Deutsch (Umschalter EN | DE in der Kopfzeile).

### Entwicklung

Tests unter Windows (cmd), mit der von `start.bat` angelegten Umgebung:

    "%LOCALAPPDATA%\OpenPrintTagPC\venv\Scripts\python.exe" -m pytest tests

Unter Linux: `.venv/bin/python -m pytest tests`.

UI-Texte stehen in `opt_pc/static/app.js` (`STR`, `LABELS`), Servermeldungen in `opt_pc/i18n.py`
(der Browser schickt seine Sprache im Header `X-Lang`).
Der Codec nutzt den Referenzcode von Prusa (`opt_pc/vendor/openprinttag`, MIT).
