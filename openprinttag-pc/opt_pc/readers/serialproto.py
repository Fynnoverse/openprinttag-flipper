"""
The serial reader protocol of docs/multi-reader/READER-PROTOCOL.md (draft v0):
frame encoding with CRC-16/CCITT-FALSE, a resynchronising decoder and a
Transceiver that speaks it over any async byte stream.
"""

from __future__ import annotations

import asyncio
from abc import ABC, abstractmethod

from .errors import LinkError, NoResponse, ReaderError
from .layer import Transceiver

SOF = 0xA5
MAX_LEN = 1025  # type + payload

T_INFO = 0x01
T_TRANSCEIVE = 0x02
T_INFO_RSP = 0x81
T_TRANSCEIVE_RSP = 0x82
T_ERROR = 0xE0

ST_OK, ST_NO_RESPONSE, ST_LINK, ST_BUSY, ST_UNSUPPORTED = 0, 1, 2, 3, 4

PROTO_VERSION = 0


def crc16(data: bytes) -> int:
    """CRC-16/CCITT-FALSE: poly 0x1021, init 0xFFFF, no reflection, no final xor."""
    crc = 0xFFFF
    for b in data:
        crc ^= b << 8
        for _ in range(8):
            crc = ((crc << 1) ^ 0x1021) & 0xFFFF if crc & 0x8000 else (crc << 1) & 0xFFFF
    return crc


def encode_frame(mtype: int, payload: bytes = b"") -> bytes:
    if len(payload) > MAX_LEN - 1:
        raise ValueError("payload too long")
    body = (len(payload) + 1).to_bytes(2, "little") + bytes([mtype]) + payload
    return bytes([SOF]) + body + crc16(body).to_bytes(2, "little")


class FrameDecoder:
    """Feed bytes, get (type, payload) frames; a bad CRC or length drops the frame and resyncs on the next A5."""

    def __init__(self):
        self.buf = bytearray()

    def feed(self, data: bytes) -> list[tuple[int, bytes]]:
        self.buf += data
        out: list[tuple[int, bytes]] = []
        while True:
            i = self.buf.find(bytes([SOF]))
            if i < 0:
                self.buf.clear()
                return out
            del self.buf[:i]
            if len(self.buf) < 3:
                return out
            n = int.from_bytes(self.buf[1:3], "little")
            if n < 1 or n > MAX_LEN:
                del self.buf[0]
                continue
            need = 3 + n + 2
            if len(self.buf) < need:
                return out
            body = bytes(self.buf[1 : 3 + n])
            crc = int.from_bytes(self.buf[3 + n : need], "little")
            if crc16(body) != crc:
                del self.buf[0]
                continue
            out.append((body[2], body[3:]))
            del self.buf[:need]


class ByteStream(ABC):
    """An abstract async byte pipe (serial port, TCP socket, test loopback)."""

    @abstractmethod
    async def write(self, data: bytes) -> None: ...

    @abstractmethod
    async def read(self) -> bytes:
        """Whatever bytes are available; at least one, or b'' when the stream is closed."""


class SerialTransceiver(Transceiver):
    def __init__(self, stream: ByteStream):
        self.stream = stream
        self.dec = FrameDecoder()
        self.pending: list[tuple[int, bytes]] = []
        self.lock = asyncio.Lock()
        self.proto: int | None = None
        self.capabilities = 0
        self.name = ""

    async def _next(self, want: tuple[int, ...], wait: float) -> tuple[int, bytes]:
        loop = asyncio.get_running_loop()
        deadline = loop.time() + wait
        while True:
            while self.pending:
                t, p = self.pending.pop(0)
                if t in want or t == T_ERROR:
                    return t, p
            left = deadline - loop.time()
            if left <= 0:
                raise LinkError("The reader did not answer.")
            try:
                data = await asyncio.wait_for(self.stream.read(), left)
            except asyncio.TimeoutError:
                raise LinkError("The reader did not answer.")
            if not data:
                raise ReaderError("The reader connection was closed.")
            self.pending += self.dec.feed(data)

    async def info(self, wait: float = 2.0) -> str:
        """The INFO handshake; returns the reader's name."""
        async with self.lock:
            await self.stream.write(encode_frame(T_INFO))
            t, p = await self._next((T_INFO_RSP,), wait)
        if t == T_ERROR:
            raise ReaderError(_error_text(p))
        if len(p) < 3:
            raise ReaderError("The reader sent a malformed answer.")
        if p[0] != PROTO_VERSION:
            raise ReaderError(f"The reader speaks protocol version {p[0]}, which this program does not know.")
        self.proto = p[0]
        self.capabilities = int.from_bytes(p[1:3], "little")
        self.name = p[3:].decode("utf-8", "replace")
        return self.name

    async def transceive(self, frame: bytes, timeout: float) -> bytes:
        ms = max(1, min(int(round(timeout * 1000)), 0xFFFF))
        async with self.lock:
            await self.stream.write(encode_frame(T_TRANSCEIVE, ms.to_bytes(2, "little") + frame))
            t, p = await self._next((T_TRANSCEIVE_RSP,), timeout + 1.0)
        if t == T_ERROR:
            raise ReaderError(_error_text(p))
        if not p:
            raise ReaderError("The reader sent a malformed answer.")
        status, rest = p[0], p[1:]
        if status == ST_OK:
            return rest
        if status == ST_NO_RESPONSE:
            raise NoResponse("no response")
        if status in (ST_LINK, ST_BUSY):
            raise LinkError("link error" if status == ST_LINK else "reader busy")
        if status == ST_UNSUPPORTED:
            raise ReaderError("The reader does not support this request.")
        raise ReaderError(f"The reader sent an unknown status ({status}).")


def _error_text(payload: bytes) -> str:
    text = payload[1:].decode("utf-8", "replace") if len(payload) > 1 else ""
    return "The reader refused the request" + (f": {text}" if text else ".")
