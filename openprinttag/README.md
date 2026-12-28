[English](#english) · [Deutsch](#deutsch)

# OpenPrintTag for Flipper Zero (Momentum FW)

## English

Reads, edits and writes Prusa **OpenPrintTag** NFC tags (ISO 15693 / NFC-V, NXP ICODE SLIX2).
Built against the SDK of the Momentum firmware (release channel).

### Why a Flipper Zero?

Fixed NFC tag readers – including Prusa's official ones – are built in at one place, so you have to bring the
spool to the reader. The Flipper is mobile: the reader/writer comes to the spool, wherever it is. More in the
[main README](../README.md#why-a-flipper-zero).

### Installation

**In the browser:** plug the Flipper in over USB and open the [web installer](https://fynnoverse.github.io/openprinttag-flipper/) in Chrome, Edge or
Opera on a computer. It installs the file that fits the firmware, as stable version or release candidate, and offers the
`.fap` files for download. There are builds for Momentum and for the official firmware; the app is tested on hardware
with Momentum only.

**Build it yourself.** Get the files with [Git](https://git-scm.com/downloads) (branches `main` and `rc`: [main README](../README.md#getting-the-files)):

```sh
git clone https://github.com/Fynnoverse/openprinttag-flipper.git
cd openprinttag-flipper/openprinttag
```

To update later, run `git pull` there and build again. Install [ufbt](https://pypi.org/project/ufbt/) (`pip install ufbt`) and load the SDK once, here for Momentum
(for the official firmware `ufbt update --channel=release`):

```
ufbt update --index-url=https://up.momentum-fw.dev/firmware/directory.json --channel=release
```

Then, in this folder, either

- connect the Flipper via USB and run `ufbt launch` (builds, installs and starts the app), **or**
- run `ufbt` and copy `dist/openprinttag.fap` to the SD card into `apps/NFC/`.

If the Flipper reports an API mismatch after a firmware update, install or build the app again.

### Features
| Menu | What it does |
|---|---|
| Read tag | Reads the tag and parses the layout (CC → NDEF → `application/vnd.openprinttag` → meta/main/aux) |
| View data | All fields in readable form, including remaining weight (actual/nominal weight − consumed) |
| Edit material (main) | All main fields of the specification: enums (material type …), tags/certifications (multi-select), colors (RGBA), Lab, temperatures, weights, dates (YYYYMMDD), UUIDs, GTIN … |
| Edit usage (aux) | consumed_weight, workgroup, storage location, purchase price/date … |
| Write to tag | Writes only changed 4-byte blocks and reads each one back to verify. If the tag has no OpenPrintTag layout, it is formatted like Prusa's `nfc_initialize.py` does (aux 32 B, counter block 79 is left untouched) |
| New empty data | Empty data set (material class = FFF) |
| Save / Load file | Raw `.opt` image in `apps_data/openprinttag/`; loading also accepts `.nfc` dumps from the Flipper NFC app |
| Language: English | Switches the UI language between English and German (`Sprache: Deutsch`) |

Unknown fields/enum values are preserved when writing back (as required by the specification).
The meta section and the region sizes are never changed.

### Language
The UI is available in English (default) and German. Select the last main menu entry
(`Language: English` / `Sprache: Deutsch`) to toggle. The choice is stored in
`/ext/apps_data/openprinttag/.settings.txt` (Flipper Format, key `Language: en|de`) and loaded at
app start; without that file the app starts in English. Only screen texts are translated: data
written to tags and files and the PC-mode protocol stay unchanged.

### PC mode

On its own, the app needs nothing else. The [PC app](../openprinttag-pc/README.md) and the
[Prusa Connect extension](../openprinttag-connect/README.md) start it in PC mode and use the Flipper as their
NFC reader/writer. The Flipper must then be attached to the computer that runs them – by USB or within
Bluetooth range –, so that computer should be a local device near you (a PC, a Raspberry Pi, a mini PC),
not a remote server.

In PC mode the Flipper shows a menu with **Read tag** and **Write tag**, so you do not have to walk to the
computer for every tag. Read tag runs the same read as the computer's read button and the tag appears in the
PC app / Connect page. Write tag first asks "Write tag?" (the default is **No**; Back also means No) and then
writes the data currently in the editor of the PC app / Connect page. Both need the page open on the computer;
if nothing answers within 10 seconds the Flipper says so.
Result messages (tag read, write OK or failed, cancelled, no answer) disappear after 3 seconds and the menu is
back; Back returns to it at once.

Back in the main menu (and in the PC menu) does not close the app at once: it asks "Exit app?" first; only the
right button (**Yes**) closes it.

### Notes
- Password-protected tags (`protect_page_unlockable`): the main region is write protected; writing then aborts with a message. Aux stays writable.
- When you write data to a *different* tag, `instance_uuid` is removed (it belongs to the UID of the original tag).
- Decimal numbers are stored as half/float32 like in the Prusa reference (e.g. 1.24 → 1.2402).

### Files
- `opt_core.c` – CBOR codec, NDEF/TLV layout, initialization (platform independent, tested against Prusa's test vectors)
- `opt_fields.c` – field definitions (English and German labels) and enum tables
- `opt_i18n.c` – UI texts (English/German) and the language setting
- `opt_nfc.c` – NFC-V read/write (own WRITE SINGLE BLOCK frame, because the Momentum SDK exports no write API)
- `opt_scenes.c`, `opt_app.c` – UI
- `opt_remote.c` – PC mode (RPC data exchange)

## Deutsch

Liest, bearbeitet und schreibt Prusa **OpenPrintTag** NFC-Tags (ISO 15693 / NFC-V, NXP ICODE SLIX2).
Gebaut gegen das SDK der Momentum-Firmware (Release-Kanal).

### Warum ein Flipper Zero?

Feste NFC-Tag-Reader – auch die offiziellen von Prusa – sind an einer Stelle verbaut; die Spule muss zum
Reader. Der Flipper ist mobil: Der Reader/Writer kommt zur Spule, wo immer sie gerade ist. Mehr dazu in der
[Haupt-README](../README.md#warum-ein-flipper-zero).

### Installation

**Im Browser:** den Flipper per USB anstecken und den [Web-Installer](https://fynnoverse.github.io/openprinttag-flipper/) in Chrome, Edge oder Opera am
Computer öffnen. Er installiert die Datei, die zur Firmware passt, als stabile Version oder Vorabversion (RC), und bietet
die `.fap`-Dateien zum Herunterladen an. Es gibt Builds für Momentum und für die offizielle Firmware; auf Hardware getestet
ist die App nur mit Momentum.

**Selbst bauen.** Dateien mit [Git](https://git-scm.com/downloads) holen (Branches `main` und `rc`: [Haupt-README](../README.md#dateien-holen)):

```sh
git clone https://github.com/Fynnoverse/openprinttag-flipper.git
cd openprinttag-flipper/openprinttag
```

Zum Aktualisieren später dort `git pull` ausführen und neu bauen. [ufbt](https://pypi.org/project/ufbt/) installieren (`pip install ufbt`) und einmal das SDK laden, hier für Momentum
(für die offizielle Firmware `ufbt update --channel=release`):

```
ufbt update --index-url=https://up.momentum-fw.dev/firmware/directory.json --channel=release
```

Danach in diesem Ordner entweder

- den Flipper per USB verbinden und `ufbt launch` ausführen (baut, installiert und startet die App), **oder**
- `ufbt` ausführen und `dist/openprinttag.fap` auf die SD-Karte nach `apps/NFC/` kopieren.

Meldet der Flipper nach einem Firmware-Update eine nicht passende API, die App neu installieren oder bauen.

### Funktionen
| Menü (EN / DE) | Was es tut |
|---|---|
| Read tag / Tag lesen | Tag lesen, Layout (CC → NDEF → `application/vnd.openprinttag` → meta/main/aux) parsen |
| View data / Daten anzeigen | Alle Felder lesbar inkl. Restgewicht (actual/nominal weight − consumed) |
| Edit material (main) / Material bearb. (main) | Alle Main-Felder der Spezifikation: Enums (Materialtyp …), Tags/Zertifikate (Mehrfachauswahl), Farben (RGBA), Lab, Temperaturen, Gewichte, Datum (JJJJMMTT), UUIDs, GTIN … |
| Edit usage (aux) / Nutzung bearb. (aux) | consumed_weight, workgroup, Lagerort, Kaufpreis/-datum … |
| Write to tag / Auf Tag schreiben | Schreibt nur geänderte 4-Byte-Blöcke und liest jeden zur Prüfung zurück. Hat der Tag kein OpenPrintTag-Layout, wird er wie mit Prusas `nfc_initialize.py` formatiert (aux 32 B, Zählerblock 79 bleibt unberührt) |
| New empty data / Neue leere Daten | Leerer Datensatz (Material class = FFF) |
| Save / Load file – In Datei speichern / Datei laden | `.opt`-Rohabbild in `apps_data/openprinttag/`; Laden kann auch `.nfc`-Dumps der Flipper-NFC-App |
| Language: English / Sprache: Deutsch | Schaltet die Oberflächensprache zwischen Englisch und Deutsch um |

Unbekannte Felder/Enum-Werte bleiben beim Zurückschreiben erhalten (wie von der Spezifikation verlangt).
Meta-Sektion und Regionsgrößen werden nie verändert.

### Sprache
Die Oberfläche gibt es auf Englisch (Standard) und Deutsch. Der letzte Eintrag im Hauptmenü
(`Language: English` / `Sprache: Deutsch`) schaltet um. Die Auswahl wird in
`/ext/apps_data/openprinttag/.settings.txt` gespeichert (Flipper Format, Schlüssel `Language: en|de`)
und beim App-Start geladen; fehlt die Datei, startet die App auf Englisch. Da die Flipper-Schriften
keine Umlaute haben, werden ae/oe/ue/ss verwendet. Übersetzt werden nur Bildschirmtexte: Daten auf
Tags und in Dateien sowie das PC-Modus-Protokoll bleiben unverändert.

### PC-Modus

Allein braucht die App nichts weiter. Die [PC-App](../openprinttag-pc/README.md) und die
[Prusa-Connect-Erweiterung](../openprinttag-connect/README.md) starten sie im PC-Modus und nutzen den Flipper
als NFC-Lese-/Schreibgerät. Der Flipper muss dann an dem Rechner hängen, auf dem sie laufen – per USB oder in
Bluetooth-Reichweite –, also an einem lokalen Gerät in deiner Nähe (PC, Raspberry Pi, Mini-PC), nicht an einem
entfernten Server.

Im PC-Modus zeigt der Flipper ein Menü mit **Tag lesen** und **Tag schreiben**, damit du nicht für jeden Tag zum
Rechner laufen musst. Tag lesen führt dasselbe Lesen aus wie der Lesen-Knopf am Rechner, der Tag erscheint in der
PC-App / Connect-Seite. Tag schreiben fragt zuerst „Tag schreiben?“ (Vorgabe ist **Nein**; Zurück heißt ebenfalls
Nein) und schreibt dann die Daten, die gerade im Editor der PC-App / Connect-Seite stehen. Beides braucht die
geöffnete Seite am Rechner; antwortet nichts innerhalb von 10 Sekunden, meldet das der Flipper.
Ergebnismeldungen (Tag gelesen, Schreiben OK oder fehlgeschlagen, abgebrochen, keine Antwort) verschwinden nach
3 Sekunden und das Menü ist wieder da; Zurück führt sofort dorthin.

Zurück im Hauptmenü (und im PC-Menü) schließt die App nicht sofort: Sie fragt zuerst „App beenden?“; nur die rechte
Taste (**Ja**) beendet sie.

### Hinweise
- Mit Passwort geschützte Tags (`protect_page_unlockable`): der Main-Bereich ist schreibgeschützt; das Schreiben bricht dann mit einer Meldung ab. Aux bleibt beschreibbar.
- Wenn du Daten auf einen *anderen* Tag schreibst, wird `instance_uuid` entfernt (sie gehört zur UID des Original-Tags).
- Kommazahlen werden wie in der Prusa-Referenz als half/float32 gespeichert (z. B. 1.24 → 1.2402).

### Dateien
- `opt_core.c` – CBOR-Codec, NDEF/TLV-Layout, Initialisierung (plattformunabhängig, gegen Prusas Testvektoren getestet)
- `opt_fields.c` – Felddefinitionen (englische und deutsche Bezeichnungen) und Enum-Tabellen
- `opt_i18n.c` – Oberflächentexte (Englisch/Deutsch) und Spracheinstellung
- `opt_nfc.c` – NFC-V lesen/schreiben (eigener WRITE-SINGLE-BLOCK-Frame, da das Momentum-SDK keine Write-API exportiert)
- `opt_scenes.c`, `opt_app.c` – UI
- `opt_remote.c` – PC-Modus (RPC-Datenaustausch)
