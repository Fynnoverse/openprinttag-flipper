"""Language selection of server messages (X-Lang header, English by default). No Flipper needed."""

import asyncio
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))

from aiohttp.test_utils import TestClient, TestServer  # noqa: E402

from opt_pc import codec, flipper, i18n, server  # noqa: E402


def test_pick_lang():
    assert i18n.pick_lang(None) == "en"
    assert i18n.pick_lang("") == "en"
    assert i18n.pick_lang("de") == "de"
    assert i18n.pick_lang("DE-de") == "de"
    assert i18n.pick_lang("fr") == "en"


def test_all_messages_have_both_languages():
    for key, texts in i18n.MESSAGES.items():
        assert set(texts) == set(i18n.LANGS), key


def test_error_carries_translation():
    e = i18n.error(flipper.DeviceError, "app_not_found", path="/ext/x.fap")
    assert str(e) == "App not found on the Flipper: /ext/x.fap"
    assert i18n.render(e, "de") == "App auf dem Flipper nicht gefunden: /ext/x.fap"
    assert i18n.render(ValueError("plain"), "de") == "plain"  # untranslated texts pass through


def test_codec_messages_translatable():
    try:
        codec.parse_flipper_nfc("Filetype: nothing\n")
    except ValueError as e:
        assert "Data Content" in i18n.render(e, "en")
        assert "Zeile" in i18n.render(e, "de")
    else:
        raise AssertionError("expected ValueError")


def test_server_error_language():
    async def run():
        client = TestClient(TestServer(server.make_app()))
        await client.start_server()
        try:
            out = {}
            for hdr in (None, "en", "de", "xx"):
                headers = {"X-Lang": hdr} if hdr else {}
                r = await client.post("/api/connect", json={"type": "usb"}, headers=headers)
                j = await r.json()
                assert r.status == 400 and not j["ok"]
                out[hdr] = j["error"]
            r = await client.post("/api/read", json={}, headers={"X-Lang": "de"})
            out["read_de"] = (await r.json())["error"]
            return out
        finally:
            await client.close()

    out = asyncio.run(run())
    assert out[None] == out["en"] == out["xx"] == "No COM port selected"
    assert out["de"] == "Kein COM-Port gewählt"
    assert out["read_de"] == "Nicht mit dem Flipper verbunden"
