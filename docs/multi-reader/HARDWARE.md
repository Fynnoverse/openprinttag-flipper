# Reader hardware

Which readers can work with OpenPrintTag tags (NFC-V / ISO 15693, NXP ICODE SLIX2), and what is known.
**Status is "untested" for everything except the Flipper Zero.** Please add what you tried; see
[CONCEPT.md](CONCEPT.md#how-to-help).

An OpenPrintTag reader has to do **ISO 15693 inventory, read and write of single blocks, system info and
(optionally) block security status**. A reader that only does ISO 14443 (NFC-A/B, Mifare) cannot be used.

| Reader | Chip | ISO 15693 | How it connects | Backend | Status |
|---|---|---|---|---|---|
| Flipper Zero + OpenPrintTag app | ST25R3916 (in the Flipper) | yes | USB, Bluetooth | existing (Flipper RPC) | **tested on hardware** (Momentum `mntm-012`) |
| Home-built, ESP32 + PN5180 | NXP PN5180 | yes | serial / Wi-Fi (own firmware) | serial reader protocol (draft) | untested; a [community scanner](https://www.printables.com/model/1581648-openprinttag-scanner) exists with its own firmware and PrusaLink API |
| Home-built, ESP32 + ST25R3916 | ST ST25R3916 | yes | serial / Wi-Fi (own firmware) | serial reader protocol (draft) | untested, no firmware known |
| USB PC/SC reader ACR1552U | NXP | yes (according to [SimplyPrint](https://help.simplyprint.io/en/article/openprinttag-nfc-standard-in-simplyprint-1hjcz8/)) | USB, PC/SC | PC/SC (not started) | untested; needs the vendor's ISO 15693 pseudo-APDUs |
| USB PC/SC readers ACR122U and other PN532-based | NXP PN532 | **no** | – | – | cannot work |
| Prusa's NFC upgrade for the Core One series | – | yes | built into the printer | – | no PC interface known (not verified); out of scope |
| Smartphones | – | – | – | – | out of scope (Web NFC has no NFC-V) |

## Reporting a test

Open an issue with the *Reader support* template, or edit this table in a pull request. Please give:

- the reader, its chip and firmware version,
- how it is connected and what you ran (which backend, which version of this branch),
- what worked: read, write, write protection / locked blocks, several tags in the field,
- the ICODE SLIX2 `ic_ref` value from the system info if you can read it (it is still unverified, see TAG-LAYER.md).
