# Changelog

## 0.1.9

- The Flipper app can be installed from the browser: <https://fynnoverse.github.io/openprinttag-flipper/> (Chrome, Edge or Opera, USB). The connection card links to it while no Flipper is connected, and the messages for a missing or unsuitable app name it.

## 0.1.8

- Security: `PUT /links/{key}` takes `primary_color` only as `#rrggbb` or `#rrggbbaa`, and the page shows nothing else as the colour of a tag. Before, a stored `url(...)` was loaded by the browser of whoever opened that spool's tag.

## 0.1.7

- While nothing is connected, **Reconnect to …** opens the last Flipper (USB port or Bluetooth address) with one click.
- Materials: a spool that is on a printer shows where ("On MK4S · Slot 1"), on the linked spool and in the spool list. Weights from Materials are shown in whole grams.
- A linked spool keeps the fields of its tag (saved on linking and after every read or write of the tag). Picking a spool in the list loads them at once, also without the tag, with the weight left from Materials; the editor then stands for that spool's tag (its UID is shown and checked on writing). A tag just read and linked to no spool keeps its UID. The spool's notes in Materials name the NFC tag.
- Fixed: "New empty data" and loading a file could leave the editor unchanged or empty.
- Fixed: a tag read or written in OpenPrintTag PC counted as a loaded file here, so its UID was neither saved with the spool nor checked. Update the PC app too.
- Fixed: a tag whose material region holds no data (zeroed) could not be written ('"the fields cannot be encoded"'). It is written anew now.
- Layout: buttons with long labels wrap instead of running out of their card.
- The connection card shows the state of the bridge: "Bridge active" with the name of the Flipper of OpenPrintTag PC while it is connected, "Bridge ready" while the bridge key is set and no PC has attached, "Bridge off" without a bridge key. `GET /status` carries `bridge` (`enabled`, `attached`).
- A tag that OpenPrintTag PC sends (`POST /bridge/tag`) is shown in the editor at once, also when it has the same UID as the tag shown before. Before, only the memory info changed and the fields kept the old data. `GET /status` carries `tag_push`, a counter the page watches.
- The page shows the module address OpenPrintTag PC asks for (`<Connect address>/api/v1/modules/<namespace>`) with a copy button, and the README gives it in full.
- Pre-release versions (`x.y.z-rc.1`) are not published any more: Prusa Connect's SDK takes no pre-release and refuses a module that reports one. A release is the merge of `rc` into `main` with a plain `x.y.z`.

## 0.1.6

- The editor can put a spool on a printer slot or tool: the new section "On the printer" lists the printers and their tools or slots from the Materials module and assigns the spool of the tag to one. A slot that is busy, printing or reports its own filament is refused with the reason shown.
- Materials: pick a material by brand and name from the catalogue to fill in the editor; the brand field suggests the known brands. "Materials → tag" takes the weight left of a linked spool into the editor, optionally writing the tag at once; the weights of tag and Materials are shown side by side.
- Bluetooth: Flippers with a custom Bluetooth name are found (the 16-bit Flipper advertising UUID 0x3080-0x308F is accepted by the scan and the pairing check).
- The OpenPrintTag PC app starts as its own window without a console, and a desktop shortcut can be created.
- The license is now GPL-3.0-or-later (was MIT). Prusa's OpenPrintTag field tables and codec stay under MIT.
- Longer extension summary in the manifest.

## 0.1.5

- Bridge: a Flipper attached to another computer works through OpenPrintTag PC. The PC connects out to this module (`POST /bridge/attach`, `/bridge/next` as an 8 second long poll, `/bridge/result`, `/bridge/event`, `/bridge/detach`) and its Flipper becomes the module's device, shown as `bridge:…`; read, write, cancel and the requests picked on the Flipper work as on a local one. `POST /bridge/tag` puts a tag into the editor, `POST /bridge/pull` takes the editor's tag, `POST /bridge/check` tests the credentials. The bridge needs the new secret option `bridge_key` (16 characters or more) besides the caller's API token: every call carries it as `key` in the body, a module without it refuses the whole bridge, and a wrong key waits half a second before the refusal (`BRIDGE_KEY_REFUSED`). All routes take `operate_resource` (`/bridge/pull` `view_resource`); a tag from the PC is checked like one from a local Flipper, a session id is needed for every call, another attach or a disconnect ends the session (410 `BRIDGE_GONE`), and 30 seconds of silence drop it.
- Read tag and Write tag can be started on the Flipper itself (protocol version 2). The page runs the read, or the write of the data in its editor, as if its own button was pressed; a write is confirmed on the Flipper first. New route `POST /reject` tells the Flipper when the page cannot do it; `GET /status` carries `flipper_request`.

## 0.1.4

Changes from Prusa's review of 0.1.3.

- `POST /ble/pair` now requires that the pairing agent was asked for the PIN (`RequestPasskey`/`RequestPinCode`) for that device. When `Pair` succeeds without it (the other device asked for no passkey, so BlueZ completed the pairing itself), the new bond is removed again, `Trusted` is not set and an error is returned.
- The Bluetooth address is shown next to the name in the device picker.
- A tag read from the Flipper is capped like an import (`checkImport`): image size, block layout and UID length.

## 0.1.3

Changes from Prusa's review of 0.1.2.

- Every route asks Connect whether the person calling may take its action: `view_resource` to read (state, schema, links, encoding), `operate_resource` to use the Flipper or change data. A request that did not come through Connect is refused. The manifest lists both under `checks`.
- Listing the serial ports and searching for Bluetooth devices are now `POST /ports` and `POST /ble/devices` and take `operate_resource`; no `GET` touches the hardware.
- `POST /connect` and `autoconnect` open only a serial port that reports itself as a Flipper Zero (USB 0483:5740) at that moment, by the name the system lists.
- `POST /ble/pair` pairs only a device the last Bluetooth search marked as a Flipper and that names itself a Flipper or offers the Flipper serial service. It never removes a device that was paired before, the pairing agent answers only for that one device and refuses numeric comparison and pairing without a passkey, and `Trusted` is set only after the paired device offered the Flipper serial service. When the device it has just paired does not offer that service, it removes exactly that new bond again. A bond the Flipper has forgotten is removed by the operator (`bluetoothctl remove <address>`). The pairing log no longer contains passkeys or PINs.
- `POST /connect` with `type: ble` opens only a device the last Bluetooth search marked as a Flipper, or the Flipper this module was connected to before; any other address is refused with `NOT_FLIPPER`.
- `POST /import` takes an image of at most 4 KiB (and at most 64 KiB of base64 data) with a block layout that fits it; larger files are refused. The meta section of a tag is decoded from its first 512 bytes only, CBOR maps are indexed so many keys no longer take quadratic time, and the tag is decoded for `GET /status` without holding the module's lock.
- `PUT /links/{key}` takes only the keys the page builds (a lowercase instance UUID, or `uid-` and 2 to 32 lowercase hex digits) and at most 5000 links.
- `app_path` must be a `.fap` under `/ext/apps/` without `.` or `..` segments; any other value falls back to the default and is logged.
- `autoconnect` runs as a connect job like `POST /connect`; a dropped link clears only its own device, and a connect never leaves an earlier device open. Encoding for `/write` and `/encode` no longer runs under the module's lock.
- A failed access check answers a fixed reason; the details go to the module's log.
- `scripts/gen_locales.js` is removed; it read the PC app's texts with `eval`, and `ui/src/locales/*.json` are the source of the texts now.

## 0.1.2

- First public release.
- Read, edit and write OpenPrintTag tags through a Flipper Zero attached to the Connect server, over USB or Bluetooth.
- Pair the Flipper over Bluetooth from the page (Linux/BlueZ) by typing the PIN the Flipper shows.
- Add a tag as a Materials spool (a material missing from the catalogue becomes a custom material), link tags to spools, and sync the remaining weight.
