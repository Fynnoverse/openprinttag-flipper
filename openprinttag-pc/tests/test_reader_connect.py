"""Connecting readers other than a Flipper through the API (off by default, allow list). No hardware needed."""

import asyncio
import sys
import threading
from pathlib import Path

import pytest
from aiohttp.test_utils import TestClient, TestServer

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
sys.path.insert(0, str(ROOT / "tests"))

from opt_pc import reader_device, server  # noqa: E402
from opt_pc.readers import FrameDecoder, encode_frame  # noqa: E402
from opt_pc.readers import serialproto as sp  # noqa: E402
from opt_pc.readers import LinkError, NoResponse  # noqa: E402
from test_readers import VECTORS, FakeTag  # noqa: E402


class FakeSerial:
    """A pyserial port with a reader of READER-PROTOCOL.md behind it (a FakeTag at frame level)."""

    def __init__(self, loop, fake, name="Loopback", mute=False):
        self.loop, self.fake, self.name, self.mute = loop, fake, name, mute
        self.dec = FrameDecoder()
        self.out = bytearray()
        self.cv = threading.Condition()
        self.closed = False
        self.broken = False

    @property
    def in_waiting(self):
        return len(self.out)

    def _push(self, raw):
        with self.cv:
            self.out += raw
            self.cv.notify_all()

    def read(self, n=1):
        with self.cv:
            if not self.out and not self.broken and not self.closed:
                self.cv.wait(0.05)
            if self.broken:
                raise OSError("device removed")
            data, self.out = bytes(self.out[:n]), self.out[n:]
            return data

    def write(self, raw):
        if self.mute:
            return len(raw)
        for t, p in self.dec.feed(raw):
            if t == sp.T_INFO:
                self._push(encode_frame(sp.T_INFO_RSP, bytes([0, 0, 0]) + self.name.encode()))
            elif t == sp.T_TRANSCEIVE:
                timeout = int.from_bytes(p[:2], "little") / 1000
                fut = asyncio.run_coroutine_threadsafe(self.fake.transceive(p[2:], timeout), self.loop)
                try:
                    rsp = bytes([sp.ST_OK]) + fut.result(5)
                except NoResponse:
                    rsp = bytes([sp.ST_NO_RESPONSE])
                except LinkError:
                    rsp = bytes([sp.ST_LINK])
                self._push(encode_frame(sp.T_TRANSCEIVE_RSP, rsp))
        return len(raw)

    def close(self):
        self.closed = True
        with self.cv:
            self.cv.notify_all()


@pytest.fixture
def reader(monkeypatch):
    """Patches the allow list, the system's port list and the serial port; collects what was opened."""
    state = {"opened": [], "serial": None, "ports": [], "mute": False, "fake": None}
    monkeypatch.setattr(reader_device, "ALLOWED", [])
    monkeypatch.setattr(reader_device, "system_ports", lambda: state["ports"])
    monkeypatch.setattr(reader_device, "HANDSHAKE_WAIT", 0.3)

    def opener(port):
        state["opened"].append(port)
        state["serial"] = FakeSerial(state["loop"], state["fake"], mute=state["mute"])
        return state["serial"]

    monkeypatch.setattr(reader_device, "open_serial", opener)
    state["fake"] = FakeTag(VECTORS["tags"]["slix2"])
    return state


def with_client(fn):
    async def run():
        client = TestClient(TestServer(server.make_app()))
        await client.start_server()
        try:
            return await fn(client)
        finally:
            await client.post("/api/disconnect", json={})
            await client.close()

    return asyncio.run(run())


def port(device, vid=None, pid=None, desc="USB serial"):
    return {"port": device, "description": desc, "vid": vid, "pid": pid}


async def connect(client, name):
    r = await client.post("/api/connect", json={"type": "reader", "port": name})
    return await r.json()


def test_off_by_default(reader):
    reader["ports"] = [port("COM7")]

    async def go(client):
        reader["loop"] = asyncio.get_running_loop()
        st = await (await client.get("/api/status")).json()
        ports = await (await client.get("/api/ports")).json()
        res = await connect(client, "COM7")
        return st, ports, res

    st, ports, res = with_client(go)
    assert st["readers_enabled"] is False
    assert ports["readers"] == []
    assert res["ok"] is False and "off" in res["error"].lower()
    assert reader["opened"] == []


def test_entries_are_validated():
    assert reader_device.parse_entries(["COM7, /dev/ttyUSB0  COM8", ""], split=True) == ["COM7", "/dev/ttyUSB0", "COM8"]
    assert reader_device.parse_entries(["a" * 65, "bad\x00name", "  ", "ok"]) == ["ok"]
    reader_device.configure(["COM9"], env="COM7 COM8")
    try:
        assert reader_device.ALLOWED == ["COM7", "COM8", "COM9"]
    finally:
        reader_device.ALLOWED[:] = []


def test_ports_and_status_fields(reader):
    reader["ports"] = [port("COM7", desc="Reader"), port("COM8"), port("COM3", 0x0483, 0x5740, "Flipper")]
    reader_device.ALLOWED[:] = ["COM7", "COM3", "COM99"]

    async def go(client):
        st = await (await client.get("/api/status")).json()
        ports = await (await client.get("/api/ports")).json()
        return st, ports

    st, ports = with_client(go)
    assert st["readers_enabled"] is True
    assert ports["readers"] == [{"port": "COM7", "description": "Reader"}]  # not COM8 (not allowed), not the Flipper, not COM99 (absent)
    assert "ports" in ports


def test_refusals(reader):
    reader["ports"] = [port("COM7"), port("COM3", 0x0483, 0x5740, "Flipper"), port("COM8")]
    reader_device.ALLOWED[:] = ["COM7", "COM3", "COM5"]

    async def go(client):
        reader["loop"] = asyncio.get_running_loop()
        return {n: await connect(client, n) for n in ("COM8", "COM5", "COM3", "", "../COM7")}

    res = with_client(go)
    assert "not on the list" in res["COM8"]["error"]  # present, not allowed
    assert "not present" in res["COM5"]["error"]  # allowed, not listed
    assert "Flipper" in res["COM3"]["error"]  # allowed, but a Flipper
    assert not res[""]["ok"] and not res["../COM7"]["ok"]
    assert reader["opened"] == []  # nothing was opened


def test_windows_port_names_ignore_case_others_do_not(reader):
    reader["ports"] = [port("COM7"), port("/dev/ttyUSB0")]
    reader_device.ALLOWED[:] = ["com7", "/dev/ttyusb0"]

    async def go(client):
        reader["loop"] = asyncio.get_running_loop()
        a = await connect(client, "Com7")
        b = await connect(client, "/dev/ttyUSB0")
        return a, b

    a, b = with_client(go)
    assert a["ok"] is True and reader["opened"] == ["COM7"]  # the name the system lists, not the caller's
    assert b["ok"] is False and reader["opened"] == ["COM7"]


def test_handshake_failure_closes_the_port(reader):
    reader["ports"] = [port("COM7")]
    reader_device.ALLOWED[:] = ["COM7"]
    reader["mute"] = True

    async def go(client):
        reader["loop"] = asyncio.get_running_loop()
        res = await connect(client, "COM7")
        st = await (await client.get("/api/status")).json()
        return res, st

    res, st = with_client(go)
    assert res["ok"] is False and "INFO" in res["error"]
    assert reader["serial"].closed is True
    assert st["connected"] is False


def test_read_and_write_through_the_api(reader):
    reader["ports"] = [port("COM7")]
    reader_device.ALLOWED[:] = ["COM7"]
    fake = reader["fake"]
    uid = fake.uid.hex(" ").upper()

    async def go(client):
        reader["loop"] = asyncio.get_running_loop()
        res = await connect(client, "COM7")
        st = await (await client.get("/api/status")).json()
        rd = await (await client.post("/api/read", json={})).json()
        body = {"main": {"material_class": "FFF", "material_type": "PLA", "brand_name": "Test"}, "aux": {}, "same_tag_only": True}
        wr = await (await client.post("/api/write", json=body)).json()
        await client.post("/api/reject", json={"text": "x"})
        await client.post("/api/cancel", json={})
        return res, st, rd, wr

    res, st, rd, wr = with_client(go)
    assert res["ok"] and res["transport"] == "Reader COM7 (Loopback)" and res["app_version"] is None
    assert st["connected"] is True and st["transport"] == "Reader COM7 (Loopback)"
    assert rd["ok"] and rd["tag"]["uid"] == uid and rd["tag"]["block_count"] == 80 and rd["tag"]["block_size"] == 4
    assert wr["ok"], wr
    assert wr["written"] > 0 and "written" in wr["message"]
    assert bytes(fake.mem[79 * 4 :]) == bytes([316 % 256 + i for i in range(4)])  # the counter block is untouched
    assert b"Test" in bytes(fake.mem)  # the brand name was written


def test_no_tag_is_an_error(reader):
    reader["ports"] = [port("COM7")]
    reader_device.ALLOWED[:] = ["COM7"]
    reader["fake"] = FakeTag(None)

    async def go(client):
        reader["loop"] = asyncio.get_running_loop()
        await connect(client, "COM7")
        orig = reader_device.ReaderDevice.read_tag

        async def quick(self, timeout=30):
            return await orig(self, 0.3)

        reader_device.ReaderDevice.read_tag = quick
        try:
            return await (await client.post("/api/read", json={})).json()
        finally:
            reader_device.ReaderDevice.read_tag = orig

    rd = with_client(go)
    assert rd["ok"] is False and "no tag" in rd["error"].lower()


def test_a_lost_link_disconnects(reader):
    reader["ports"] = [port("COM7")]
    reader_device.ALLOWED[:] = ["COM7"]

    async def go(client):
        reader["loop"] = asyncio.get_running_loop()
        assert (await connect(client, "COM7"))["ok"]
        reader["serial"].broken = True
        for _ in range(40):
            await asyncio.sleep(0.05)
            st = await (await client.get("/api/status")).json()
            if not st["connected"]:
                return st
        return st

    st = with_client(go)
    assert st["connected"] is False
    assert "lost" in st["device_status"].lower()


def test_a_reader_is_not_trusted_with_the_size_of_a_tag(reader):
    reader["ports"] = [port("COM7")]
    reader_device.ALLOWED[:] = ["COM7"]

    async def go(client):
        reader["loop"] = asyncio.get_running_loop()
        await connect(client, "COM7")
        dev = server.S.device

        class Huge:
            uid, block_count, block_size, memory = bytes([0xE0]) + bytes(7), 256, 32, bytes(256 * 32)

        async def huge(timeout):
            return Huge()

        dev.layer.read_tag = huge
        return await (await client.post("/api/read", json={})).json()

    rd = with_client(go)
    assert rd["ok"] is False and "larger than a tag" in rd["error"]
