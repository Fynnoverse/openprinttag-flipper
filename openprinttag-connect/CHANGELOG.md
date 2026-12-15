# Changelog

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
