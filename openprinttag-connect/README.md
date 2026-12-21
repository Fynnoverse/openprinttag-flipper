# OpenPrintTag for Prusa Connect (local)

[English](#english) · [Deutsch](#deutsch)

---

## English

An extension (module) for self-hosted **Prusa Connect** (v0.1.0-beta.3 or later). It reads, edits and
writes OpenPrintTag NFC tags with a **Flipper Zero** attached to the Connect server – over **USB** or
**Bluetooth**, for example on a Raspberry Pi 5 (see [Where it runs](#where-it-runs)).

- **OpenPrintTag** page in the Connect sidebar: connect the Flipper, read a tag, edit every field,
  write it back, load `.bin` / Flipper `.nfc` (images up to 4 KiB), export `.bin`.
- Works with Prusa's **Materials** module (optional, tested with 0.3.1):
  - **add** a read tag **as a spool** (material from the catalogue – or a new custom material –, weights,
    remaining weight),
  - **link** a tag to an existing spool and copy the **remaining weight** to it,
  - **fill the editor from a spool** and write the result to a new tag.
- The Flipper runs the app `openprinttag.fap` in PC mode; the extension starts it automatically.
- The page follows Connect's language: English (default) or German.

### Requirements

1. Flipper Zero with Momentum firmware and the app at `/ext/apps/NFC/openprinttag.fap`
   (in the `openprinttag` folder: `ufbt launch`, or copy it with qFlipper).
2. Prusa Connect running **directly** on the Pi (release binary or service). Docker: see below.

### Why a Flipper Zero?

Fixed NFC tag readers – including Prusa's official ones – are built in at one place, so you have to bring the
spool to the reader. The Flipper is mobile: the reader/writer comes to the spool, wherever it is. More in the
[main README](../README.md#why-a-flipper-zero).

### Where it runs

The extension runs wherever Prusa Connect Local runs – a Raspberry Pi 5 is only an example. Releases
contain programs for **Linux arm64** (Raspberry Pi 3/4/5 and other 64-bit ARM boards), **Linux amd64**
(PCs, mini PCs, NAS, servers) and **Windows amd64**.

What matters is that the Flipper is attached to **that** machine: plugged in by USB, or within Bluetooth
range of it. The extension talks to the Flipper from the server, not from your browser. So it makes sense
on a local device near your printers and spools – a Pi, a mini PC or the PC next to the printer –, not on a
server in another room, a data centre or the cloud.

### Compatibility

| | Version |
|---|---|
| Prusa Connect Local | 0.1.0-beta.3 or later |
| [Materials](https://plugin-marketplace.prusa3d.com/connect/extensions/com.github.aux.prusa3d.materials) (Prusa, optional) | tested with 0.3.1 |

Materials is optional. Without it, reading, editing and writing tags work; only the spool functions are
missing and the page says the Materials module is not available. Install it from the marketplace page
("Install in Connect Local"). The extension uses these Materials routes: `GET/POST /spools`,
`PATCH /spools/{id}`, `GET /materials/{uuid}` and `POST /custom-materials`.

### Installing on the Pi

Copy the release folder (`release/`, made by `./build.sh` or `make release`) to the Pi, then run there:

```sh
prusa-connect module add github.com/fynnoverse/openprinttag-connect@0.1.4 -from ./release -approve
```

`-approve` enables the module and grants its data directory (it holds `links.json` with the tag↔spool
links). Restart Connect or reload the page; **OpenPrintTag** appears in the sidebar. Every new version
installs the same way.

#### When Connect runs as a systemd service

Prusa's service (`prusa-connect.service`) runs as user `prusa-connect` and may block all devices with
`PrivateDevices=true` – the Flipper on USB would be invisible. Allow it once:

```sh
sudo systemctl edit prusa-connect
```

and enter (leave out the `PrivateDevices`/`DeviceAllow` lines if your unit has no `PrivateDevices=true`):

```ini
[Service]
PrivateDevices=false
DeviceAllow=char-ttyACM rw
SupplementaryGroups=dialout bluetooth
```

Then install as the service user, from the service's working directory (`/var/lib/prusa-connect`); add
`-config <file>` if the service starts with one:

```sh
sudo cp -r release /tmp/openprinttag-release
sudo chown -R prusa-connect: /tmp/openprinttag-release
cd /var/lib/prusa-connect
sudo -u prusa-connect ./bin/prusa-connect module add github.com/fynnoverse/openprinttag-connect@0.1.4 -from /tmp/openprinttag-release -approve
sudo systemctl restart prusa-connect
```

#### Who may use it

Every route asks Connect whether the person calling may do it. Reading the state, the field
schema and the links takes `view_resource` on sink modules (role viewer). Everything that uses
the Flipper or changes data (ports, Bluetooth search, connect, pair, read, write, links) takes
`operate_resource` (role operator). Install with `-approve` so the module may ask both.

#### USB

The user Connect runs as needs access to the serial port (usually `/dev/ttyACM0`). The extension
opens only a port that reports itself as a Flipper Zero (USB 0483:5740):

```sh
sudo usermod -aG dialout <connect-user>   # then restart the service
```

#### Bluetooth (BlueZ)

The Flipper pairs with a PIN. On Linux this works right in the extension: Bluetooth → Scan → choose the
Flipper → **Pair** → type the PIN the Flipper shows. The Connect user needs the group `bluetooth`.
Only a device the search marks as a Flipper can be paired, and it is trusted only once it offered the
Flipper serial service. If the device it has just paired does not offer that service, the extension
removes that new pairing again; it never removes an older one: if the Flipper forgot this server,
remove the old one with `bluetoothctl remove <ADDRESS>` and pair again.
Alternatively, once on the Pi:

```sh
bluetoothctl
  power on
  scan on            # wait until the Flipper shows up (its name)
  pair <ADDRESS>     # type the PIN the Flipper shows
  trust <ADDRESS>
  disconnect <ADDRESS>
  quit
```

Bluetooth must be on on the Flipper, and it must not be connected to a phone. Then in Connect:
OpenPrintTag → Bluetooth → Scan → choose the Flipper → Connect. Connect opens only a device the last
search marked as a Flipper, or the Flipper this server was connected to before. For that one the page shows
**Reconnect to …** while nothing is connected, so no new search is needed.

#### Connecting automatically

In Connect's instance configuration:

```yaml
resources:
  sink:
    openprinttag:
      config:
        autoconnect: usb:/dev/ttyACM0      # or ble:80:E1:26:xx:xx:xx
```

### Bridge: a Flipper on another computer

The Flipper does not have to be attached to the Connect server. [OpenPrintTag PC](../openprinttag-pc/README.md)
on the computer that has the Flipper links to this module and the Flipper then works here like a local one
(`bridge:…` in the connection badge). It also sends tags into the editor and takes the editor's tag. The PC
connects out to Connect, so nothing has to be opened in front of Connect. It needs an API credential with the
`operate` scope and, besides it, the **bridge key**: set the option `bridge_key` (16 characters or more) of the module;
without it the bridge is off, and every bridge call that carries a wrong key is refused after a short pause. Every
bridge route also asks for `operate_resource` (`/bridge/pull` `view_resource`). Routes: `POST /bridge/check`,
`/bridge/attach`, `/bridge/next` (long poll, 8 s), `/bridge/result`, `/bridge/event`, `/bridge/detach`,
`/bridge/tag` (put a tag into the editor) and `/bridge/pull` (take the editor's tag); the key travels in the body
as `key`. What the PC sends is checked like a tag from a local Flipper.

The **module address** OpenPrintTag PC asks for is `https://<your Connect host>/api/v1/modules/com.github.aux.fynnoverse.openprinttag-connect`.
The extension's page shows it ready to copy under the connection card.

### Docker

- **USB:** `--device /dev/ttyACM0` (Compose: `devices: ["/dev/ttyACM0:/dev/ttyACM0"]`) and
  `group_add: [dialout]` or the GID of the device's group.
- **Bluetooth:** the container talks to the host's BlueZ over D-Bus. Mount the socket:
  `-v /run/dbus/system_bus_socket:/run/dbus/system_bus_socket` (Compose: under `volumes`).
  Depending on the host's D-Bus policy, the container user (UID 10001) must be allowed to use BlueZ.
  Untested.

### Building

Needs Go ≥ 1.26.11, Node ≥ 22.12 and a checkout of Prusa Connect (tag `v0.1.0-beta.3`) in `.core/`,
because the SDK and the UI library are not published yet:

```sh
make core       # clones .core/ and builds its packages
make check      # Go vet and tests, UI types and build
make release    # release/ with binaries for linux_arm64, linux_amd64, windows_amd64
```

Without `make`: clone `.core` as in the `Makefile`, then run `./build.sh`.

### Layout

| Part | Contents |
| --- | --- |
| `main.go`, `routes.go`, `device.go`, `faults.go` | process: wire protocol, routes, background jobs, links |
| `internal/flipper` | Flipper RPC over USB (serial) and Bluetooth LE, BlueZ pairing |
| `internal/opt` | OpenPrintTag codec (port of Prusa's reference, tested byte for byte) |
| `ui/` | the page (Svelte 5, Prusa UI library), texts in English and German |
| `module.yaml`, `openapi.json` | manifest and route description |

Note: Materials spools a printer read from a tag carry the tag's `instance_uuid`. Spools added by hand get
their own UUID, so this extension keeps the tag → spool mapping itself (`links.json`) and never writes a
spool UUID to a tag as `instance_uuid`.

### Moving from a pre-release

Pre-releases were called `github.com/openprinttag-flipper/openprinttag-connect`. The extension is now
`github.com/fynnoverse/openprinttag-connect`, which Connect treats as another module with the same instance
name. Remove the old one first (in `/var/lib/prusa-connect`):

```sh
sudo -u prusa-connect ./bin/prusa-connect module remove sink:openprinttag
```

The tag↔spool links of the pre-release are not carried over.

### Publishing to the Plugin Marketplace

Releases are published only through GitHub Actions (`.github/workflows/release.yml` in the repository):
Prusa's builder builds the extension from source, signs it and uploads it. One-time setup:

1. Repository `Fynnoverse/openprinttag-flipper` must be **public**.
2. Repository settings → Environments → create `release`, allow only tags `v*` (ideally with required
   reviewers). Store the secret `PRUSA_CONNECT_EXTENSION_SIGNING_KEY` there with the contents of
   `private_key.pem` (its public key is registered in the marketplace under *Signing keys*).
3. Marketplace → *Trusted publishing*: extension id `com.github.aux.fynnoverse.openprinttag-connect`,
   repository `Fynnoverse/openprinttag-flipper`, workflow `release.yml`, environment `release`.

New version: raise `version` in `module.yaml` (plain `x.y.z`, no `-rc`: Prusa Connect's SDK takes no
pre-release version and refuses a module that reports one), add to `CHANGELOG.md`, commit to the branch `rc`
and merge it into `main` with a pull request. That merge publishes; nothing else does.

---

## Deutsch

Eine Erweiterung (Modul) für den selbst gehosteten **Prusa Connect** (ab v0.1.0-beta.3). Sie liest,
bearbeitet und schreibt OpenPrintTag-NFC-Tags mit einem **Flipper Zero**, der am Connect-Server
hängt – per **USB** oder **Bluetooth**, zum Beispiel an einem Raspberry Pi 5 (siehe [Wo sie läuft](#wo-sie-läuft)).

- Seite **OpenPrintTag** in der Connect-Seitenleiste: Flipper verbinden, Tag lesen, alle Felder
  bearbeiten, auf den Tag schreiben, `.bin`/Flipper-`.nfc` laden (Abbilder bis 4 KiB), `.bin` exportieren.
- Zusammenarbeit mit dem Prusa-Modul **Materials** (optional, getestet mit 0.3.1):
  - gelesenen Tag **als Spule anlegen** (Material aus dem Katalog – oder als neues eigenes Material –,
    Gewichte, Restgewicht),
  - Tag mit einer vorhandenen Spule **verknüpfen** und das **Restgewicht** dorthin übertragen,
  - den Editor **aus einer Spule füllen** und das Ergebnis auf einen neuen Tag schreiben.
- Auf dem Flipper läuft dazu die App `openprinttag.fap` im PC-Modus; sie wird automatisch gestartet.
- Die Seite folgt der Sprache von Connect: Englisch (Standard) oder Deutsch.

### Voraussetzungen

1. Flipper Zero mit Momentum-Firmware und der App unter `/ext/apps/NFC/openprinttag.fap`
   (aus dem Ordner `openprinttag`: `ufbt launch`, oder per qFlipper kopieren).
2. Prusa Connect läuft **direkt** auf dem Pi (Release-Binary oder Dienst). Docker siehe unten.

### Warum ein Flipper Zero?

Feste NFC-Tag-Reader – auch die offiziellen von Prusa – sind an einer Stelle verbaut; die Spule muss zum
Reader. Der Flipper ist mobil: Der Reader/Writer kommt zur Spule, wo immer sie gerade ist. Mehr dazu in der
[Haupt-README](../README.md#warum-ein-flipper-zero).

### Wo sie läuft

Die Erweiterung läuft überall, wo Prusa Connect Local läuft – ein Raspberry Pi 5 ist nur ein Beispiel.
Die Releases enthalten Programme für **Linux arm64** (Raspberry Pi 3/4/5 und andere 64-Bit-ARM-Boards),
**Linux amd64** (PCs, Mini-PCs, NAS, Server) und **Windows amd64**.

Entscheidend ist, dass der Flipper an **diesem** Gerät hängt: per USB eingesteckt oder in dessen
Bluetooth-Reichweite. Die Erweiterung spricht den Flipper vom Server aus an, nicht von deinem Browser.
Sinnvoll ist sie deshalb auf einem lokalen Gerät in der Nähe von Druckern und Spulen – einem Pi, einem
Mini-PC oder dem PC neben dem Drucker –, nicht auf einem Server in einem anderen Raum, im Rechenzentrum oder
in der Cloud.

### Kompatibilität

| | Version |
|---|---|
| Prusa Connect Local | ab 0.1.0-beta.3 |
| [Materials](https://plugin-marketplace.prusa3d.com/connect/extensions/com.github.aux.prusa3d.materials) (Prusa, optional) | getestet mit 0.3.1 |

Materials ist optional. Ohne Materials funktionieren Lesen, Bearbeiten und Schreiben; nur die
Spulen-Funktionen fehlen, und die Seite meldet, dass das Materials-Modul nicht verfügbar ist. Installieren
über die Marktplatzseite („Install in Connect Local“). Die Erweiterung nutzt diese Materials-Routen:
`GET/POST /spools`, `PATCH /spools/{id}`, `GET /materials/{uuid}` und `POST /custom-materials`.

### Installation auf dem Pi

Release-Ordner (`release/`, entsteht mit `./build.sh` oder `make release`) auf den Pi kopieren, dann dort:

```sh
prusa-connect module add github.com/fynnoverse/openprinttag-connect@0.1.4 -from ./release -approve
```

`-approve` schaltet das Modul ein und gibt ihm sein Datenverzeichnis (dort liegt `links.json`
mit den Tag↔Spule-Verknüpfungen). Danach Connect neu starten bzw. die Seite neu laden;
**OpenPrintTag** erscheint in der Seitenleiste. Jede neue Version wird genauso installiert.

#### Wenn Connect als systemd-Dienst läuft

Prusas Dienst (`prusa-connect.service`) läuft als Benutzer `prusa-connect` und kann mit
`PrivateDevices=true` alle Geräte sperren – der Flipper an USB wäre unsichtbar. Einmal freigeben:

```sh
sudo systemctl edit prusa-connect
```

und eintragen (die Zeilen `PrivateDevices`/`DeviceAllow` weglassen, wenn dein Dienst kein
`PrivateDevices=true` hat):

```ini
[Service]
PrivateDevices=false
DeviceAllow=char-ttyACM rw
SupplementaryGroups=dialout bluetooth
```

Installiert wird dann als Dienst-Benutzer aus dem Arbeitsordner des Dienstes (`/var/lib/prusa-connect`);
startet der Dienst mit `-config <Datei>`, diese Option ergänzen:

```sh
sudo cp -r release /tmp/openprinttag-release
sudo chown -R prusa-connect: /tmp/openprinttag-release
cd /var/lib/prusa-connect
sudo -u prusa-connect ./bin/prusa-connect module add github.com/fynnoverse/openprinttag-connect@0.1.4 -from /tmp/openprinttag-release -approve
sudo systemctl restart prusa-connect
```

#### Wer sie nutzen darf

Jede Route fragt Connect, ob die aufrufende Person das darf. Zustand, Feldschema und Verknüpfungen
lesen braucht `view_resource` auf Sink-Module (Rolle Betrachter). Alles, was den Flipper nutzt oder
Daten ändert (Ports, Bluetooth-Suche, Verbinden, Koppeln, Lesen, Schreiben, Verknüpfungen), braucht
`operate_resource` (Rolle Bediener). Mit `-approve` installieren, damit das Modul beides fragen darf.

#### USB

Der Benutzer, unter dem Connect läuft, braucht Zugriff auf den seriellen Port (meist `/dev/ttyACM0`).
Die Erweiterung öffnet nur einen Port, der sich als Flipper Zero meldet (USB 0483:5740):

```sh
sudo usermod -aG dialout <connect-benutzer>   # danach Dienst neu starten
```

#### Bluetooth (BlueZ)

Der Flipper koppelt per PIN-Eingabe. Auf Linux geht das direkt in der Erweiterung: Bluetooth →
Suchen → Flipper wählen → **Koppeln** → die PIN eingeben, die der Flipper zeigt. Der Connect-Benutzer
braucht dafür die Gruppe `bluetooth`. Koppeln lässt sich nur ein Gerät, das die Suche als Flipper
markiert, und vertraut wird ihm erst, wenn es den seriellen Dienst des Flippers anbietet. Bietet das
gerade gekoppelte Gerät diesen Dienst nicht an, löscht die Erweiterung diese neue Kopplung wieder;
eine ältere löscht sie nie: Hat der Flipper diesen Server vergessen, die alte Kopplung mit
`bluetoothctl remove <ADRESSE>` entfernen und neu koppeln. Alternativ einmalig auf dem Pi:

```sh
bluetoothctl
  power on
  scan on            # warten, bis der Flipper erscheint (Name des Flippers)
  pair <ADRESSE>     # die PIN eingeben, die der Flipper anzeigt
  trust <ADRESSE>
  disconnect <ADRESSE>
  quit
```

Bluetooth am Flipper muss an sein, und er darf nicht gerade mit dem Handy verbunden sein.
Danach in Connect: OpenPrintTag → Bluetooth → Suchen → Flipper wählen → Verbinden. Verbunden wird nur
ein Gerät, das die letzte Suche als Flipper markiert hat, oder der Flipper, mit dem dieser Server
schon verbunden war. Für diesen zeigt die Seite **Erneut mit … verbinden**, solange nichts verbunden ist; eine
neue Suche ist dann nicht nötig.

#### Automatisch verbinden

In der Instanz-Konfiguration von Connect:

```yaml
resources:
  sink:
    openprinttag:
      config:
        autoconnect: usb:/dev/ttyACM0      # oder ble:80:E1:26:xx:xx:xx
```

### Bridge: ein Flipper an einem anderen Rechner

Der Flipper muss nicht am Connect-Server hängen. [OpenPrintTag PC](../openprinttag-pc/README.md) auf dem Rechner mit
dem Flipper verbindet sich mit diesem Modul, und der Flipper funktioniert hier wie ein lokaler
(`bridge:…` im Verbindungs-Badge). Außerdem sendet er Tags in den Editor und holt den Editor-Tag. Der PC verbindet
sich nach außen zu Connect, vor Connect muss also nichts freigegeben werden. Nötig ist ein API-Zugang mit dem
Scope `operate` und zusätzlich der **Bridge-Schlüssel**: die Modul-Option `bridge_key` setzen (mindestens 16 Zeichen);
ohne sie ist die Bridge aus, und ein falscher Schlüssel wird nach kurzer Pause abgewiesen. Jede Bridge-Route fragt
zudem `operate_resource` (`/bridge/pull` `view_resource`). Routen: `POST /bridge/check`, `/bridge/attach`,
`/bridge/next` (Long-Poll, 8 s), `/bridge/result`, `/bridge/event`, `/bridge/detach`, `/bridge/tag` (Tag in den Editor
legen) und `/bridge/pull` (Editor-Tag holen); der Schlüssel steht im Body als `key`. Was der PC sendet, wird wie ein Tag eines lokalen Flippers geprüft.

Die **Modul-Adresse**, nach der OpenPrintTag PC fragt, lautet `https://<dein Connect-Host>/api/v1/modules/com.github.aux.fynnoverse.openprinttag-connect`.
Die Seite der Erweiterung zeigt sie unter der Verbindungskarte zum Kopieren an.

### Docker

- **USB:** `--device /dev/ttyACM0` (Compose: `devices: ["/dev/ttyACM0:/dev/ttyACM0"]`) und
  `group_add: [dialout]` bzw. die GID der Gruppe des Geräts.
- **Bluetooth:** Der Container spricht BlueZ des Hosts über D-Bus an. Den Socket einbinden:
  `-v /run/dbus/system_bus_socket:/run/dbus/system_bus_socket` (Compose: unter `volumes`).
  Je nach D-Bus-Richtlinie des Hosts muss der Container-Benutzer (UID 10001) BlueZ nutzen dürfen.
  Ungetestet.

### Selbst bauen

Benötigt Go ≥ 1.26.11, Node ≥ 22.12 und einen Checkout von Prusa Connect (Tag `v0.1.0-beta.3`)
unter `.core/`, weil SDK und UI-Bibliothek noch nicht veröffentlicht sind:

```sh
make core       # klont .core/ und baut dessen Pakete
make check      # Go vet und Tests, UI-Typen und Build
make release    # release/ mit Binaries für linux_arm64, linux_amd64, windows_amd64
```

Ohne `make`: `.core` wie im `Makefile` klonen, dann `./build.sh`.

### Aufbau

| Teil | Inhalt |
| --- | --- |
| `main.go`, `routes.go`, `device.go`, `faults.go` | Prozess: Wire-Protokoll, Routen, Hintergrund-Jobs, Verknüpfungen |
| `internal/flipper` | Flipper-RPC über USB (seriell) und Bluetooth LE, Koppeln über BlueZ |
| `internal/opt` | OpenPrintTag-Codec (Port der Prusa-Referenz, byte-genau getestet) |
| `ui/` | Seite (Svelte 5, Prusa-UI-Bibliothek), Texte Englisch und Deutsch |
| `module.yaml`, `openapi.json` | Manifest und Routenbeschreibung |

Hinweis: Materials-Spulen, die ein Drucker selbst von einem Tag gelesen hat, tragen die
`instance_uuid` des Tags. Manuell angelegte Spulen bekommen eine eigene UUID; deshalb führt
diese Erweiterung die Zuordnung Tag → Spule selbst (`links.json`) und schreibt nie eine
Spulen-UUID als `instance_uuid` auf einen Tag.

### Umzug von einer Vorabversion

Vorabversionen hießen `github.com/openprinttag-flipper/openprinttag-connect`. Die Erweiterung heißt jetzt
`github.com/fynnoverse/openprinttag-connect` und ist für Connect ein anderes Modul mit demselben
Instanznamen. Die alte Version vorher entfernen (im Ordner `/var/lib/prusa-connect`):

```sh
sudo -u prusa-connect ./bin/prusa-connect module remove sink:openprinttag
```

Die Tag↔Spule-Verknüpfungen der Vorabversion werden dabei nicht übernommen.

### Veröffentlichen im Plugin Marketplace

Veröffentlicht wird nur über GitHub Actions (`.github/workflows/release.yml` im Repository): Prusas Builder
baut die Erweiterung aus dem Quellcode, signiert sie und lädt sie hoch. Einmalig einrichten:

1. Repository `Fynnoverse/openprinttag-flipper` muss **öffentlich** sein.
2. Repository-Einstellungen → Environments → `release` anlegen, unter *Deployment branches* nur `main` zulassen (am besten mit
   Pflicht-Freigabe). Darin das Secret `PRUSA_CONNECT_EXTENSION_SIGNING_KEY` mit dem Inhalt der
   `private_key.pem` (der öffentliche Schlüssel steht im Marketplace unter *Signing keys*).
3. Marketplace → *Trusted publishing*: Erweiterungs-ID `com.github.aux.fynnoverse.openprinttag-connect`,
   Repository `Fynnoverse/openprinttag-flipper`, Workflow `release.yml`, Environment `release`.

Neue Version, immer über den Branch `rc` (Release Candidate):

1. In `rc`: `version` in `module.yaml` erhöhen und den Abschnitt `## <version>` im `CHANGELOG.md` ergänzen.
   Jeder Push auf `rc` und jeder Pull Request nach `main` prüft das und baut die Erweiterung probeweise
   (`.github/workflows/rc.yml`), veröffentlicht aber nichts.
2. Pull Request von `rc` nach `main` öffnen und mergen. Nur so wird veröffentlicht: der Merge startet
   `release.yml`, das die Erweiterung im Marketplace veröffentlicht und danach den Tag `v<version>` samt
   GitHub-Release (Notizen aus dem CHANGELOG) anlegt. Die Version muss ein schlichtes `x.y.z` sein: eine
   Version mit `-` (z. B. `0.2.0-rc.1`) wird abgelehnt, weil das SDK von Prusa Connect keine Pre-Release-Version
   kennt und ein Modul, das eine meldet, abweist.
3. Kein anderer Branch kann veröffentlichen: die Umgebung `release` lässt nur `main` zu. In den
   Branch-Regeln für `main` den Check `only-from-rc` als Pflicht setzen, dann nimmt `main` nur Pull Requests
   von `rc` an.
