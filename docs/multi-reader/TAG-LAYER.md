# Tag layer (draft v0)

The tag layer is the part that turns "an NFC-V reader" into "something OpenPrintTag can read and write".
It is the same code for every reader that is not a Flipper running the OpenPrintTag app (the app has this
logic built in, see `openprinttag/opt_nfc.c`, `do_write`). It is written twice, in Go
(`openprinttag-connect/internal/nfcv`) and in Python (`openprinttag-pc/opt_pc/readers`), and **both must
behave exactly as described here**. The shared test vectors in [`test-vectors/vectors.json`](test-vectors/vectors.json)
are replayed by both test suites.

Language: English. A short German summary is in [CONCEPT.md](CONCEPT.md).

## Layers

```
 Connect extension / PC app            (unchanged: editor, codec, links)
          │  ReadTag / WriteTag        whole memory image in, whole image out
 ┌────────▼────────┐
 │  Tag layer      │  this document: diff write, lock check, counter block, verify
 └────────┬────────┘
          │  ISO 15693 frames          flags | command | UID | parameters   (no CRC)
 ┌────────▼────────┐
 │  Transceiver    │  one method: send a frame, get the answer frame
 └────────┬────────┘
          │
   backend: serial reader protocol (READER-PROTOCOL.md), PC/SC, ...
```

A backend only has to move one ISO 15693 frame to the tag and the answer back. It does not have to know
anything about OpenPrintTag, blocks or locking.

## Conventions

- **UID order.** A UID is 8 bytes, **MSB first, so it starts with `E0`** (`E0 04 01 08 ...`). This is the order
  the Flipper reports and the order in the `.nfc` files. Inside ISO 15693 frames the UID travels LSB first
  (reversed). The tag layer reverses at that border; a backend never has to care. The UID is the key of the
  tag→spool links in Connect, so a different order would make the same tag look new. A UID that does not start
  with `E0` after reversal is refused ("not an ISO 15693 tag"), which also catches a backend that reverses once too often.
- **Addressed mode.** Every frame after the inventory is addressed to the UID found there, so a second tag in the
  field is never written by accident.
- **Geometry.** `block_size` 1..32, `block_count` 1..256, and `block_size × block_count` at most 4096. Anything
  else is an error ("unsupported tag layout"). A reader is not trusted: the result goes through the same
  `checkImport` / size checks as an imported file.
- **Errors.** Two kinds on the transceiver: *no response* (timeout, no tag) and *link error* (CRC error, collision,
  field problem); both are **transport errors** and may be retried. A response frame with the error flag is a
  **tag error** (code in the second byte) and is never retried.
- **Messages.** The texts below are English and part of the behaviour; tests compare them (substring,
  case-insensitive).

## ISO 15693 frames used

Flags `0x22` = high data rate + addressed. All numbers are bytes; `UID↔` means the UID reversed (LSB first).

| Operation | Request | Response (flags byte first; `0x00` = ok, `0x01` = error + code) |
|---|---|---|
| Inventory | `26 01 00` (1 slot, mask length 0; not addressed) | `00 dsfid UID↔` |
| Get system info | `22 2B UID↔` | `00 info UID↔ [dsfid] [afi] [nblocks−1, bsize−1] [ic_ref]`; the optional fields are present when the matching bit of `info` is set (bit0 dsfid, bit1 afi, bit2 memory size, bit3 ic ref) |
| Read single block | `22 20 UID↔ block` | `00 data…` |
| Write single block | `22 21 UID↔ block data…` | `00` |
| Get multiple block security status | `22 2C UID↔ first count−1` | `00` then one byte per block, bit0 = locked |

`bsize−1` is in the low 5 bits of its byte. Tags with more than 256 blocks (extended commands) are out of scope.
The exact bytes are pinned by the `frames` section of the test vectors.

## Reading a tag: `ReadTag(timeout)`

1. Inventory until a tag answers or `timeout` passes (poll about every 100 ms). No tag: error "No tag found in time."
2. Get system info (up to 3 tries on transport errors). It must contain the memory size; otherwise "The tag did not report its size."
3. Check the geometry (above).
4. Read every block with *read single block* (up to 3 tries per block on transport errors). Failure: `Read block N failed` (plus
   ` (tag error 0xNN)` for a tag error).
5. Return `{uid, block_count, block_size, memory}`; `memory` has exactly `block_count × block_size` bytes.

*Read multiple blocks* is faster and can be added later as an optimisation behind a capability; single reads work on every tag.

## Writing a tag: `WriteTag(image, uid_check, timeout)`

This is `do_write` of the Flipper app, rule by rule.

1. Inventory as above. If `uid_check` is given (up to 8 bytes, zero padded) and differs from the tag's UID:
   error `Different tag (UID mismatch)`, nothing written.
2. System info and geometry as above, then read the whole memory (the "current" image).
3. Target image = current image, with the first `n` bytes replaced by `image`, where
   `n = min(len(image), block_count × block_size)` rounded **down** to whole blocks.
   Blocks behind `n` keep what is on the tag.
4. **Counter block.** If `block_size == 4` and `block_count == 80` (ICODE SLIX2), block 79 of the target is
   always the current block 79: the tag's counter is never written.
   (Detecting SLIX2 by its IC reference from the system info would be cleaner, but the value is not verified on
   hardware yet, so the 80 × 4 rule stays the rule; `ic_ref` is only recorded.)
5. Ask for the security status of all blocks (one *get multiple block security status*). If that fails for any
   reason (the tag does not support it, or the request fails after its tries), treat every block as unlocked; a
   locked block then fails in step 6 with its tag error.
6. For each block in ascending order whose target differs from the current content:
   1. If it is locked: stop with `Block N is locked.` Nothing after it is written (blocks before it stay written).
   2. Write it. Up to **3 tries**, **only transport errors are retried**. A tag error ends the write at once:
      `Write block N failed (tag error 0xNN)`. Three transport errors: `Write block N failed. Hold the tag still.`
   3. Read the block back (single read; up to 3 tries on transport errors). A different content or a failed read:
      `Verify of block N failed`.
7. Result `{uid, written, message}`; `written` counts only blocks that changed. Message: `"{written} block(s) written and verified."`,
   or `"Tag already up to date."` when nothing differed.

The caller (Connect / PC app) builds the complete image with the OpenPrintTag codec, as it does for the Flipper.

## Cancelling

`ReadTag` / `WriteTag` take a cancellation (Go: `context`, Python: task cancellation). A cancel stops polling and
returns; a write is only interrupted between blocks, never inside a block write.

## Test vectors

[`test-vectors/vectors.json`](test-vectors/vectors.json) holds

- `tags`: simulated tags (UID, geometry, memory, optional `ic_ref`),
- `frames`: the exact request bytes and sample responses with their parsed meaning,
- `read` and `write`: cases with the faults the fake tag injects and what the tag layer must do.

A data value is `{hex}`, `{repeat, times}`, `{seq: n}` (byte *i* = *i* mod 256) or `{segments: [...]}`; spaces in hex are ignored.
Faults of a simulated tag: `locked` (block list), `write_tag_error {block, code}`, `read_tag_error {block, code}`,
`write_transport_errors {block, times}` / `read_transport_errors {block, times}` (that many transport errors, then it works),
`corrupt_write` (block that acknowledges a write but stores something else). `tag: null` means no tag in the field.
In a `write` case, `write_attempts` lists every *write single block* command the tag received, in order (`{range: [a, b]}` = a..b inclusive).

A new implementation (another language, another project) is conformant when it passes all vectors.
