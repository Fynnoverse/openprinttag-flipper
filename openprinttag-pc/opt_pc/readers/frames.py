"""
ISO 15693 frames (without CRC) as used by the tag layer, addressed mode.

UIDs are canonical here: 8 bytes, MSB first, starting with E0. Inside a frame
the UID travels LSB first; this module reverses at that border.
"""

from __future__ import annotations

from dataclasses import dataclass

from .errors import ReaderError, TagError

FLAGS_ADDRESSED = 0x22  # high data rate + addressed
FLAGS_INVENTORY = 0x26  # high data rate + inventory + 1 slot

CMD_INVENTORY = 0x01
CMD_READ_BLOCK = 0x20
CMD_WRITE_BLOCK = 0x21
CMD_SYSTEM_INFO = 0x2B
CMD_SECURITY_STATUS = 0x2C


def _wire(uid: bytes) -> bytes:
    if len(uid) != 8:
        raise ValueError("a UID has 8 bytes")
    return bytes(reversed(uid))


def inventory() -> bytes:
    return bytes([FLAGS_INVENTORY, CMD_INVENTORY, 0x00])


def system_info(uid: bytes) -> bytes:
    return bytes([FLAGS_ADDRESSED, CMD_SYSTEM_INFO]) + _wire(uid)


def read_block(uid: bytes, block: int) -> bytes:
    return bytes([FLAGS_ADDRESSED, CMD_READ_BLOCK]) + _wire(uid) + bytes([block])


def write_block(uid: bytes, block: int, data: bytes) -> bytes:
    return bytes([FLAGS_ADDRESSED, CMD_WRITE_BLOCK]) + _wire(uid) + bytes([block]) + bytes(data)


def security_status(uid: bytes, first: int, count: int) -> bytes:
    return bytes([FLAGS_ADDRESSED, CMD_SECURITY_STATUS]) + _wire(uid) + bytes([first, count - 1])


def check_response(resp: bytes) -> bytes:
    """The data behind the flags byte; raises TagError for an error response."""
    if not resp:
        raise ReaderError("The tag sent an empty answer.")
    if resp[0] & 0x01:
        raise TagError(resp[1] if len(resp) > 1 else 0)
    return resp[1:]


def _uid_from_wire(raw: bytes) -> bytes:
    if len(raw) != 8:
        raise ReaderError("The tag sent a malformed answer.")
    uid = bytes(reversed(raw))
    if uid[0] != 0xE0:
        raise ReaderError("Not an ISO 15693 tag")
    return uid


def parse_inventory(resp: bytes) -> bytes:
    data = check_response(resp)  # dsfid, UID
    if len(data) < 9:
        raise ReaderError("The tag sent a malformed answer.")
    return _uid_from_wire(data[1:9])


@dataclass
class SystemInfo:
    uid: bytes
    block_count: int | None  # None: the tag did not report its memory size
    block_size: int | None
    ic_ref: int  # -1: not reported
    dsfid: int | None = None
    afi: int | None = None


def parse_system_info(resp: bytes) -> SystemInfo:
    data = check_response(resp)
    if len(data) < 9:
        raise ReaderError("The tag sent a malformed answer.")
    info = data[0]
    uid = _uid_from_wire(data[1:9])
    pos = 9
    out = SystemInfo(uid, None, None, -1)

    def take(n: int) -> bytes:
        nonlocal pos
        if pos + n > len(data):
            raise ReaderError("The tag sent a malformed answer.")
        chunk = data[pos : pos + n]
        pos += n
        return chunk

    if info & 0x01:
        out.dsfid = take(1)[0]
    if info & 0x02:
        out.afi = take(1)[0]
    if info & 0x04:
        m = take(2)
        out.block_count = m[0] + 1
        out.block_size = (m[1] & 0x1F) + 1
    if info & 0x08:
        out.ic_ref = take(1)[0]
    return out


def parse_security_status(resp: bytes, count: int) -> list[int]:
    """Indices of the locked blocks."""
    data = check_response(resp)
    if len(data) < count:
        raise ReaderError("The tag sent a malformed answer.")
    return [i for i in range(count) if data[i] & 0x01]
