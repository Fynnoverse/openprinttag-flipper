# Support for other NFC readers – concept (draft)

[English](#english) · [Deutsch](#deutsch)

---

## English

**Status: draft and call for collaboration.** Nothing here has been tried on a real reader other than a Flipper
Zero. The groundwork in this branch is code that runs against simulated tags only. Please read, criticise and
improve it, and tell us what hardware you have.

### Goal

OpenPrintTag for Flipper Zero works with the Flipper as NFC-V reader/writer. The **Connect extension** and the
**PC app** should also work with other readers, for example home-built ones (ESP32 + PN5180, ST25R3916, ...) and
USB PC/SC readers that speak ISO 15693. The **Flipper app stays Flipper-only** and is not changed.

Out of scope: Prusa's reader built into the printer (no public PC interface known; not verified), smartphones
(Web NFC has no NFC-V), readers that cannot do ISO 15693 (for example PN532, ACR122U).

### Idea in one picture

```
 editor, codec, links ........ unchanged
        │  ReadTag / WriteTag (whole memory image)
 tag layer ................... NEW, once per host language (Go for the extension, Python for the PC app)
        │  ISO 15693 frames
 transceiver ................. NEW, one method: frame in, answer out
        │
 serial reader protocol / PC/SC / ...
```

The Flipper app does the tag work itself (diff write, lock check, counter block, verification). For every other
reader the **host** does it, so a reader only has to move one ISO 15693 frame to the tag and the answer back.
Firmware stays small, and a fix needs no reflashing.

- [TAG-LAYER.md](TAG-LAYER.md) – exactly what the host does when it reads and writes (the rules of the Flipper app).
- [READER-PROTOCOL.md](READER-PROTOCOL.md) – draft of a serial protocol for home-built readers.
- [HARDWARE.md](HARDWARE.md) – which readers could work, and who tested what.
- [test-vectors/vectors.json](test-vectors/vectors.json) – shared test vectors; both implementations replay them.

### What exists in this branch

| Part | Where | State |
|---|---|---|
| Specification, test vectors | this folder | draft |
| Tag layer, serial protocol, simulated tag and reader (Go) | `openprinttag-connect/internal/nfcv/` | complete for the spec, tested with the vectors |
| Tag layer, serial protocol (Python) | `openprinttag-pc/opt_pc/readers/`, `tests/test_readers.py` | complete for the spec, tested with the vectors |
| `readerDevice`: any reader as a `device` of the extension | `openprinttag-connect/readerdevice.go` | works with the simulated tag and over the serial protocol |
| Connection for serial readers in the extension (`reader_ports`, `POST /connect` with `type: reader`, `autoconnect: reader:<port>`, page: third tab) | `openprinttag-connect/` | done, **off by default**; refuses everything except an allowed, listed, non-Flipper port that answers INFO |
| Connection for serial readers in the PC app (`--reader-port`, `OPENPRINTTAG_READER_PORTS`, API `type: reader`) | `openprinttag-pc/opt_pc/reader_device.py` | done, **off by default**; page of the PC app does not show it yet (API only) |
| `pcsc:` connection | – | not started |
| PC/SC backend | – | not started; needs the ISO 15693 command wrapper of a real reader (see below) |
| A reference firmware for an ESP32 reader | – | not started; help wanted |

Run the tests: `go test ./...` in `openprinttag-connect/`, and `py -m pytest tests/test_readers.py` in `openprinttag-pc/`.

### Safety rules that stay

- The extension and the PC app open only what they know is a supported reader. Other serial ports are **not**
  opened because they might be something else. A connection kind for home-built readers has to come with an option
  that is **off by default** and an allow list of ports.
- A reader is not trusted: what it sends goes through the same size and layout checks as an imported file.
- The same tag must keep its identity: UIDs are always `E0` first (see TAG-LAYER.md), because tag→spool links use them.

### What we do not know yet (please help)

- **PC/SC:** how a given reader wraps ISO 15693 commands (the ACR1552U uses vendor-specific pseudo-APDUs). We do not
  invent these bytes; the wrapper is written once someone with the reader and its manual provides or tests it.
- **IC reference of ICODE SLIX2** in the system info: we keep the old 80 × 4 rule until it is verified on hardware.
- **Timing** of writes on real readers (the vectors use a simple retry rule).
- **Which readers people actually have**, and whether the serial protocol is what reader builders want.

### How to help

1. Open an issue with the *Reader support* template: your reader, chip, how it connects, whether it can do ISO 15693.
2. Comment on [READER-PROTOCOL.md](READER-PROTOCOL.md): is it too much, too little, the wrong shape for your firmware?
3. Own a PC/SC reader or an ESP32 + PN5180 / ST25R board and an OpenPrintTag (or any ICODE SLIX2 tag)? Run the
   tests of your reader once a backend exists, and record the result in [HARDWARE.md](HARDWARE.md).
4. Write or port a firmware that speaks the protocol, and add test vectors for cases we missed.

Everything is GPL-3.0-licensed like the rest of the repository. This project is not affiliated with Prusa Research.

---

## Deutsch

**Stand: Entwurf und Aufruf zur Zusammenarbeit.** Nichts davon wurde mit einem echten Reader außer dem Flipper
Zero ausprobiert. Der Code in diesem Branch läuft nur gegen simulierte Tags. Bitte lesen, kritisieren,
verbessern, und sag uns, welche Hardware du hast.

### Ziel

OpenPrintTag für Flipper Zero arbeitet mit dem Flipper als NFC-V-Leser/Schreiber. Die **Connect-Extension** und
die **PC-App** sollen auch mit anderen Lesern laufen: Eigenbauten (ESP32 + PN5180, ST25R3916, ...) und
USB-PC/SC-Leser, die ISO 15693 können. Die **Flipper-App bleibt nur für den Flipper** und wird nicht verändert.

Nicht Teil davon: Prusas im Drucker eingebauter Leser (keine öffentliche PC-Schnittstelle bekannt, nicht
geprüft), Smartphones (Web NFC kann kein NFC-V), Leser ohne ISO 15693 (z. B. PN532, ACR122U).

### Die Idee

Der Flipper erledigt die Tag-Arbeit selbst (nur geänderte Blöcke schreiben, Sperren prüfen, Zählerblock
schützen, zurücklesen). Bei jedem anderen Leser macht das der **Host** (Extension oder PC-App). Der Leser muss nur
einen ISO-15693-Frame zum Tag bringen und die Antwort zurückgeben. Dadurch bleibt die Firmware klein, und
Korrekturen brauchen kein neues Flashen.

- [TAG-LAYER.md](TAG-LAYER.md): genau, was der Host beim Lesen und Schreiben tut (die Regeln der Flipper-App).
- [READER-PROTOCOL.md](READER-PROTOCOL.md): Entwurf eines seriellen Protokolls für Eigenbau-Leser.
- [HARDWARE.md](HARDWARE.md): welche Leser funktionieren könnten und wer was getestet hat.
- [test-vectors/vectors.json](test-vectors/vectors.json): gemeinsame Testvektoren, beide Implementierungen spielen sie ab.

### Was es in diesem Branch gibt

Spezifikation und Testvektoren; die Tag-Schicht samt seriellem Protokoll und simuliertem Tag/Leser in Go
(`openprinttag-connect/internal/nfcv/`) und in Python (`openprinttag-pc/opt_pc/readers/`), beide gegen die
Vektoren getestet; die Verbindung zu seriellen Lesern in Extension (Option `reader_ports`) und PC-App
(`--reader-port`), **standardmäßig aus**; die Seite der PC-App zeigt sie noch nicht. Noch nicht begonnen: ein
PC/SC-Backend, eine Referenz-Firmware für ESP32.

### Sicherheitsregeln, die bleiben

- Extension und PC-App öffnen nur, was sie als unterstützten Leser kennen. Fremde serielle Ports werden **nicht**
  geöffnet. Eine Verbindungsart für Eigenbauten kommt mit einer Option, die **standardmäßig aus** ist, und einer Port-Freigabeliste.
- Ein Leser wird nicht blind vertraut: Seine Daten durchlaufen dieselben Größen- und Layout-Prüfungen wie eine importierte Datei.
- Ein Tag behält seine Identität: UIDs stehen immer mit `E0` vorn (siehe TAG-LAYER.md), weil die Zuordnung Tag→Spule sie nutzt.

### Was wir noch nicht wissen (Hilfe willkommen)

- **PC/SC:** Wie ein Leser ISO-15693-Befehle verpackt (der ACR1552U nutzt herstellerspezifische Pseudo-APDUs).
  Diese Bytes erfinden wir nicht, sie kommen von jemandem mit Leser und Handbuch.
- **IC-Referenz des ICODE SLIX2** in der System-Info: Bis sie an Hardware geprüft ist, bleibt die alte 80×4-Regel.
- **Zeitverhalten** beim Schreiben auf echten Lesern.
- **Welche Leser ihr wirklich habt**, und ob das serielle Protokoll das ist, was Leser-Bauer brauchen.

### Mithelfen

1. Issue mit der Vorlage *Reader support* öffnen: dein Leser, Chip, Anbindung, ISO 15693 ja/nein.
2. [READER-PROTOCOL.md](READER-PROTOCOL.md) kommentieren: zu viel, zu wenig, falsche Form für deine Firmware?
3. PC/SC-Leser oder ESP32 + PN5180 / ST25R und einen OpenPrintTag (oder einen ICODE-SLIX2-Tag)? Teste, sobald es
   ein Backend gibt, und trage das Ergebnis in [HARDWARE.md](HARDWARE.md) ein.
4. Eine Firmware schreiben oder portieren, die das Protokoll spricht, und Testvektoren für übersehene Fälle ergänzen.

Alles unter GPL-3.0 wie der Rest des Repositorys. Das Projekt steht in keiner Verbindung zu Prusa Research.
