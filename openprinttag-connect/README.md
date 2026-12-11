# OpenPrintTag für Prusa Connect (lokal)

Eine Erweiterung (Modul) für den selbst gehosteten **Prusa Connect** (ab v0.1.0-beta.3). Sie liest,
bearbeitet und schreibt OpenPrintTag-NFC-Tags mit einem **Flipper Zero**, der am Connect-Server
hängt – per **USB** oder **Bluetooth**, zum Beispiel an einem Raspberry Pi 5.

- Seite **OpenPrintTag** in der Connect-Seitenleiste: Flipper verbinden, Tag lesen, alle Felder
  bearbeiten, auf den Tag schreiben, `.bin`/Flipper-`.nfc` laden, `.bin` exportieren.
- Zusammenarbeit mit dem Prusa-Modul **Materials** (falls installiert):
  - gelesenen Tag **als Spule anlegen** (Material aus dem Katalog, Gewichte, Restgewicht),
  - Tag mit einer vorhandenen Spule **verknüpfen** und das **Restgewicht** dorthin übertragen,
  - den Editor **aus einer Spule füllen** und das Ergebnis auf einen neuen Tag schreiben.
- Auf dem Flipper läuft dazu die App `openprinttag.fap` im PC-Modus; sie wird automatisch gestartet.

## Voraussetzungen

1. Flipper Zero mit Momentum-Firmware und der App unter `/ext/apps/NFC/openprinttag.fap`
   (aus dem Ordner `openprinttag`: `ufbt launch`, oder per qFlipper kopieren).
2. Prusa Connect läuft **direkt** auf dem Pi (Release-Binary oder Dienst).
   Docker siehe unten.

## Installation auf dem Pi

Release-Ordner (`release/`, entsteht mit `./build.sh`) auf den Pi kopieren, dann dort:

```sh
prusa-connect module add github.com/fynnoverse/openprinttag-connect@0.1.2 -from ./release -approve
```

`-approve` schaltet das Modul ein und gibt ihm sein Datenverzeichnis (dort liegt `links.json`
mit den Tag↔Spule-Verknüpfungen). Danach Connect neu starten bzw. die Seite neu laden;
**OpenPrintTag** erscheint in der Seitenleiste. Jede neue Version wird genauso installiert.

### Wenn Connect als systemd-Dienst läuft

Prusas Dienst (`prusa-connect.service`) läuft als Benutzer `prusa-connect` und sperrt mit
`PrivateDevices=true` alle Geräte – der Flipper an USB wäre unsichtbar. Einmal freigeben:

```sh
sudo systemctl edit prusa-connect
```

und eintragen:

```ini
[Service]
PrivateDevices=false
DeviceAllow=char-ttyACM rw
SupplementaryGroups=dialout bluetooth
```

Installiert wird dann als Dienst-Benutzer mit der Dienst-Konfiguration:

```sh
sudo cp -r release /tmp/openprinttag-release
sudo chown -R prusa-connect: /tmp/openprinttag-release
sudo -u prusa-connect /var/lib/prusa-connect/bin/prusa-connect module add   github.com/fynnoverse/openprinttag-connect@0.1.2   -config /etc/prusa-connect/config.yaml -from /tmp/openprinttag-release -approve
sudo systemctl restart prusa-connect
```

### USB

Der Benutzer, unter dem Connect läuft, braucht Zugriff auf den seriellen Port (meist
`/dev/ttyACM0`):

```sh
sudo usermod -aG dialout <connect-benutzer>   # danach Dienst neu starten
```

### Bluetooth (BlueZ)

Der Flipper koppelt per PIN-Eingabe. Auf Linux geht das direkt in der Erweiterung: Bluetooth →
Suchen → Flipper wählen → **Koppeln** → die PIN eingeben, die der Flipper zeigt. Der Connect-Benutzer
braucht dafür die Gruppe `bluetooth`. Alternativ einmalig auf dem Pi:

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
Danach in Connect: OpenPrintTag → Bluetooth → Suchen → Flipper wählen → Verbinden.
Der Connect-Benutzer braucht Zugriff auf BlueZ über D-Bus (Standard für normale Benutzer;
bei Diensten ggf. Gruppe `bluetooth`).

### Automatisch verbinden

In der Instanz-Konfiguration von Connect:

```yaml
resources:
  sink:
    openprinttag:
      config:
        autoconnect: usb:/dev/ttyACM0      # oder ble:80:E1:26:xx:xx:xx
```

## Docker

- **USB:** `--device /dev/ttyACM0` (Compose: `devices: ["/dev/ttyACM0:/dev/ttyACM0"]`) und
  `group_add: [dialout]` bzw. die GID der Gruppe des Geräts.
- **Bluetooth:** Der Container spricht BlueZ des Hosts über D-Bus an. Den Socket einbinden:
  `-v /run/dbus/system_bus_socket:/run/dbus/system_bus_socket` (Compose: unter `volumes`).
  Je nach D-Bus-Richtlinie des Hosts muss der Container-Benutzer (UID 10001) BlueZ nutzen dürfen.
  Gekoppelt wird auf dem Host mit `bluetoothctl` wie oben. Ungetestet.

## Selbst bauen

Benötigt Go ≥ 1.26.11, Node ≥ 22.12 und einen Checkout von Prusa Connect (Tag `v0.1.0-beta.3`)
unter `.core/`, weil SDK und UI-Bibliothek noch nicht veröffentlicht sind:

```sh
git clone --depth 1 --branch v0.1.0-beta.3 https://github.com/prusa3d/prusa-connect.git .core
(cd .core/packages/svelte && npx pnpm@11.3.0 install --frozen-lockfile && npx pnpm@11.3.0 run build)
(cd .core/packages/typescript && npx pnpm@11.3.0 install --frozen-lockfile && npx pnpm@11.3.0 run build)
./build.sh
```

Das Ergebnis liegt in `release/` (Binaries für `linux_arm64`, `linux_amd64`, `windows_amd64`).

## Aufbau

| Teil | Inhalt |
| --- | --- |
| `main.go`, `routes.go`, `device.go`, `faults.go` | Prozess: Wire-Protokoll, Routen, Hintergrund-Jobs, Verknüpfungen |
| `internal/flipper` | Flipper-RPC über USB (seriell) und Bluetooth LE |
| `internal/opt` | OpenPrintTag-Codec (Port der Prusa-Referenz, byte-genau getestet) |
| `ui/` | Seite (Svelte 5, Prusa-UI-Bibliothek), Texte Deutsch/Englisch |
| `module.yaml`, `openapi.json` | Manifest und Routenbeschreibung |

Hinweis: Materials-Spulen, die ein Drucker selbst von einem Tag gelesen hat, tragen die
`instance_uuid` des Tags. Manuell angelegte Spulen bekommen eine eigene UUID; deshalb führt
diese Erweiterung die Zuordnung Tag → Spule selbst (`links.json`) und schreibt nie eine
Spulen-UUID als `instance_uuid` auf einen Tag.

## Umzug von einer Vorabversion

Vorabversionen hießen `github.com/openprinttag-flipper/openprinttag-connect`. Die Erweiterung heißt jetzt
`github.com/fynnoverse/openprinttag-connect` und ist für Connect ein anderes Modul mit demselben
Instanznamen. Die alte Version vorher entfernen (im Ordner `/var/lib/prusa-connect`):

```sh
sudo -u prusa-connect ./bin/prusa-connect module remove sink:openprinttag
```

Die Tag↔Spule-Verknüpfungen der Vorabversion werden dabei nicht übernommen.

## Veröffentlichen im Plugin Marketplace

Veröffentlicht wird nur über GitHub Actions (`.github/workflows/release.yml` im Repository): Prusas Builder
baut die Erweiterung aus dem Quellcode, signiert sie und lädt sie hoch. Einmalig einrichten:

1. Repository `Fynnoverse/openprinttag-flipper` **öffentlich**.
2. Repository-Einstellungen → Environments → `release` anlegen, nur Tags `v*` zulassen (am besten mit
   Pflicht-Freigabe). Darin das Secret `PRUSA_CONNECT_EXTENSION_SIGNING_KEY` mit dem Inhalt der
   `private_key.pem` (der öffentliche Schlüssel steht im Marketplace unter *Signing keys*).
3. Marketplace → *Trusted publishing*: Erweiterungs-ID `com.github.aux.fynnoverse.openprinttag-connect`,
   Repository `Fynnoverse/openprinttag-flipper`, Workflow `release.yml`, Environment `release`.

Neue Version: `version` in `module.yaml` erhöhen, `CHANGELOG.md` ergänzen, committen und ein GitHub-Release
mit dem Tag `v<version>` veröffentlichen (Pre-Release = Beta-Kanal).

