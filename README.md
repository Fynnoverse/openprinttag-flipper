# OpenPrintTag for Flipper Zero

[English](#english) · [Deutsch](#deutsch)

---

## English

> [!IMPORTANT]
> **Help wanted: other NFC readers.** The PC app and the Connect extension should also work with readers other than
> a Flipper Zero: home-built ones (ESP32 + PN5180, ST25R3916, ...) and USB PC/SC readers. A first, still untested
> groundwork is in the branch [`external-reader-support`](https://github.com/Fynnoverse/openprinttag-flipper/tree/external-reader-support).
> The Flipper app stays Flipper-only.
>
> **Do you build or own such a reader?** Read the [concept](docs/multi-reader/CONCEPT.md) and tell us about your
> hardware in an [issue](https://github.com/Fynnoverse/openprinttag-flipper/issues/new?template=reader-support.md).

Read, edit and write Prusa **OpenPrintTag** NFC filament tags with a **Flipper Zero**: on the Flipper
itself, from a PC, or in **Prusa Connect Local**, for example on a Raspberry Pi.

OpenPrintTag is Prusa's open format for NFC tags on filament spools (NFC-V / ISO 15693, NXP ICODE SLIX2).
It stores the material, colour, temperatures, weights and how much filament is left.

### Why a Flipper Zero?

Prusa's OpenPrintTag puts the material, colour, temperatures and remaining weight of a spool on an NFC tag
that printers and Prusa Connect can read. Only few spools come with such a tag, and writing or correcting
one needs an NFC-V reader/writer that most makers don't have – but many already own a Flipper Zero.

The other reason is that the Flipper is **mobile**. Fixed tag readers – including Prusa's official ones –
are built in at one place, so to read a tag you have to bring the spool to the reader. With the Flipper it is
the other way round: **the reader/writer comes to the spool** – on the shelf, in the dry box, on the printer.
Tag any spool yourself, fix wrong data, check what is left, keep the remaining weight up to date, whenever and
wherever you need it.

### What is in this repository

| Folder | What it is | Runs on |
|---|---|---|
| [`openprinttag/`](openprinttag/) | Flipper Zero app: read, view, edit and write tags directly on the Flipper | Flipper Zero, Momentum firmware |
| [`openprinttag-installer/`](openprinttag-installer/) | [Web installer](https://fynnoverse.github.io/openprinttag-flipper/) for the Flipper app, published with GitHub Pages | Chrome, Edge, Opera (computer, USB) |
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
- Connect extension: add a tag as a Materials spool, link tags to spools, sync the remaining weight in both
  directions, put a spool on a printer slot, pair the Flipper over Bluetooth from the page (Linux).
- Bridge: the Flipper at your PC works in Prusa Connect, and the PC app gets the Materials functions of Connect.

### Getting the files

The PC app, and anything you build yourself, needs this repository on your computer. Install [Git](https://git-scm.com/downloads), then
in a terminal:

```sh
git clone https://github.com/Fynnoverse/openprinttag-flipper.git
cd openprinttag-flipper
```

This creates the folder `openprinttag-flipper` with the branch `main`. To update later, run this in the folder:

```sh
git pull
```

**Which branch?**

| Branch | What it is | Switch to it |
|---|---|---|
| `main` | the last release; recommended | `git switch main` |
| `rc` | release candidate: the next version, newer but less tested, may have bugs | `git switch rc` |

Run `git pull` after switching. `git branch --show-current` shows which branch you are on.
Without Git: **Code → Download ZIP** on GitHub; to update, download it again.

### Quick start

1. **Flipper app** – plug the Flipper in over USB and open the [web installer](https://fynnoverse.github.io/openprinttag-flipper/)
   (the app lands in `apps/NFC/`). Building it yourself and details: [openprinttag/README.md](openprinttag/README.md).
2. **PC app** – [get the files](#getting-the-files), then double-click `openprinttag-pc/start.bat` (Windows); the app opens in its own window.
   Linux and details: [openprinttag-pc/README.md](openprinttag-pc/README.md).
3. **Prusa Connect** – install the extension from the [Plugin Marketplace](https://plugin-marketplace.prusa3d.com/connect/extensions/com.github.aux.fynnoverse.openprinttag-connect)
   (**Install in Connect Local**). The marketplace offers the latest version Prusa has reviewed, which can be older
   than this repository. Details and installing by hand: [openprinttag-connect/README.md](openprinttag-connect/README.md).

Every part's interface is available in English (default) and German; the guides in the subfolders are bilingual too.

### Status

| | |
|---|---|
| Flipper app | tested on hardware (Momentum firmware) |
| PC app over USB | tested on hardware: read, write, edit |
| Connect extension over USB | tested on hardware: Windows |
| Bluetooth | tested on hardware: Windows and Raspberry Pi |

### License

[GPL-3.0-or-later](LICENSE) © 2026 Fynnoverse.

The OpenPrintTag field definitions and the reference codec come from Prusa Research
([OpenPrintTag](https://github.com/prusa3d/OpenPrintTag)), under the MIT License (kept as is, GPL-compatible). OpenPrintTag, Prusa and Prusa Connect
are trademarks of Prusa Research a.s.; this project is not affiliated with or endorsed by Prusa Research.
Flipper Zero is a trademark of Flipper Devices Inc.

---

## Deutsch

> [!IMPORTANT]
> **Mithelfer gesucht: weitere NFC-Leser.** PC-App und Connect-Erweiterung sollen auch mit anderen Lesern als dem
> Flipper Zero laufen: Eigenbauten (ESP32 + PN5180, ST25R3916, ...) und USB-PC/SC-Leser. Eine erste, noch ungetestete
> Grundlage liegt im Branch [`external-reader-support`](https://github.com/Fynnoverse/openprinttag-flipper/tree/external-reader-support).
> Die Flipper-App bleibt nur für den Flipper.
>
> **Du baust oder besitzt so einen Leser?** Lies das [Konzept](docs/multi-reader/CONCEPT.md) und erzähl uns in einem
> [Issue](https://github.com/Fynnoverse/openprinttag-flipper/issues/new?template=reader-support.md) von deiner Hardware.

Prusa-**OpenPrintTag**-NFC-Tags auf Filamentspulen lesen, bearbeiten und schreiben – mit einem
**Flipper Zero**: direkt auf dem Flipper, vom PC aus oder in **Prusa Connect Local**, zum Beispiel auf einem Raspberry Pi.

OpenPrintTag ist Prusas offenes Format für NFC-Tags auf Filamentspulen (NFC-V / ISO 15693, NXP ICODE SLIX2).
Darauf stehen Material, Farbe, Temperaturen, Gewichte und wie viel Filament noch übrig ist.

### Warum ein Flipper Zero?

Prusas OpenPrintTag speichert Material, Farbe, Temperaturen und Restgewicht einer Spule auf einem NFC-Tag,
den Drucker und Prusa Connect lesen können. Nur wenige Spulen haben so einen Tag, und um einen zu beschreiben
oder zu korrigieren, braucht man ein NFC-V-Lese-/Schreibgerät, das die meisten Maker nicht haben – einen
Flipper Zero besitzen aber viele schon.

Der zweite Grund: Der Flipper ist **mobil**. Feste Tag-Reader – auch die offiziellen von Prusa – sind an
einer Stelle verbaut; um einen Tag auszulesen, muss man die Spule zum Reader bringen. Mit dem Flipper ist es
umgekehrt: **Der Reader/Writer kommt zur Spule** – ins Regal, in die Trockenbox, an den Drucker. Jede Spule
selbst taggen, falsche Daten korrigieren, nachsehen, was noch drauf ist, das Restgewicht aktuell halten –
wann und wo man es gerade braucht.

### Inhalt des Repositorys

| Ordner | Was es ist | Läuft auf |
|---|---|---|
| [`openprinttag/`](openprinttag/) | Flipper-Zero-App: Tags direkt am Flipper lesen, anzeigen, bearbeiten und schreiben | Flipper Zero, Momentum-Firmware |
| [`openprinttag-installer/`](openprinttag-installer/) | [Web-Installer](https://fynnoverse.github.io/openprinttag-flipper/) für die Flipper-App, veröffentlicht mit GitHub Pages | Chrome, Edge, Opera (Computer, USB) |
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
- Connect-Erweiterung: Tag als Materials-Spule anlegen, Tags mit Spulen verknüpfen, Restgewicht in beide
  Richtungen abgleichen, Spule einem Drucker-Slot zuweisen, Flipper per Bluetooth direkt auf der Seite koppeln (Linux).
- Bridge: Der Flipper am PC funktioniert in Prusa Connect, und die PC-App bekommt die Materials-Funktionen von Connect.

### Dateien holen

Für die PC-App und alles, was du selbst baust, brauchst du dieses Repository auf deinem Rechner. [Git](https://git-scm.com/downloads)
installieren, dann in einem Terminal:

```sh
git clone https://github.com/Fynnoverse/openprinttag-flipper.git
cd openprinttag-flipper
```

Das legt den Ordner `openprinttag-flipper` mit dem Branch `main` an. Zum Aktualisieren später in diesem Ordner:

```sh
git pull
```

**Welcher Branch?**

| Branch | Was es ist | Dorthin wechseln |
|---|---|---|
| `main` | die letzte Veröffentlichung; empfohlen | `git switch main` |
| `rc` | Vorabversion (Release Candidate): die nächste Version, neuer, aber weniger getestet, kann Fehler haben | `git switch rc` |

Nach dem Wechsel `git pull` ausführen. `git branch --show-current` zeigt, auf welchem Branch du bist.
Ohne Git: auf GitHub **Code → Download ZIP**; zum Aktualisieren neu herunterladen.

### Schnellstart

1. **Flipper-App** – den Flipper per USB anstecken und den [Web-Installer](https://fynnoverse.github.io/openprinttag-flipper/)
   öffnen (die App landet in `apps/NFC/`). Selbst bauen und Details: [openprinttag/README.md](openprinttag/README.md).
2. **PC-App** – [Dateien holen](#dateien-holen), dann `openprinttag-pc/start.bat` doppelklicken (Windows); die App öffnet sich in einem eigenen Fenster.
   Linux und Details: [openprinttag-pc/README.md](openprinttag-pc/README.md).
3. **Prusa Connect** – Erweiterung aus dem [Plugin Marketplace](https://plugin-marketplace.prusa3d.com/connect/extensions/com.github.aux.fynnoverse.openprinttag-connect)
   installieren (**Install in Connect Local**). Dort gibt es die letzte von Prusa geprüfte Version, sie kann älter sein
   als der Stand in diesem Repository. Details und Installation von Hand: [openprinttag-connect/README.md](openprinttag-connect/README.md).

Alle Teile sind auf Englisch (Standard) und Deutsch bedienbar; auch die Anleitungen in den Unterordnern sind zweisprachig.

### Stand

| | |
|---|---|
| Flipper-App | auf Hardware getestet (Momentum-Firmware) |
| PC-App über USB | auf Hardware getestet: lesen, schreiben, bearbeiten |
| Connect-Erweiterung über USB | auf Hardware getestet: Windows |
| Bluetooth | auf Hardware getestet: Windows und Raspberry Pi |

### Lizenz

[GPL-3.0-or-later](LICENSE) © 2026 Fynnoverse. Rechtlich verbindlich ist der englische Text in [LICENSE](LICENSE).

Die OpenPrintTag-Felddefinitionen und der Referenz-Codec stammen von Prusa Research
([OpenPrintTag](https://github.com/prusa3d/OpenPrintTag)), unter der MIT-Lizenz (unverändert, GPL-kompatibel). OpenPrintTag, Prusa und Prusa Connect
sind Marken der Prusa Research a.s.; dieses Projekt steht in keiner Verbindung zu Prusa Research und wird
nicht von ihr unterstützt. Flipper Zero ist eine Marke der Flipper Devices Inc.
