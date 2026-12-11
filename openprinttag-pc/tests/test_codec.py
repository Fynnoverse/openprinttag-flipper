"""Offline tests for the PC side (no Flipper needed): python -m pytest tests"""

import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))

from opt_pc import codec, flipper  # noqa: E402

SAMPLES = ROOT / "tests" / "samples"


def load(name):
    return (SAMPLES / name).read_bytes()


def test_init_matches_reference_sample():
    ref = load("sample_tag.bin")
    img = codec.init_image(304, 4, 32)
    assert len(img) == 304
    assert img[:0x2E] == ref[:0x2E]  # CC, TLV, NDEF header, meta
    assert codec.is_opt(img)


def test_decode_reference_tags():
    for n in range(1, 6):
        d = codec.decode(load(f"0{n}_data.bin"))
        assert d["ok"], d
        assert d["main"]["material_class"] == "FFF"
    d = codec.decode(load("01_data.bin"))
    assert d["main"]["material_name"] == "PLA Prusa Galaxy Black"
    assert d["main"]["primary_color"] == "#3d3e3dff"


def test_edit_roundtrip_keeps_layout():
    base = load("03_data.bin")
    d = codec.decode(base)
    main = dict(d["main"])
    main["material_name"] = "PETG Test Red"
    main["primary_color"] = "#ff0000"
    main.pop("brand_name", None)
    aux = dict(d["aux"])
    aux["consumed_weight"] = 123.5
    img = codec.encode(base, main, aux)
    assert len(img) == len(base)
    d2 = codec.decode(img)
    assert d2["main"]["material_name"] == "PETG Test Red"
    assert d2["main"]["primary_color"] == "#ff0000"
    assert d2["aux"]["consumed_weight"] == 123.5
    assert d2["aux"]["workgroup"] == "myhome"
    # header and meta unchanged
    r1, r2 = d["regions"], d2["regions"]
    assert r1["main"]["absolute_offset"] == r2["main"]["absolute_offset"]
    assert r1["aux"]["absolute_offset"] == r2["aux"]["absolute_offset"]


def test_unknown_fields_preserved():
    base = load("05_data.bin")
    d = codec.decode(base)
    assert d["main_unknown"], "sample 05 has an unknown key"
    main = dict(d["main"])
    main["material_name"] = "X"
    img = codec.encode(base, main, d["aux"])
    d2 = codec.decode(img)
    assert d2["main_unknown"] == d["main_unknown"]


def test_encode_blank_slix2():
    blank = bytes(320)
    img = codec.encode(blank, {"material_class": "FFF", "material_type": "PLA", "brand_name": "Test"}, {"consumed_weight": 10}, 80, 4)
    assert len(img) == 320
    assert img[312:] == bytes(8)  # counter block area untouched
    d = codec.decode(img)
    assert d["main"]["material_type"] == "PLA"
    assert d["aux"]["consumed_weight"] == 10


def test_too_big():
    try:
        codec.encode(bytes(320), {"material_class": "FFF", "material_name": "x" * 63, "brand_name": "y" * 31,
                                   "brand_specific_instance_id": "a" * 16, "brand_specific_package_id": "b" * 16,
                                   "brand_specific_material_id": "c" * 16, "primary_color_ral": "d" * 16,
                                   "instance_uuid": "bf63e92d-9ca5-53d7-9fab-ffdd0240c585",
                                   "package_uuid": "bf63e92d-9ca5-53d7-9fab-ffdd0240c585",
                                   "material_uuid": "bf63e92d-9ca5-53d7-9fab-ffdd0240c585",
                                   "brand_uuid": "bf63e92d-9ca5-53d7-9fab-ffdd0240c585"}, {})
    except codec.EncodeError:
        return
    raise AssertionError("expected EncodeError")


def test_uuid_derivation_matches_spec():
    u = codec.derive_uuids({"brand_name": "Prusament", "material_name": "PLA Prusa Galaxy Black", "gtin": 8594173675001},
                           bytes.fromhex("E0040108662F6FBC"))
    assert u["brand_uuid"] == "ae5ff34e-298e-50c9-8f77-92a97fb30b09"
    assert u["material_uuid"] == "1aaca54a-431f-5601-adf5-85dd018f487f"
    assert u["package_uuid"] == "6e0aece2-1daf-5f2a-ba20-697968ec7d14"
    assert u["instance_uuid"] == "bf63e92d-9ca5-53d7-9fab-ffdd0240c585"


def test_schema():
    s = codec.schema()
    names = {f["name"] for f in s["main"]}
    assert "material_type" in names and "tags" in names
    mt = next(f for f in s["main"] if f["name"] == "material_type")
    assert any(i["name"] == "PLA" for i in mt["items"])


def test_protobuf_framing():
    msg = flipper.main_message(7, flipper.F_APP_DATA_EXCHANGE, flipper.pb_field_bytes(1, b"\x01"))
    n, pos = flipper._read_varint(msg, 0)
    f = flipper.pb_parse(msg[pos:pos + n])
    assert f[1] == [7]
    assert flipper.pb_parse(f[65][0])[1] == [b"\x01"]


def test_rpc_dispatch_exchange_and_response():
    import asyncio

    class Dummy(flipper.Transport):
        async def open(self): ...
        async def write(self, data): self.sent = data

    async def run():
        t = Dummy()
        rpc = flipper.FlipperRPC(t)
        rpc.connected = True
        task = asyncio.create_task(rpc.data_exchange(b"\x01"))
        await asyncio.sleep(0)
        # Flipper answers: Empty with command_id 1, then unsolicited exchange data
        resp = flipper.pb_field_varint(1, 1) + flipper.pb_field_bytes(4, b"")
        t._rx_cb(flipper._varint(len(resp)) + resp)
        await task
        ex = flipper.pb_field_bytes(65, flipper.pb_field_bytes(1, b"\x84\x01"))
        t._rx_cb(flipper._varint(len(ex))[:1])  # split delivery
        t._rx_cb(flipper._varint(len(ex))[1:] + ex)
        assert await rpc.exchange_queue.get() == b"\x84\x01"

    asyncio.run(run())
