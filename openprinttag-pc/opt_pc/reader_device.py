"""
Readers other than a Flipper (docs/multi-reader/): the gated serial connection.

Off unless the operator allows serial ports: ``--reader-port PORT`` (repeatable)
or the environment variable ``OPENPRINTTAG_READER_PORTS`` (comma or space
separated). A port is opened only if it is on that list, the system lists it
right now and it is not a Flipper. The name that is opened is the one the system
lists, never the caller's string. After opening, the reader has to answer the INFO
handshake of READER-PROTOCOL.md within a second.

A ReaderDevice offers what server.py uses from the Flipper's OptDevice (read_tag,
write_tag, cancel, reject, stop_app, close, busy, status_cb, request_cb); the
things only a Flipper has are no-ops.
"""

from __future__ import annotations

import asyncio
import logging
import os
import re

from . import i18n
from .flipper import DeviceError
from .readers import ByteStream, NoTagError, ReaderError, SerialTransceiver, TagLayer, TransportError

log = logging.getLogger("opt_pc.reader")

ENV_VAR = "OPENPRINTTAG_READER_PORTS"
BAUD = 115200
HANDSHAKE_WAIT = 1.0
FLIPPER_VID_PID = (0x0483, 0x5740)
MAX_ENTRY = 64
MAX_MEMORY = 4096

ALLOWED: list[str] = []  # the allow list; empty = the feature is off


# ------------------------------------------------------------ allow list --


def _valid_entry(entry: str) -> bool:
    return 0 < len(entry) <= MAX_ENTRY and not any(ord(c) < 32 or ord(c) == 127 for c in entry)


def parse_entries(values, split: bool = False) -> list[str]:
    """Valid, distinct entries; an invalid one is ignored with a warning."""
    out: list[str] = []
    for value in values:
        parts = re.split(r"[,\s]+", value) if split else [value]
        for raw in parts:
            entry = raw.strip()
            if not entry and split:
                continue
            if not _valid_entry(entry):
                log.warning("ignoring an invalid reader port entry: %r", entry[:MAX_ENTRY])
                continue
            if entry not in out:
                out.append(entry)
    return out


def configure(cli_ports=(), env: str | None = None) -> None:
    """Set the allow list from the command line and the environment."""
    if env is None:
        env = os.environ.get(ENV_VAR, "")
    entries = parse_entries([env], split=True)
    ALLOWED[:] = entries + [p for p in parse_entries(list(cli_ports)) if p not in entries]


def enabled() -> bool:
    return bool(ALLOWED)


def _same(listed: str, asked: str) -> bool:
    """Port names as the system compares them: Windows COM names ignore case, others are exact."""
    if listed.upper().startswith("COM"):
        return listed.casefold() == asked.casefold()
    return listed == asked


def _allowed(name: str) -> bool:
    return any(_same(name, a) for a in ALLOWED)


# ------------------------------------------------------------ system ports --


def system_ports() -> list[dict]:
    """The serial ports the system lists now; tests replace this."""
    from serial.tools import list_ports

    return [
        {"port": p.device, "description": p.description or "", "vid": p.vid, "pid": p.pid}
        for p in list_ports.comports()
    ]


def _is_flipper(p: dict) -> bool:
    return (p.get("vid"), p.get("pid")) == FLIPPER_VID_PID


def present_readers() -> list[dict]:
    """Allowed ports that are present now (a Flipper is never a reader)."""
    if not enabled():
        return []
    return [
        {"port": p["port"], "description": p["description"]}
        for p in system_ports()
        if _allowed(p["port"]) and not _is_flipper(p)
    ]


def resolve_port(name: str) -> dict:
    """The system's entry for `name`, if it may be opened as a reader; DeviceError otherwise."""
    if not enabled():
        raise i18n.error(DeviceError, "reader_off")
    if not isinstance(name, str) or not name or not _allowed(name):
        raise i18n.error(DeviceError, "reader_not_allowed")
    for p in system_ports():
        if _same(p["port"], name):
            if _is_flipper(p):
                raise i18n.error(DeviceError, "reader_is_flipper", port=p["port"])
            if not _allowed(p["port"]):
                break
            return p
    raise i18n.error(DeviceError, "reader_not_listed", port=name)


# ------------------------------------------------------------------ serial --


def open_serial(port: str):
    """Open the port 115200 8N1; tests replace this."""
    import serial

    return serial.Serial(port, BAUD, timeout=0.1)


class SerialStream(ByteStream):
    """pyserial as an async byte stream; a lost port ends the stream and calls on_lost."""

    def __init__(self, ser, on_lost=None):
        self.ser = ser
        self.on_lost = on_lost
        self._rx: asyncio.Queue[bytes] = asyncio.Queue()
        self._closing = False
        self._task = asyncio.get_running_loop().create_task(self._reader())

    async def _reader(self):
        loop = asyncio.get_running_loop()
        while not self._closing:
            try:
                data = await loop.run_in_executor(None, lambda: self.ser.read(getattr(self.ser, "in_waiting", 0) or 1))
            except Exception as e:  # the port vanished
                if not self._closing:
                    log.warning("reader read failed: %s", e)
                    self._rx.put_nowait(b"")
                    if self.on_lost:
                        self.on_lost()
                return
            if data:
                self._rx.put_nowait(bytes(data))

    async def write(self, data: bytes) -> None:
        loop = asyncio.get_running_loop()
        try:
            await loop.run_in_executor(None, self.ser.write, data)
        except Exception as e:
            raise ReaderError(f"Could not write to the reader: {e}") from e

    async def read(self) -> bytes:
        return await self._rx.get()

    async def close(self) -> None:
        self._closing = True
        self._rx.put_nowait(b"")
        try:
            await asyncio.wait_for(self._task, 1)
        except Exception:
            pass
        try:
            self.ser.close()
        except Exception:
            pass


class ReaderLink:
    """Plays the part of FlipperRPC in server.State: connected, on_disconnect, close."""

    def __init__(self):
        self.connected = True
        self.on_disconnect = None
        self.stream: SerialStream | None = None

    def lost(self):
        if self.connected:
            self.connected = False
            if self.on_disconnect:
                self.on_disconnect()

    async def close(self):
        self.connected = False
        if self.stream:
            await self.stream.close()


class ReaderDevice:
    """Any reader of the serial protocol as the device server.py talks to."""

    def __init__(self, layer: TagLayer, name: str):
        self.layer = layer
        self.name = name
        self.status_cb = lambda s: None  # kept for the bridge, which wraps them
        self.request_cb = lambda kind: None
        self.busy = asyncio.Lock()
        self._task: asyncio.Task | None = None

    async def _run(self, coro):
        task = self._task = asyncio.ensure_future(coro)
        try:
            await asyncio.wait({task})
        except asyncio.CancelledError:
            task.cancel()
            raise
        finally:
            self._task = None
        if task.cancelled():
            raise i18n.error(DeviceError, "reader_cancelled")
        try:
            return task.result()
        except NoTagError:
            raise i18n.error(DeviceError, "no_tag") from None
        except (ReaderError, TransportError) as e:
            raise DeviceError(str(e) or e.__class__.__name__) from e

    async def read_tag(self, timeout: float = 30) -> dict:
        async with self.busy:
            t = await self._run(self.layer.read_tag(timeout))
        # a reader is not trusted to send more than a tag can hold
        if not (1 <= t.block_size <= 32 and 1 <= t.block_count <= 256) or not t.memory or len(t.memory) > MAX_MEMORY \
                or len(t.memory) != t.block_count * t.block_size or len(t.uid) != 8:
            raise i18n.error(DeviceError, "reader_bad_tag")
        return {"uid": t.uid, "block_count": t.block_count, "block_size": t.block_size, "memory": t.memory}

    async def write_tag(self, image: bytes, uid: bytes | None = None, timeout: float = 30) -> dict:
        async with self.busy:
            r = await self._run(self.layer.write_tag(image, uid, timeout))
        return {"uid": r.uid, "written": r.written, "message": r.message}

    async def cancel(self):
        if self._task and not self._task.done():
            self._task.cancel()

    async def reject(self, text: str):
        """A reader has no screen and nothing to refuse."""

    async def stop_app(self):
        """No app on a reader; the link is closed by ReaderLink.close()."""
        self.close()

    def close(self):
        if self._task and not self._task.done():
            self._task.cancel()


async def open_reader(port_name: str, on_lost=None) -> tuple[ReaderLink, ReaderDevice, str]:
    """Open an allowed reader port and run the INFO handshake.

    Returns (link, device, transport name). Raises DeviceError.
    """
    port = resolve_port(port_name)
    name = port["port"]
    loop = asyncio.get_running_loop()
    try:
        ser = await loop.run_in_executor(None, open_serial, name)
    except Exception as e:
        raise i18n.error(DeviceError, "reader_open_failed", port=name, details=f"{e.__class__.__name__}: {e}") from e
    link = ReaderLink()
    link.on_disconnect = on_lost
    link.stream = SerialStream(ser, link.lost)
    transceiver = SerialTransceiver(link.stream)
    try:
        info = await transceiver.info(HANDSHAKE_WAIT)
    except Exception as e:
        await link.close()
        raise i18n.error(DeviceError, "reader_handshake", port=name, details=str(e) or e.__class__.__name__) from e
    label = f"Reader {name} ({info})" if info else f"Reader {name}"
    return link, ReaderDevice(TagLayer(transceiver), label), label
