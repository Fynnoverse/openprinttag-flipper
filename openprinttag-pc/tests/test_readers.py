"""Offline tests of the reader layers: replays docs/multi-reader/test-vectors/vectors.json (python -m pytest tests)"""

import asyncio
import json
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))

from opt_pc.readers import (  # noqa: E402
    ByteStream,
    FrameDecoder,
    LinkError,
    NoResponse,
    NoTagError,
    ReaderError,
    SerialTransceiver,
    TagError,
    TagLayer,
    Transceiver,
    crc16,
    encode_frame,
    frames,
)
from opt_pc.readers import serialproto as sp  # noqa: E402

VECTORS = json.loads((ROOT.parent / "docs" / "multi-reader" / "test-vectors" / "vectors.json").read_text(encoding="utf-8"))


def hx(s: str) -> bytes:
    return bytes.fromhex(s.replace(" ", ""))


def data(spec) -> bytes:
    if "hex" in spec:
        return hx(spec["hex"])
    if "repeat" in spec:
        return hx(spec["repeat"]) * spec["times"]
    if "seq" in spec:
        return bytes(i % 256 for i in range(spec["seq"]))
    return b"".join(data(s) for s in spec["segments"])


# ------------------------------------------------------------- fake tag --


class FakeTag(Transceiver):
    """An ISO 15693 tag at frame level with the faults of TAG-LAYER.md."""

    def __init__(self, tag, faults=None, write_delay=0.0):
        self.tag = tag
        self.faults = faults or {}
        self.write_delay = write_delay
        self.write_attempts = []
        self.counters = {}
        if tag:
            self.uid = hx(tag["uid"])
            self.bs = tag["block_size"]
            self.bc = tag["block_count"]
            self.mem = bytearray(data(tag["memory"]))
            self.ic = tag.get("ic_ref", -1)

    def _fail_times(self, key, block):
        f = self.faults.get(key)
        if f and f["block"] == block:
            n = self.counters.get(key, 0)
            if n < f["times"]:
                self.counters[key] = n + 1
                return True
        return False

    async def transceive(self, frame, timeout):
        if not self.tag:
            raise NoResponse("no tag")
        cmd = frame[1]
        if frame[0] == 0x26:
            assert frame == bytes([0x26, 0x01, 0x00])
            return bytes([0, 0]) + self.uid[::-1]
        assert frame[0] == 0x22, "commands after the inventory are addressed"
        assert frame[2:10] == self.uid[::-1], "UID must be LSB first in the frame"
        if cmd == 0x2B:
            ic = [] if self.ic < 0 else [self.ic]
            info = 0x07 | (0x08 if ic else 0)
            return bytes([0, info]) + self.uid[::-1] + bytes([0, 0, self.bc - 1, self.bs - 1] + ic)
        if cmd == 0x2C:
            first, cnt = frame[10], frame[11] + 1
            lk = set(self.faults.get("locked", []))
            return bytes([0]) + bytes(1 if first + i in lk else 0 for i in range(cnt))
        blk = frame[10]
        if cmd == 0x20:
            if self._fail_times("read_transport_errors", blk):
                raise LinkError("crc")
            f = self.faults.get("read_tag_error")
            if f and f["block"] == blk:
                return bytes([1, f["code"]])
            return bytes([0]) + bytes(self.mem[blk * self.bs : (blk + 1) * self.bs])
        if cmd == 0x21:
            self.write_attempts.append(blk)
            if self.write_delay:
                await asyncio.sleep(self.write_delay)
            if self._fail_times("write_transport_errors", blk):
                raise NoResponse("silent")
            f = self.faults.get("write_tag_error")
            if f and f["block"] == blk:
                return bytes([1, f["code"]])
            if blk in self.faults.get("locked", []):
                return bytes([1, 0x12])
            d = bytes(frame[11:])
            if self.faults.get("corrupt_write") == blk:
                d = bytes(b ^ 0xFF for b in d)
            self.mem[blk * self.bs : (blk + 1) * self.bs] = d
            return bytes([0])
        return bytes([1, 0x01])


# ------------------------------------------------------ serial loopback --


class LoopbackReader(ByteStream):
    """A reader of READER-PROTOCOL.md wrapped around a FakeTag; answers in small chunks, after a bad frame."""

    def __init__(self, fake, name="Loopback"):
        self.fake = fake
        self.name = name
        self.dec = FrameDecoder()
        self.rx = asyncio.Queue()
        self.noise = True

    def _send(self, raw):
        for i in range(0, len(raw), 3):
            self.rx.put_nowait(raw[i : i + 3])

    async def write(self, raw):
        for t, p in self.dec.feed(raw):
            if t == sp.T_INFO:
                self._send(encode_frame(sp.T_INFO_RSP, bytes([0, 0, 0]) + self.name.encode()))
            elif t == sp.T_TRANSCEIVE:
                timeout = int.from_bytes(p[:2], "little") / 1000
                try:
                    rsp = bytes([sp.ST_OK]) + await self.fake.transceive(p[2:], timeout)
                except NoResponse:
                    rsp = bytes([sp.ST_NO_RESPONSE])
                except LinkError:
                    rsp = bytes([sp.ST_LINK])
                out = encode_frame(sp.T_TRANSCEIVE_RSP, rsp)
                if self.noise:  # garbage and a frame with a bad CRC in front of the answer
                    bad = bytearray(encode_frame(sp.T_TRANSCEIVE_RSP, b"\x00\x99"))
                    bad[-1] ^= 0xFF
                    out = b"\x00\xa5\xff" + bytes(bad) + out
                self._send(out)
            else:
                self._send(encode_frame(sp.T_ERROR, bytes([1]) + b"bad request"))

    async def read(self):
        return await self.rx.get()


def run(coro):
    return asyncio.run(coro)


async def make_layer(case, serial):
    fake = FakeTag(None if case["tag"] is None else VECTORS["tags"][case["tag"]], case.get("faults"))
    t = fake
    if serial:
        t = SerialTransceiver(LoopbackReader(fake))
        assert await t.info() == "Loopback"
    return fake, TagLayer(t, poll_interval=0.01)


# ------------------------------------------------------------------ frames --

F = VECTORS["frames"]
UID = hx(F["uid"])


def test_frame_builders():
    assert frames.inventory() == hx(F["inventory"])
    assert frames.read_block(UID, 5) == hx(F["read_block_5"])
    assert frames.write_block(UID, 3, hx("AABBCCDD")) == hx(F["write_block_3"])
    assert frames.system_info(UID) == hx(F["system_info"])
    assert frames.security_status(UID, 0, 8) == hx(F["security_status_0_8"])


@pytest.mark.parametrize("case", F["responses"], ids=lambda c: c["name"])
def test_frame_responses(case):
    raw, exp = hx(case["bytes"]), case["expect"]
    if "tag_error" in exp:
        with pytest.raises(TagError) as e:
            frames.check_response(raw)
        assert e.value.code == exp["tag_error"]
    elif "locked" in exp:
        assert frames.parse_security_status(raw, 8) == exp["locked"]
    elif "block_count" in exp:
        i = frames.parse_system_info(raw)
        assert (i.uid, i.block_count, i.block_size, i.ic_ref) == (hx(exp["uid"]), exp["block_count"], exp["block_size"], exp["ic_ref"])
    else:
        assert frames.parse_inventory(raw) == hx(exp["uid"])


def test_uid_must_start_with_e0():
    with pytest.raises(ReaderError, match="Not an ISO 15693"):
        frames.parse_inventory(bytes([0, 0]) + bytes([0xE0, 4, 1, 8, 0x66, 0x2F, 0x6F, 0xBC]))  # not reversed


# ------------------------------------------------------------- read/write --


def check_error(exp, err):
    assert err is not None, "expected an error"
    text = str(err).lower()
    assert exp["error"].lower() in text
    if "error_also" in exp:
        assert exp["error_also"].lower() in text


@pytest.mark.parametrize("serial", [False, True], ids=["direct", "serial"])
@pytest.mark.parametrize("case", VECTORS["read"], ids=lambda c: c["name"])
def test_read(case, serial):
    exp = case["expect"]

    async def go():
        _, layer = await make_layer(case, serial)
        try:
            return await layer.read_tag(timeout=0.3), None
        except ReaderError as e:
            return None, e

    tag, err = run(go())
    if "error" in exp:
        check_error(exp, err)
        if exp["error"] == "no tag":
            assert isinstance(err, NoTagError)
        return
    assert err is None, err
    assert (tag.uid, tag.block_count, tag.block_size, tag.memory) == (hx(exp["uid"]), exp["block_count"], exp["block_size"], data(exp["memory"]))


@pytest.mark.parametrize("serial", [False, True], ids=["direct", "serial"])
@pytest.mark.parametrize("case", VECTORS["write"], ids=lambda c: c["name"])
def test_write(case, serial):
    exp = case["expect"]

    async def go():
        fake, layer = await make_layer(case, serial)
        uid_check = hx(case["uid_check"]) if case.get("uid_check") else None
        try:
            return fake, await layer.write_tag(data(case["image"]), uid_check, timeout=0.3), None
        except ReaderError as e:
            return fake, None, e

    fake, res, err = run(go())
    if exp["ok"]:
        assert err is None, err
        assert res.written == exp["written"]
        if "message" in exp:
            assert res.message == exp["message"]
    else:
        check_error(exp, err)
    attempts = exp.get("write_attempts")
    if isinstance(attempts, dict):
        attempts = list(range(attempts["range"][0], attempts["range"][1] + 1))
    if attempts is not None:
        assert fake.write_attempts == attempts
    if "final" in exp:
        assert bytes(fake.mem) == data(exp["final"])


def test_security_status_failure_means_unlocked():
    tag = VECTORS["tags"]["small"]

    class NoStatus(FakeTag):
        async def transceive(self, frame, timeout):
            if len(frame) > 1 and frame[1] == 0x2C:
                raise LinkError("x")  # fails all 3 tries
            return await super().transceive(frame, timeout)

    fake = NoStatus(tag, {"locked": [2]})
    img = bytearray(data(tag["memory"]))
    img[8:12] = b"\xFF\xFF\xFF\xFF"
    with pytest.raises(ReaderError, match=r"Write block 2 failed"):  # the tag itself refuses, not the layer
        run(TagLayer(fake, 0.01).write_tag(bytes(img), None, 0.3))
    assert fake.write_attempts == [2]


def test_cancel_waits_for_the_block():
    tag = VECTORS["tags"]["small"]
    fake = FakeTag(tag, write_delay=0.05)
    img = bytearray(data(tag["memory"]))
    img[4:8] = b"\xAA\xBB\xCC\xDD"
    img[8:12] = b"\xFF\xFF\xFF\xFF"

    async def go():
        task = asyncio.ensure_future(TagLayer(fake, 0.01).write_tag(bytes(img), None, 1.0))
        while not fake.write_attempts:
            await asyncio.sleep(0.005)
        task.cancel()
        with pytest.raises(asyncio.CancelledError):
            await task

    run(go())
    assert fake.write_attempts == [1]  # the block in flight finished, block 2 was not started
    assert bytes(fake.mem[4:8]) == b"\xAA\xBB\xCC\xDD" and bytes(fake.mem[8:12]) == data({"seq": 32})[8:12]


# ------------------------------------------------------------------ serial --

S = VECTORS["serial"]


def test_crc_check_value():
    assert crc16(b"123456789") == int(S["crc_check"], 16) == 0x29B1


@pytest.mark.parametrize("case", S["frames"], ids=lambda c: c["name"])
def test_serial_frames(case):
    raw, payload = hx(case["frame"]), hx(case["payload"])
    assert encode_frame(case["type"], payload) == raw
    assert FrameDecoder().feed(raw) == [(case["type"], payload)]
    d = FrameDecoder()  # byte by byte
    got = []
    for b in raw:
        got += d.feed(bytes([b]))
    assert got == [(case["type"], payload)]


def test_serial_resync():
    good = hx(S["frames"][1]["frame"])
    bad_crc = bytearray(hx(S["frames"][0]["frame"]))
    bad_crc[-1] ^= 1
    bad_len = bytes([0xA5, 0xFF, 0xFF])  # impossible length
    stream = b"\x01\x02" + bytes(bad_crc) + bad_len + b"\xa5" + good + good
    out = FrameDecoder().feed(stream)
    assert out == [(S["frames"][1]["type"], hx(S["frames"][1]["payload"]))] * 2


def test_serial_statuses_and_errors():
    class Canned(ByteStream):
        def __init__(self, replies):
            self.replies = list(replies)
            self.q = asyncio.Queue()

        async def write(self, raw):
            if self.replies:
                self.q.put_nowait(self.replies.pop(0))

        async def read(self):
            return await self.q.get()

    def rsp(status, extra=b""):
        return encode_frame(sp.T_TRANSCEIVE_RSP, bytes([status]) + extra)

    async def go(reply):
        return await SerialTransceiver(Canned([reply])).transceive(b"\x26\x01\x00", 0.05)

    assert run(go(rsp(0, b"\x00\x01"))) == b"\x00\x01"
    with pytest.raises(NoResponse):
        run(go(rsp(1)))
    for st in (2, 3):
        with pytest.raises(LinkError):
            run(go(rsp(st)))
    with pytest.raises(ReaderError):
        run(go(rsp(4)))
    with pytest.raises(ReaderError, match="bad"):
        run(go(encode_frame(sp.T_ERROR, bytes([1]) + b"bad")))
    with pytest.raises(LinkError):  # a reader that stays silent
        run(SerialTransceiver(Canned([])).transceive(b"\x26\x01\x00", 0.05))


def test_serial_info_rejects_unknown_protocol():
    class V9(ByteStream):
        def __init__(self):
            self.q = asyncio.Queue()

        async def write(self, raw):
            self.q.put_nowait(encode_frame(sp.T_INFO_RSP, bytes([9, 0, 0]) + b"x"))

        async def read(self):
            return await self.q.get()

    with pytest.raises(ReaderError, match="version 9"):
        run(SerialTransceiver(V9()).info())
