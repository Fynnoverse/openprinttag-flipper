"""
The tag layer: turns a Transceiver (one ISO 15693 frame in, one answer out)
into whole-image ReadTag / WriteTag. Behaviour is specified in
docs/multi-reader/TAG-LAYER.md and checked by the shared test vectors.
"""

from __future__ import annotations

import asyncio
from abc import ABC, abstractmethod
from dataclasses import dataclass

from . import frames
from .errors import NoResponse, NoTagError, ReaderError, TagError, TransportError

TRIES = 3
MAX_MEMORY = 4096
CMD_TIMEOUT = 0.1  # seconds a single command may take (a write needs about 20 ms)


class Transceiver(ABC):
    """Sends one ISO 15693 frame (flags, command, parameters; no CRC) and returns the answer frame."""

    @abstractmethod
    async def transceive(self, frame: bytes, timeout: float) -> bytes:
        """Raises NoResponse or LinkError (both TransportError) on transport problems."""


@dataclass
class TagData:
    uid: bytes  # 8 bytes, E0 first
    block_count: int
    block_size: int
    memory: bytes


@dataclass
class WriteResult:
    uid: bytes
    written: int  # blocks that changed
    message: str


def _tag_err(e: TagError) -> str:
    return f" (tag error 0x{e.code:02X})"


class TagLayer:
    def __init__(self, transceiver: Transceiver, poll_interval: float = 0.1):
        self.t = transceiver
        self.poll_interval = poll_interval

    # ------------------------------------------------------------ helpers --

    async def _exchange(self, frame: bytes) -> bytes:
        """The answer's data; up to TRIES tries, only on transport errors."""
        last: TransportError | None = None
        for _ in range(TRIES):
            try:
                return frames.check_response(await self.t.transceive(frame, CMD_TIMEOUT))
            except TransportError as e:
                last = e
        assert last is not None
        raise last

    async def _inventory(self, timeout: float) -> bytes:
        loop = asyncio.get_running_loop()
        deadline = loop.time() + timeout
        while True:
            try:
                resp = await self.t.transceive(frames.inventory(), CMD_TIMEOUT)
                return frames.parse_inventory(resp)
            except (TransportError, TagError):
                pass  # nobody there yet
            if loop.time() >= deadline:
                raise NoTagError("No tag found in time.")
            await asyncio.sleep(min(self.poll_interval, max(deadline - loop.time(), 0)))

    async def _geometry(self, uid: bytes) -> tuple[int, int, int]:
        try:
            raw = await self._exchange_full(frames.system_info(uid))
        except TagError as e:
            raise ReaderError("The tag did not answer the system info request" + _tag_err(e) + ".")
        except TransportError:
            raise ReaderError("The tag did not answer the system info request. Hold the tag still.")
        info = frames.parse_system_info(raw)
        if info.block_count is None or info.block_size is None:
            raise ReaderError("The tag did not report its size.")
        bc, bs = info.block_count, info.block_size
        if not (1 <= bs <= 32 and 1 <= bc <= 256 and bs * bc <= MAX_MEMORY):
            raise ReaderError(f"Unsupported tag layout ({bc} blocks of {bs} bytes).")
        return bc, bs, info.ic_ref

    async def _exchange_full(self, frame: bytes) -> bytes:
        """Like _exchange but returns the answer frame as it is (flags byte included)."""
        last: TransportError | None = None
        for _ in range(TRIES):
            try:
                resp = await self.t.transceive(frame, CMD_TIMEOUT)
                frames.check_response(resp)  # raises TagError for an error answer
                return resp
            except TransportError as e:
                last = e
        assert last is not None
        raise last

    async def _read_block(self, uid: bytes, n: int, bs: int) -> bytes:
        try:
            data = await self._exchange(frames.read_block(uid, n))
        except TagError as e:
            raise ReaderError(f"Read block {n} failed" + _tag_err(e))
        except TransportError:
            raise ReaderError(f"Read block {n} failed. Hold the tag still.")
        if len(data) != bs:
            raise ReaderError(f"Read block {n} failed (wrong length)")
        return data

    async def _read_all(self, uid: bytes, bc: int, bs: int) -> bytes:
        out = bytearray()
        for n in range(bc):
            out += await self._read_block(uid, n, bs)
        return bytes(out)

    # ------------------------------------------------------------- reading --

    async def read_tag(self, timeout: float = 30.0) -> TagData:
        uid = await self._inventory(timeout)
        bc, bs, _ic = await self._geometry(uid)
        mem = await self._read_all(uid, bc, bs)
        return TagData(uid, bc, bs, mem)

    # ------------------------------------------------------------- writing --

    async def write_tag(self, image: bytes, uid_check: bytes | None = None, timeout: float = 30.0) -> WriteResult:
        uid = await self._inventory(timeout)
        if uid_check is not None:
            if len(uid_check) > 8:
                raise ReaderError("The tag UID is too long (at most 8 bytes).")
            if uid_check.ljust(8, b"\0") != uid:
                raise ReaderError("Different tag (UID mismatch)")
        bc, bs, _ic = await self._geometry(uid)
        current = await self._read_all(uid, bc, bs)

        total = bc * bs
        n = min(len(image), total)
        n -= n % bs
        target = bytearray(current)
        target[:n] = image[:n]
        if bs == 4 and bc == 80:  # ICODE SLIX2: block 79 is the counter, never written
            target[79 * 4 : 80 * 4] = current[79 * 4 : 80 * 4]

        locked: set[int] = set()
        try:  # any failure of the request: treat every block as unlocked
            locked = set(frames.parse_security_status(await self._exchange_full(frames.security_status(uid, 0, bc)), bc))
        except Exception:  # noqa: BLE001
            locked = set()

        written = 0
        for i in range(bc):
            want = bytes(target[i * bs : (i + 1) * bs])
            if want == current[i * bs : (i + 1) * bs]:
                continue
            if i in locked:
                raise ReaderError(f"Block {i} is locked.\nNothing more written.")
            await self._uninterruptible(self._write_one(uid, i, want))
            written += 1

        if written:
            msg = f"{written} block(s) written and verified."
        else:
            msg = "Tag already up to date."
        return WriteResult(uid, written, msg)

    async def _write_one(self, uid: bytes, i: int, want: bytes) -> None:
        try:
            await self._exchange(frames.write_block(uid, i, want))
        except TagError as e:
            raise ReaderError(f"Write block {i} failed" + _tag_err(e) + " (locked/password?)")
        except TransportError:
            raise ReaderError(f"Write block {i} failed. Hold the tag still.")
        try:
            back = await self._exchange(frames.read_block(uid, i))
        except (TagError, TransportError):
            back = b""
        if back != want:
            raise ReaderError(f"Verify of block {i} failed")

    @staticmethod
    async def _uninterruptible(coro) -> None:
        """A cancel arriving during a block write waits for the block (write and verify) to finish."""
        task = asyncio.ensure_future(coro)
        try:
            await asyncio.shield(task)
        except asyncio.CancelledError:
            try:
                await task
            except Exception:  # noqa: BLE001
                pass
            raise
