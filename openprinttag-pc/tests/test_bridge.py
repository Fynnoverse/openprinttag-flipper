"""The bridge against a fake Connect server (no Flipper, no network)."""

import asyncio
import base64
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))

import pytest  # noqa: E402
from aiohttp import web  # noqa: E402
from aiohttp.test_utils import TestServer  # noqa: E402

from opt_pc import bridge as bridge_mod  # noqa: E402
from opt_pc.bridge import Bridge, BridgeError, clean_url, is_secure  # noqa: E402


class FakeDevice:
    def __init__(self):
        self.status_cb = lambda s: None
        self.request_cb = lambda k: None
        self.calls = []

    async def read_tag(self, timeout=30):
        self.calls.append("read")
        return {"uid": bytes.fromhex("e004010800000001"), "block_count": 80, "block_size": 4, "memory": bytes(320)}

    async def write_tag(self, image, uid=None, timeout=30):
        self.calls.append(("write", len(image), uid))
        return {"uid": bytes.fromhex("e004010800000001"), "written": 5, "message": "ok"}

    async def cancel(self):
        self.calls.append("cancel")

    async def reject(self, text):
        self.calls.append(("reject", text))


class FakeConnect:
    """Just enough of the extension's bridge routes."""

    TOKEN = "pcl_secret"
    KEY = "bridge-key-0123456789"
    keys_seen = None

    def __init__(self):
        self.commands = asyncio.Queue()
        self.results = asyncio.Queue()
        self.events = []
        self.tag = None
        self.pushed = None
        self.gone = False
        self.attached = False
        self.detached = False

    def app(self):
        app = web.Application()
        r = app.router
        r.add_post("/m/bridge/check", self.check)
        r.add_post("/m/bridge/attach", self.attach)
        r.add_post("/m/bridge/next", self.next)
        r.add_post("/m/bridge/result", self.result)
        r.add_post("/m/bridge/event", self.event)
        r.add_post("/m/bridge/detach", self.detach)
        r.add_post("/m/bridge/tag", self.push)
        r.add_post("/m/bridge/pull", self.pull)
        return app

    async def _auth(self, request):
        if request.headers.get("Authorization") != f"Bearer {self.TOKEN}":
            raise web.HTTPUnauthorized()
        if request.method == "POST":
            body = await request.json()
            if body.get("key") != self.KEY:
                raise web.HTTPForbidden(
                    text='{"code":"X.BRIDGE_KEY_REFUSED","title":"The bridge key is wrong"}', content_type="application/json"
                )

    async def check(self, request):
        await self._auth(request)
        return web.json_response({})

    async def attach(self, request):
        await self._auth(request)
        self.attached = True
        return web.json_response({"session": "s1", "poll_seconds": 1})

    async def next(self, request):
        await self._auth(request)
        if self.gone:
            return web.json_response({"title": "The bridge session ended"}, status=410)
        try:
            cmd = await asyncio.wait_for(self.commands.get(), 0.2)
        except asyncio.TimeoutError:
            cmd = None
        return web.json_response({"command": cmd})

    async def result(self, request):
        await self._auth(request)
        await self.results.put(await request.json())
        return web.json_response({})

    async def event(self, request):
        await self._auth(request)
        self.events.append(await request.json())
        return web.json_response({})

    async def detach(self, request):
        await self._auth(request)
        self.detached = True
        return web.json_response({})

    async def push(self, request):
        await self._auth(request)
        self.pushed = await request.json()
        return web.json_response({})

    async def pull(self, request):
        await self._auth(request)
        if self.tag is None:
            return web.json_response({"title": "no tag"}, status=400)
        return web.json_response(self.tag)


def run_with_connect(coro_fn):
    async def run():
        fake = FakeConnect()
        server = TestServer(fake.app())
        await server.start_server()
        b = Bridge()
        try:
            await coro_fn(fake, b, f"http://127.0.0.1:{server.port}/m")
        finally:
            await b.close()
            await server.close()

    asyncio.run(run())


def test_url_rules():
    assert clean_url(" https://pi.local/api/v1/modules/x/ ") == "https://pi.local/api/v1/modules/x"
    for bad in ("ftp://x", "pi.local", "https://u:p@pi.local/x", "https://pi.local/x?a=1", ""):
        with pytest.raises(BridgeError):
            clean_url(bad)
    assert is_secure("https://pi.local/x")
    assert is_secure("http://127.0.0.1:8080/x")
    assert not is_secure("http://192.168.1.5/x")


def test_link_needs_the_right_token():
    async def go(fake, b, url):
        with pytest.raises(BridgeError):
            await b.link(url, "wrong", FakeConnect.KEY)
        assert not b.linked
        await b.link(url, FakeConnect.TOKEN, FakeConnect.KEY)
        assert b.linked and "pcl_secret" not in str(b.info())

    run_with_connect(go)


def test_connect_reads_and_writes_through_this_flipper():
    async def go(fake, b, url):
        dev = FakeDevice()
        await b.link(url, FakeConnect.TOKEN, FakeConnect.KEY)
        await b.share(dev)
        assert b.sharing and fake.attached

        await fake.commands.put({"id": 1, "op": "read"})
        r = await asyncio.wait_for(fake.results.get(), 5)
        assert r["ok"] and r["id"] == 1 and r["session"] == "s1"
        assert base64.b64decode(r["memory"]) == bytes(320) and r["uid"] == "e004010800000001"

        await fake.commands.put(
            {"id": 2, "op": "write", "image": base64.b64encode(bytes(8)).decode(), "uid": "e004010800000001"}
        )
        r = await asyncio.wait_for(fake.results.get(), 5)
        assert r["ok"] and r["written"] == 5
        assert dev.calls[-1] == ("write", 8, bytes.fromhex("e004010800000001"))

        await fake.commands.put({"id": 3, "op": "write", "image": "!!!not base64"})
        r = await asyncio.wait_for(fake.results.get(), 5)
        assert not r["ok"] and r["error"]

        await fake.commands.put({"id": 4, "op": "cancel"})
        await fake.commands.put({"id": 5, "op": "reject", "text": "busy"})
        for _ in range(50):
            if ("reject", "busy") in dev.calls:
                break
            await asyncio.sleep(0.05)
        assert "cancel" in dev.calls and ("reject", "busy") in dev.calls

        # What the Flipper says on its own reaches Connect.
        dev.request_cb("read")
        dev.status_cb("hold a tag")
        await asyncio.sleep(0.3)
        assert {"key": FakeConnect.KEY, "session": "s1", "request": "read"} in fake.events
        assert {"key": FakeConnect.KEY, "session": "s1", "status": "hold a tag"} in fake.events

        await b.unshare()
        assert fake.detached and not b.sharing

    run_with_connect(go)


def test_a_session_connect_forgot_ends_the_bridge():
    async def go(fake, b, url):
        await b.link(url, FakeConnect.TOKEN, FakeConnect.KEY)
        await b.share(FakeDevice())
        fake.gone = True
        for _ in range(50):
            if not b.sharing:
                break
            await asyncio.sleep(0.05)
        assert not b.sharing and "ended" in b.error

    run_with_connect(go)


def test_tags_travel_both_ways():
    async def go(fake, b, url):
        await b.link(url, FakeConnect.TOKEN, FakeConnect.KEY)
        await b.push(bytes(8), bytes.fromhex("0102"), 2, 4)
        assert {k: v for k, v in fake.pushed.items() if k != "key"} == {"data": base64.b64encode(bytes(8)).decode(), "uid": "0102", "block_count": 2, "block_size": 4, "source": "file"}

        with pytest.raises(BridgeError):
            await b.pull()  # Connect holds no tag
        fake.tag = {"data": base64.b64encode(bytes(320)).decode(), "uid": "0102", "block_count": 80, "block_size": 4}
        t = await b.pull()
        assert t["image"] == bytes(320) and t["uid"] == bytes.fromhex("0102") and t["block_count"] == 80

        fake.tag = {"data": base64.b64encode(bytes(5000)).decode(), "uid": "", "block_count": 80, "block_size": 4}
        with pytest.raises(BridgeError):
            await b.pull()  # larger than a tag can be

    run_with_connect(go)


def test_a_request_picked_on_the_flipper_is_started_by_one_page_only():
    """Both pages starting it would read the tag twice."""
    async def go(fake, b, url):
        dev = FakeDevice()
        here = []
        dev.request_cb = here.append  # this computer's own page
        await b.link(url, FakeConnect.TOKEN, FakeConnect.KEY)
        await b.share(dev)

        # This computer's page is open: it reads (and sends the tag on), Connect only hears of it.
        b.page_open = lambda: True
        dev.request_cb("read")
        await asyncio.sleep(0.3)
        assert here == ["read"]
        assert not any("request" in e for e in fake.events)

        # A write uses the data prepared in Connect's editor.
        dev.request_cb("write")
        await asyncio.sleep(0.3)
        assert here == ["read"]
        assert {"key": FakeConnect.KEY, "session": "s1", "request": "write"} in fake.events

        # No page here (window closed): Connect's page reads.
        b.page_open = lambda: False
        dev.request_cb("read")
        await asyncio.sleep(0.3)
        assert here == ["read"]
        assert {"key": FakeConnect.KEY, "session": "s1", "request": "read"} in fake.events

        # Not shared: this computer handles everything again.
        await b.unshare()
        dev.request_cb("write")
        assert here == ["read", "write"]

    run_with_connect(go)


def test_in_sync_shares_the_flipper_and_sends_tags_by_itself():
    async def go(fake, b, url):
        dev = FakeDevice()
        await b.link(url, FakeConnect.TOKEN, FakeConnect.KEY)

        # Not in sync: a connecting Flipper stays private, a tag stays here.
        await b.follow_device(dev)
        await b.sync_tag(bytes(8), bytes.fromhex("0102"), 2, 4)
        assert not fake.attached and fake.pushed is None and not b.sharing

        b.auto = True
        await b.sync_tag(None, None, 2, 4)  # nothing to send
        assert fake.pushed is None
        await b.sync_tag(bytes(8), bytes.fromhex("0102"), 2, 4)
        assert fake.pushed["uid"] == "0102"
        await b.follow_device(dev)
        assert fake.attached and b.sharing and b.info()["auto"] is True

        # A second tag with the same UID goes out as well.
        fake.pushed = None
        await b.sync_tag(bytes([1] * 8), bytes.fromhex("0102"), 2, 4)
        assert fake.pushed["data"] == base64.b64encode(bytes([1] * 8)).decode()

        await b.unlink()
        assert b.auto is False

    run_with_connect(go)


def test_a_failed_sync_is_shown_and_does_not_raise():
    async def go(fake, b, url):
        await b.link(url, FakeConnect.TOKEN, FakeConnect.KEY)
        b.auto = True
        b.key = "wrong-key-0123456789"  # Connect now refuses the calls
        await b.sync_tag(bytes(8), None, 2, 4)  # must not raise
        assert b.error

    run_with_connect(go)


def test_a_redirect_does_not_carry_the_token():
    async def go(fake, b, url):
        # The fake answers /m/status; point the bridge at a path that redirects.
        b.url, b.token = url, FakeConnect.TOKEN

    async def run():
        async def redirect(request):
            raise web.HTTPFound("http://127.0.0.1:1/elsewhere")

        app = web.Application()
        app.router.add_post("/m/bridge/check", redirect)
        server = TestServer(app)
        await server.start_server()
        b = Bridge()
        try:
            with pytest.raises(BridgeError) as e:
                await b.link(f"http://127.0.0.1:{server.port}/m", "pcl_x", "bridge-key-0123456789")
            assert "redirect" in str(e.value)
        finally:
            await b.close()
            await server.close()

    asyncio.run(run())


def test_status_page_reports_the_bridge():
    from aiohttp.test_utils import TestClient

    from opt_pc import server

    async def run():
        client = TestClient(TestServer(server.make_app()))
        await client.start_server()
        try:
            r = await client.get("/api/status")
            body = await r.json()
            assert body["bridge"]["linked"] is False and body["bridge"]["sharing"] is False
            r = await client.post("/api/bridge/push", json={})
            assert r.status == 400  # nothing to send yet
            r = await client.post("/api/bridge/share", json={"on": True})
            assert r.status == 400  # no Flipper connected
        finally:
            await client.close()

    asyncio.run(run())


def test_link_needs_the_bridge_key():
    async def go(fake, b, url):
        with pytest.raises(BridgeError) as e:
            await b.link(url, FakeConnect.TOKEN, "wrong-key-wrong-key")
        assert "bridge key" in str(e.value) and not b.linked
        with pytest.raises(BridgeError):
            await b.link(url, FakeConnect.TOKEN, "")
        assert not b.linked

    run_with_connect(go)


def test_the_link_survives_a_restart_with_token_and_key_encrypted(tmp_path, monkeypatch):
    from opt_pc import bridge_store

    if not bridge_store.ACTIVE:
        pytest.skip("the Connect link is only stored where Windows can encrypt it")
    monkeypatch.setattr(bridge_store, "FILE", str(tmp_path / "bridge.json"))
    fp = "ab" * 32
    assert bridge_store.save("https://connect.local/api/v1/modules/x", "pcl_secret-token", "key-0123456789abcdef", fp, True)

    raw = (tmp_path / "bridge.json").read_text()
    assert "pcl_secret-token" not in raw and "key-0123456789abcdef" not in raw  # not stored as text

    saved = bridge_store.load()
    assert saved == {"url": "https://connect.local/api/v1/modules/x", "token": "pcl_secret-token",
                     "key": "key-0123456789abcdef", "fingerprint": fp, "auto": True}

    b = Bridge()
    b.restore(saved["url"], saved["token"], saved["key"], saved["fingerprint"], saved["auto"])
    assert b.linked and b.auto and b.fingerprint == bytes.fromhex(fp) and b.info()["pinned"]

    (tmp_path / "bridge.json").write_text("{damaged")
    assert bridge_store.load() is None  # a damaged file means: link again, no crash
    bridge_store.clear()
    assert not (tmp_path / "bridge.json").exists()


def test_page_requests_use_the_token_only_and_stay_on_the_list():
    seen = []

    async def answer(request):
        seen.append((request.method, request.path_qs, request.headers.get("Authorization"), await request.text()))
        return web.json_response({"rows": []})

    async def go():
        app = web.Application()
        app.router.add_route("*", "/{tail:.*}", answer)
        server = TestServer(app)
        await server.start_server()
        b = Bridge()
        b.preset(f"http://127.0.0.1:{server.port}/api/v1/modules/own.ns", FakeConnect.TOKEN, FakeConnect.KEY)
        try:
            await b.api("own", "PUT", "/links/uid-e004", body={"spool_id": 1})
            await b.api("materials", "GET", "/spools", query={"offset": 0, "limit": 100})
            for bad in (("own", "POST", "/bridge/detach"), ("materials", "DELETE", "/spools/1"),
                        ("materials", "GET", "/materials/.."), ("own", "DELETE", "/links/a/b"),
                        ("other", "GET", "/spools")):
                with pytest.raises(BridgeError):
                    await b.api(*bad)
        finally:
            await b.close()
            await server.close()

    asyncio.run(go())
    assert [s[:2] for s in seen] == [
        ("PUT", "/api/v1/modules/own.ns/links/uid-e004"),
        ("GET", "/api/v1/modules/com.github.aux.prusa3d.materials/spools?offset=0&limit=100"),
    ]
    assert all(s[2] == f"Bearer {FakeConnect.TOKEN}" and FakeConnect.KEY not in s[3] for s in seen)
