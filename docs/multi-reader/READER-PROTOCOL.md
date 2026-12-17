# Reader protocol (draft v0)

A small protocol for **home-built NFC-V readers** (ESP32 + PN5180, ST25R3916, ...) to talk to the Connect
extension and the PC app over a serial link. The reader is deliberately dumb: it moves **one ISO 15693 frame
to the tag and the answer back**. All OpenPrintTag logic (diffing, locking, verifying, the counter block) lives
on the host in the [tag layer](TAG-LAYER.md), written once per host language. That keeps firmware small, and a
fix to the logic needs no reflashing.

This is a draft for discussion, **nothing implements it on a real device yet**. Feedback from people who build
readers is the point of this document; see [CONCEPT.md](CONCEPT.md).

Language: English.

## What the reader firmware has to do

- Switch the RF field on, talk ISO 15693 (high data rate, 26 kbit/s is fine), add and check the CRC16 of the
  ISO 15693 frame itself, and handle inventory timing.
- Answer two requests: `INFO` and `TRANSCEIVE`.

That is all. No block logic, no OpenPrintTag knowledge.

## Link

USB CDC serial or a UART at **115200 baud, 8N1**, no flow control. (A TCP variant on a fixed port with the same
frames is possible later; not specified here.)

## Frame

```
 A5 | len (u16 LE) | type (u8) | payload (len − 1 bytes) | crc (u16 LE)
```

- `len` counts `type` and `payload`, at most 1025 (payload at most 1024 bytes).
- `crc` is CRC-16/CCITT-FALSE (polynomial `0x1021`, init `0xFFFF`, no reflection, no final xor) over `len`, `type` and
  `payload` (the bytes between `A5` and the CRC). Check value: CRC of the ASCII string `123456789` is `0x29B1`.
- A receiver that sees a wrong CRC or an impossible `len` drops the frame and looks for the next `A5`.
  The host sends one request at a time and waits for its answer; the reader answers each request with exactly one frame.

## Messages

Host → reader:

| Type | Name | Payload |
|---|---|---|
| `0x01` | `INFO` | empty |
| `0x02` | `TRANSCEIVE` | `timeout_ms` (u16 LE), then the ISO 15693 frame **without CRC** (flags, command, parameters) |

Reader → host:

| Type | Name | Payload |
|---|---|---|
| `0x81` | `INFO_RSP` | `proto` (u8, `0` for this draft), `capabilities` (u16 LE, all bits `0` for now, ignore unknown bits), name (UTF-8, rest of the payload, e.g. `ESP32-PN5180 v0.3`) |
| `0x82` | `TRANSCEIVE_RSP` | `status` (u8), then the answer frame **without CRC** (empty unless `status` is `0`) |
| `0xE0` | `ERROR` | `code` (u8), text (UTF-8); for a malformed request |

`TRANSCEIVE` status:

| Status | Meaning | Host treats it as |
|---|---|---|
| `0` | answer received | the answer |
| `1` | no response within `timeout_ms` (no tag, or tag silent) | "no response" (transport error; for an inventory: no tag) |
| `2` | link error: CRC error, collision, RF error | transport error (retried by the tag layer) |
| `3` | busy | transport error |
| `4` | unsupported (frame too long, command refused by the reader) | error, not retried |

Rules for the reader:

- The first byte of an ISO 15693 frame is the flags byte; the reader sends the frame as it is (it may add the
  CRC and set no other flags). For an inventory frame (`26 01 00`) it gives the tag one slot and waits
  `timeout_ms`.
- The answer frame is what the tag sent, with the CRC removed after it was checked. The error flag in the
  first byte is the **tag's** business and goes through unchanged (status `0`, answer `01 xx`).
- One `TRANSCEIVE` at a time; the reader may switch the field off after a while without traffic and on again with the next one.
- A *write* needs about 20 ms until the tag answers; the host passes a `timeout_ms` that is long enough (default 100).

## Example

Host asks for system info of the tag `E0 04 01 08 66 2F 6F BC` (the UID is reversed inside the frame, see TAG-LAYER.md):

```
frame  22 2B BC 6F 2F 66 08 01 04 E0                      (ISO 15693 frame, no CRC)
host → A5 | 0D 00 | 02 | 64 00 22 2B BC 6F 2F 66 08 01 04 E0 | crc
```

The reader answers `A5 | len | 82 | 00 | 00 0F BC 6F ... | crc`: status `0` and the answer frame.
The exact bytes (with CRC) for these examples are in the test vectors of both host implementations.

## Finding the reader

The protocol has no USB IDs of its own. The host opens a serial port only when it is on the **allow list** of the
installation (an option, off by default; same reason the Flipper connection accepts only Flipper USB IDs), sends
`INFO`, and takes the port if the answer is a valid `INFO_RSP` with `proto` it knows. A port that answers
nothing sensible is closed again. A reader firmware may use its own USB VID/PID for a nicer allow list.

## Open questions

- Binary framing (as here) or a line-based text/JSON variant for easier debugging by hand? A text mode could be added as a second
  link mode that the host selects by the first byte it sees.
- Should `INFO_RSP` carry capability bits for multi-block reads, the maximum frame size and the supported data rates?
- TCP/WebSocket transport for Wi-Fi readers: same frames in a stream, or a separate message layer?
- Which hardware do people have? See [HARDWARE.md](HARDWARE.md).
