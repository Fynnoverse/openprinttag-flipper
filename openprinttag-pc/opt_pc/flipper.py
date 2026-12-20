"""
Flipper Zero RPC client (USB serial and Bluetooth LE) plus the OpenPrintTag
remote protocol spoken by the openprinttag.fap app in "PC mode".

Only the handful of protobuf messages that are needed are encoded by hand,
so no generated protobuf code is required.
"""

from __future__ import annotations

import asyncio
import logging
import struct
import time

from . import i18n

log = logging.getLogger("flipper")

# ---------------------------------------------------------------- protobuf --

# PB_Main field numbers (flipperzero-protobuf/flipper.proto)
F_COMMAND_ID = 1
F_COMMAND_STATUS = 2
F_HAS_NEXT = 3
F_EMPTY = 4
F_PING_REQUEST = 5
F_PING_RESPONSE = 6
F_APP_START_REQUEST = 16
F_APP_LOCK_STATUS_REQUEST = 17
F_APP_LOCK_STATUS_RESPONSE = 18
F_APP_EXIT_REQUEST = 47
F_APP_STATE_RESPONSE = 58
F_APP_GET_ERROR_REQUEST = 63
F_APP_GET_ERROR_RESPONSE = 64
F_APP_DATA_EXCHANGE = 65

STATUS_NAMES = {
    0: "OK",
    1: "ERROR",
    2: "ERROR_DECODE",
    3: "ERROR_NOT_IMPLEMENTED",
    4: "ERROR_BUSY",
    15: "ERROR_INVALID_PARAMETERS",
    16: "ERROR_APP_CANT_START",
    17: "ERROR_APP_SYSTEM_LOCKED",
    21: "ERROR_APP_NOT_RUNNING",
    22: "ERROR_APP_CMD_ERROR",
}


def _varint(v: int) -> bytes:
    out = bytearray()
    while True:
        b = v & 0x7F
        v >>= 7
        if v:
            out.append(b | 0x80)
        else:
            out.append(b)
            return bytes(out)


def _read_varint(buf: bytes, pos: int) -> tuple[int, int]:
    shift = 0
    result = 0
    while True:
        if pos >= len(buf):
            raise IndexError("truncated varint")
        b = buf[pos]
        pos += 1
        result |= (b & 0x7F) << shift
        if not b & 0x80:
            return result, pos
        shift += 7
        if shift > 63:
            raise ValueError("varint too long")


def pb_field_varint(num: int, v: int) -> bytes:
    return _varint(num << 3) + _varint(v)


def pb_field_bytes(num: int, data: bytes) -> bytes:
    return _varint((num << 3) | 2) + _varint(len(data)) + data


def pb_parse(buf: bytes) -> dict[int, list]:
    """Generic protobuf parser: {field_number: [values]} (bytes for LEN fields)."""
    fields: dict[int, list] = {}
    pos = 0
    while pos < len(buf):
        key, pos = _read_varint(buf, pos)
        num, wt = key >> 3, key & 7
        if wt == 0:
            v, pos = _read_varint(buf, pos)
        elif wt == 2:
            n, pos = _read_varint(buf, pos)
            v = buf[pos : pos + n]
            pos += n
        elif wt == 1:
            v = buf[pos : pos + 8]
            pos += 8
        elif wt == 5:
            v = buf[pos : pos + 4]
            pos += 4
        else:
            raise ValueError(f"unsupported wire type {wt}")
        fields.setdefault(num, []).append(v)
    return fields


def main_message(command_id: int, content_field: int, content: bytes) -> bytes:
    msg = pb_field_varint(F_COMMAND_ID, command_id) + pb_field_bytes(content_field, content)
    return _varint(len(msg)) + msg


# --------------------------------------------------------------- transports --


class Transport:
    name = "?"

    async def open(self): ...
    async def close(self): ...
    async def write(self, data: bytes): ...

    def set_receiver(self, cb):
        self._rx_cb = cb


class SerialTransport(Transport):
    """USB CDC serial. The CLI is switched into RPC mode with start_rpc_session."""

    def __init__(self, port: str):
        self.port = port
        self.name = f"USB {port}"
        self.ser = None
        self._reader_task = None
        self._closing = False

    @staticmethod
    def list_ports() -> list[dict]:
        from serial.tools import list_ports

        result = []
        for p in list_ports.comports():
            is_flipper = (p.vid, p.pid) == (0x0483, 0x5740) or "flipper" in (p.description or "").lower()
            result.append({"port": p.device, "description": p.description or "", "flipper": is_flipper})
        result.sort(key=lambda r: (not r["flipper"], r["port"]))
        return result

    async def open(self):
        import serial

        loop = asyncio.get_running_loop()

        def _open():
            ser = serial.Serial(self.port, 230400, timeout=0.1)
            ser.reset_input_buffer()
            ser.write(b"\r")
            time.sleep(0.3)
            ser.read(ser.in_waiting or 1)
            ser.write(b"start_rpc_session\r")
            # read the echoed command line, the rest is protobuf
            deadline = time.time() + 2
            buf = b""
            while time.time() < deadline and b"start_rpc_session\r\n" not in buf:
                buf += ser.read(ser.in_waiting or 1)
            if b"start_rpc_session\r\n" not in buf:
                ser.close()
                raise i18n.error(ConnectionError, "cli_no_answer")
            rest = buf.split(b"start_rpc_session\r\n", 1)[1]
            return ser, rest

        self.ser, rest = await loop.run_in_executor(None, _open)
        self._closing = False
        if rest:
            self._rx_cb(rest)
        self._reader_task = asyncio.create_task(self._reader())

    async def _reader(self):
        loop = asyncio.get_running_loop()
        ser = self.ser
        while not self._closing:
            try:
                data = await loop.run_in_executor(None, lambda: ser.read(ser.in_waiting or 1))
            except Exception as e:  # port vanished
                log.warning("serial read failed: %s", e)
                self._rx_cb(None)
                return
            if data:
                self._rx_cb(data)

    async def write(self, data: bytes):
        loop = asyncio.get_running_loop()
        await loop.run_in_executor(None, self.ser.write, data)

    async def close(self):
        self._closing = True
        if self._reader_task:
            try:
                await asyncio.wait_for(self._reader_task, 1)
            except Exception:
                pass
        if self.ser:
            self.ser.close()
            self.ser = None


# Flipper BLE serial service (targets/f7/ble_glue/services/serial_service_uuid.inc)
BLE_SERIAL_SERVICE = "8fe5b3d5-2e7f-4a98-2a48-7acc60fe0000"
BLE_CHAR_TX = "19ed82ae-ed21-4c9d-4145-228e61fe0000"  # Flipper -> PC (indicate)
BLE_CHAR_RX = "19ed82ae-ed21-4c9d-4145-228e62fe0000"  # PC -> Flipper (write)
BLE_CHAR_FLOW = "19ed82ae-ed21-4c9d-4145-228e63fe0000"  # free RX buffer, uint32 BE
BLE_CHAR_STATUS = "19ed82ae-ed21-4c9d-4145-228e64fe0000"  # RPC session status


BLE_ATTEMPTS = 3  # connect tries before the pairing hint is shown


class BleTransport(Transport):
    """Bluetooth LE serial profile. The RPC session opens automatically on connect."""

    def __init__(self, address: str):
        self.address = address
        self.name = f"Bluetooth {address}"
        self.client = None
        self._free = 0
        self._free_event = asyncio.Event()

    @staticmethod
    async def scan(timeout: float = 5.0) -> list[dict]:
        from bleak import BleakScanner

        found = await BleakScanner.discover(timeout=timeout, return_adv=True)
        result = []
        for dev, adv in found.values():
            name = adv.local_name or dev.name or ""
            uuids = [u.lower() for u in (adv.service_uuids or [])]
            is_flipper = name.lower().startswith("flipper") or BLE_SERIAL_SERVICE in uuids or any(
                len(u) == 36 and u.startswith("0000308") and u.endswith("-0000-1000-8000-00805f9b34fb") for u in uuids
            )
            if not name and not is_flipper:
                continue
            result.append({"address": dev.address, "name": name or dev.address, "rssi": adv.rssi, "flipper": is_flipper})
        result.sort(key=lambda r: (not r["flipper"], -(r["rssi"] or -999)))
        return result

    async def open(self):
        from bleak import BleakClient

        # No client.pair() here: the Flipper pairs with "passkey entry" (it shows a
        # PIN the PC must type in), which bleak's Windows backend cannot answer, so
        # the Flipper shows the PIN for a moment and drops the link. Pairing is done
        # once in the operating system (Windows: Settings > Bluetooth > Add device;
        # Linux: bluetoothctl pair), after which the bonded link is reused here.
        # The first attempt often times out on Windows although the Flipper is in reach: the
        # operating system has not seen it advertise lately. So the device is looked up first
        # (the lookup wakes the radio up) and a failed attempt is repeated before giving up.
        from bleak import BleakScanner

        last: Exception | None = None
        for attempt in range(BLE_ATTEMPTS):
            try:
                device = await BleakScanner.find_device_by_address(self.address, timeout=5)
                self.client = BleakClient(device or self.address, disconnected_callback=lambda _c: self._rx_cb(None))
                await self.client.connect(timeout=12)
                await self._setup()
                return
            except Exception as e:
                last = e
                log.info("Bluetooth connect attempt %d failed: %r", attempt + 1, e)
                await self.close()
                await asyncio.sleep(1)
        assert last is not None
        raise i18n.error(
            ConnectionError, "ble_pair_hint", details=f"{last.__class__.__name__}: {last}".rstrip(": ")
        ) from last

    async def _setup(self):
        def on_flow(_c, data: bytearray):
            self._free = struct.unpack(">I", bytes(data[:4]))[0]
            self._free_event.set()

        def on_tx(_c, data: bytearray):
            self._rx_cb(bytes(data))

        flow = await self.client.read_gatt_char(BLE_CHAR_FLOW)
        self._free = struct.unpack(">I", bytes(flow[:4]))[0]
        await self.client.start_notify(BLE_CHAR_FLOW, on_flow)
        await self.client.start_notify(BLE_CHAR_TX, on_tx)

    async def write(self, data: bytes):
        mtu = max(20, min(240, (self.client.mtu_size or 23) - 3))
        pos = 0
        while pos < len(data):
            while self._free <= 0:
                self._free_event.clear()
                await asyncio.wait_for(self._free_event.wait(), 10)
            n = min(mtu, self._free, len(data) - pos)
            await self.client.write_gatt_char(BLE_CHAR_RX, data[pos : pos + n], response=True)
            self._free -= n
            pos += n

    async def close(self):
        if self.client:
            try:
                await self.client.disconnect()
            except Exception:
                pass
            self.client = None


# ---------------------------------------------------------------- RPC layer --


class RpcError(Exception):
    pass


class FlipperRPC:
    def __init__(self, transport: Transport):
        self.t = transport
        self._buf = b""
        self._next_id = 1
        self._pending: dict[int, asyncio.Future] = {}
        self.exchange_queue: asyncio.Queue[bytes] = asyncio.Queue()
        self.app_state_queue: asyncio.Queue[int] = asyncio.Queue()
        self.connected = False
        self.on_disconnect = None
        transport.set_receiver(self._on_bytes)

    async def open(self):
        await self.t.open()
        self.connected = True

    async def close(self):
        self.connected = False
        await self.t.close()

    def _on_bytes(self, data: bytes | None):
        if data is None:
            self.connected = False
            for f in self._pending.values():
                if not f.done():
                    f.set_exception(i18n.error(ConnectionError, "flipper_disconnected"))
            self._pending.clear()
            if self.on_disconnect:
                self.on_disconnect()
            return
        self._buf += data
        while True:
            try:
                length, pos = _read_varint(self._buf, 0)
            except IndexError:
                return
            if len(self._buf) < pos + length:
                return
            msg = self._buf[pos : pos + length]
            self._buf = self._buf[pos + length :]
            try:
                self._dispatch(pb_parse(msg))
            except Exception as e:
                log.warning("bad RPC message: %s", e)

    def _dispatch(self, f: dict[int, list]):
        cid = f.get(F_COMMAND_ID, [0])[0]
        if F_APP_DATA_EXCHANGE in f and cid == 0:
            inner = pb_parse(f[F_APP_DATA_EXCHANGE][0])
            self.exchange_queue.put_nowait(bytes(inner.get(1, [b""])[0]))
            return
        if F_APP_STATE_RESPONSE in f:
            inner = pb_parse(f[F_APP_STATE_RESPONSE][0])
            self.app_state_queue.put_nowait(inner.get(1, [0])[0])
            if cid == 0:
                return
        fut = self._pending.get(cid)
        if fut and not fut.done():
            if f.get(F_HAS_NEXT, [0])[0]:
                return  # multi part answers are not used here
            fut.set_result(f)
            del self._pending[cid]

    async def request(self, field: int, content: bytes = b"", timeout: float = 10.0) -> dict:
        if not self.connected:
            raise i18n.error(ConnectionError, "not_connected")
        cid = self._next_id
        self._next_id = self._next_id % 0xFFFFFF + 1
        fut = asyncio.get_running_loop().create_future()
        self._pending[cid] = fut
        await self.t.write(main_message(cid, field, content))
        try:
            f = await asyncio.wait_for(fut, timeout)
        finally:
            self._pending.pop(cid, None)
        status = f.get(F_COMMAND_STATUS, [0])[0]
        if status != 0:
            raise RpcError(STATUS_NAMES.get(status, f"status {status}"))
        return f

    async def ping(self):
        await self.request(F_PING_REQUEST, pb_field_bytes(1, b"opt"))

    async def app_start(self, name: str, args: str):
        await self.request(F_APP_START_REQUEST, pb_field_bytes(1, name.encode()) + pb_field_bytes(2, args.encode()))

    async def app_exit(self):
        await self.request(F_APP_EXIT_REQUEST, b"")

    async def app_locked(self) -> bool:
        f = await self.request(F_APP_LOCK_STATUS_REQUEST)
        inner = pb_parse(f.get(F_APP_LOCK_STATUS_RESPONSE, [b""])[0])
        return bool(inner.get(1, [0])[0])

    async def data_exchange(self, data: bytes):
        await self.request(F_APP_DATA_EXCHANGE, pb_field_bytes(1, data))


# --------------------------------------------------- OpenPrintTag protocol --

CMD_READ, CMD_WRITE, CMD_CANCEL, CMD_PING, CMD_REJECT = 0x01, 0x02, 0x03, 0x04, 0x05
RSP_READ_OK, RSP_WRITE_OK, RSP_PONG, RSP_STATUS, RSP_ERROR = 0x81, 0x82, 0x84, 0x90, 0xE0
# requests made on the Flipper itself (protocol version 2)
REQ_READ, REQ_WRITE = 0x85, 0x86

DEFAULT_APP_PATH = "/ext/apps/NFC/openprinttag.fap"


class DeviceError(Exception):
    pass


class OptDevice:
    """The openprinttag.fap app running in PC mode."""

    def __init__(self, rpc: FlipperRPC, status_cb=None, request_cb=None):
        self.rpc = rpc
        self.status_cb = status_cb or (lambda s: None)
        # called with "read" / "write" when the user picked it on the Flipper
        self.request_cb = request_cb or (lambda kind: None)
        self.busy = asyncio.Lock()
        self._inbox: asyncio.Queue[bytes] = asyncio.Queue()
        self._pump_task = asyncio.get_running_loop().create_task(self._pump())

    async def _pump(self):
        """Sole reader of the Flipper's messages: requests made on the Flipper go
        to request_cb, everything else to the operation that waits for it."""
        while True:
            msg = await self.rpc.exchange_queue.get()
            if msg and msg[0] in (REQ_READ, REQ_WRITE):
                try:
                    self.request_cb("read" if msg[0] == REQ_READ else "write")
                except Exception:
                    log.exception("request from the Flipper failed")
            else:
                self._inbox.put_nowait(msg)

    async def reject(self, text: str):
        """Tell the Flipper that its request is refused; the text is shown there."""
        try:
            await self.rpc.data_exchange(bytes([CMD_REJECT]) + text.encode()[:60])
        except Exception:
            pass

    async def start_app(self, app_path: str = DEFAULT_APP_PATH):
        while not self._inbox.empty():
            self._inbox.get_nowait()
        try:
            try:
                await self.rpc.app_start(app_path, "RPC")
            except RpcError as e:
                if "APP_SYSTEM_LOCKED" not in str(e):
                    raise
                # Usually our own app, left open when the PC side quit without
                # closing it: ask it to exit and try once more.
                try:
                    await self.rpc.app_exit()
                except Exception:
                    pass
                await asyncio.sleep(1.5)
                await self.rpc.app_start(app_path, "RPC")
        except RpcError as e:
            if "LOCKED" in str(e):
                raise i18n.error(DeviceError, "app_locked")
            if "INVALID_PARAMETERS" in str(e):
                raise i18n.error(DeviceError, "app_not_found", path=app_path)
            raise i18n.error(DeviceError, "app_cant_start", error=str(e))
        try:
            state = await asyncio.wait_for(self.rpc.app_state_queue.get(), 5)
        except asyncio.TimeoutError:
            raise i18n.error(DeviceError, "app_no_pc_mode")
        if state != 1:
            raise i18n.error(DeviceError, "app_closed")
        await self.rpc.data_exchange(bytes([CMD_PING]))
        rsp = await self._wait({RSP_PONG}, 5)
        return rsp[1] if len(rsp) > 1 else 0

    def close(self):
        self._pump_task.cancel()

    async def stop_app(self):
        self.close()
        try:
            await self.rpc.app_exit()
        except Exception:
            pass

    async def _wait(self, wanted: set[int], timeout: float) -> bytes:
        deadline = asyncio.get_running_loop().time() + timeout
        while True:
            left = deadline - asyncio.get_running_loop().time()
            if left <= 0:
                raise asyncio.TimeoutError()
            msg = await asyncio.wait_for(self._inbox.get(), left)
            if not msg:
                continue
            if msg[0] == RSP_STATUS:
                self.status_cb(msg[1:].decode(errors="replace"))
                continue
            if msg[0] == RSP_ERROR:
                raise DeviceError(msg[1:].decode(errors="replace"))
            if msg[0] in wanted:
                return msg

    async def read_tag(self, timeout: float = 30) -> dict:
        async with self.busy:
            await self.rpc.data_exchange(bytes([CMD_READ]))
            try:
                msg = await self._wait({RSP_READ_OK}, timeout)
            except asyncio.TimeoutError:
                await self.cancel()
                raise i18n.error(DeviceError, "no_tag")
            p = msg[1:]
            uid = p[0:8]
            block_count = p[8] | (p[9] << 8)
            block_size = p[10]
            return {"uid": uid, "block_count": block_count, "block_size": block_size, "memory": bytes(p[11:])}

    async def write_tag(self, image: bytes, uid: bytes | None = None, timeout: float = 30) -> dict:
        async with self.busy:
            flags = 1 if uid else 0
            payload = bytes([CMD_WRITE, flags]) + (uid or bytes(8)) + image
            await self.rpc.data_exchange(payload)
            try:
                msg = await self._wait({RSP_WRITE_OK}, timeout)
            except asyncio.TimeoutError:
                await self.cancel()
                raise i18n.error(DeviceError, "no_tag")
            p = msg[1:]
            return {"uid": p[0:8], "written": p[8] | (p[9] << 8), "message": p[10:].decode(errors="replace")}

    async def cancel(self):
        try:
            await self.rpc.data_exchange(bytes([CMD_CANCEL]))
        except Exception:
            pass
