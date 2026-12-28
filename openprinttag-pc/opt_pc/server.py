"""
Local web UI for reading/editing/writing OpenPrintTag tags through a Flipper Zero.

    python -m opt_pc            (opens http://127.0.0.1:8765)
"""

from __future__ import annotations

import argparse
import asyncio
import http.client
import json
import logging
import os
import socket
import sys
import threading
import time
import webbrowser
from pathlib import Path

from aiohttp import web

from . import codec, i18n
from . import bridge_store
from . import tray as tray_mod
from .bridge import Bridge, BridgeError, CertError
from .flipper import (
    DEFAULT_APP_PATH,
    BleTransport,
    DeviceError,
    FlipperRPC,
    OptDevice,
    RpcError,
    SerialTransport,
)

log = logging.getLogger("opt_pc")
STATIC = Path(__file__).resolve().parent / "static"
REQUEST_TTL = 8.0  # seconds; the Flipper gives up after 10


class State:
    def __init__(self):
        self.rpc: FlipperRPC | None = None
        self.device: OptDevice | None = None
        self.transport_name = None
        self.app_version = None
        self.last_status: str | i18n.Msg = ""  # device text or translatable message
        # current tag data
        self.image: bytes | None = None
        self.uid: bytes | None = None
        self.block_count = 80
        self.block_size = 4
        self.source = None  # "tag", "file", "new"
        # last read/write picked on the Flipper itself; the page runs it
        self.request_id = 0
        self.request_kind: str | None = None
        self.request_at = 0.0

    def flipper_request(self) -> dict | None:
        """The request from the Flipper while it still waits for an answer."""
        if self.request_kind and time.monotonic() - self.request_at < REQUEST_TTL:
            return {"id": self.request_id, "kind": self.request_kind}
        return None

    def connected(self) -> bool:
        return bool(self.rpc and self.rpc.connected and self.device)

    def tag_info(self) -> dict | None:
        if self.source is None:
            return None
        info = {
            "source": self.source,
            "uid": self.uid.hex(" ").upper() if self.uid else None,
            "block_count": self.block_count,
            "block_size": self.block_size,
        }
        if self.image is not None:
            info["decoded"] = codec.decode(self.image)
            info["size"] = len(self.image)
        else:
            info["decoded"] = {"ok": True, "main": {"material_class": "FFF"}, "aux": {}, "regions": {}}
        return info


S = State()
BRIDGE = Bridge()


def ok(**kw):
    return web.json_response({"ok": True, **kw})


def lang_of(request) -> str:
    """UI language sent by the browser (header X-Lang: en|de), English by default."""
    return i18n.pick_lang(request.headers.get("X-Lang"))


def err(msg, status: int = 400, request=None, **kw):
    """Error response; `msg` may be a plain text, an i18n.Msg or an exception carrying one."""
    lang = lang_of(request) if request is not None else i18n.DEFAULT_LANG
    return web.json_response({"ok": False, "error": i18n.render(msg, lang), **kw}, status=status)


def _local_hosts(port) -> set[str]:
    """Host header values that name this server on the loopback interface."""
    return {f"127.0.0.1:{port}", f"localhost:{port}", f"[::1]:{port}"}


@web.middleware
async def local_only(request, handler):
    """Serves only requests meant for this local server.

    The Host header must name the loopback address and the port the server
    listens on, so a web page cannot reach it under its own name (DNS
    rebinding). A request that changes something (not GET/HEAD) must come from
    this server's own page when the browser sends an Origin, and must say what
    it carries: JSON, or the raw file for /api/import. A form of another site
    can send neither.
    """
    sock = request.transport.get_extra_info("sockname") if request.transport is not None else None
    hosts = _local_hosts(sock[1]) if sock else set()
    if (request.headers.get("Host") or "").lower() not in hosts:
        return err("Forbidden: this server only answers http://127.0.0.1 on its own port.", 403, request=request)
    if request.method not in ("GET", "HEAD"):
        origin = request.headers.get("Origin")
        if origin is not None and origin.lower() not in {"http://" + h for h in hosts}:
            return err("Forbidden: the request did not come from this server's page.", 403, request=request)
        if request.path.startswith("/api/"):
            want = "application/octet-stream" if request.path == "/api/import" else "application/json"
            got = (request.headers.get("Content-Type") or "").split(";")[0].strip().lower()
            if got != want:
                return err(f"Unsupported content type: send {want}.", 415, request=request)
    return await handler(request)


def guarded(fn):
    async def wrapper(request):
        try:
            return await fn(request)
        except CertError as e:
            return err(e, request=request, fingerprint=e.fingerprint)
        except (DeviceError, RpcError, codec.EncodeError, ConnectionError, ValueError, BridgeError) as e:
            return err(e, request=request)
        except asyncio.TimeoutError:
            return err(i18n.Msg("timeout"), request=request)
        except Exception as e:  # unexpected
            log.exception("request failed")
            return err(f"{e.__class__.__name__}: {e}", 500)

    return wrapper


# ------------------------------------------------------------- connection --


async def _disconnect():
    await BRIDGE.unshare()
    if S.device:
        await S.device.stop_app()
    if S.rpc:
        await S.rpc.close()
    S.rpc = S.device = None
    S.transport_name = None
    S.app_version = None


@guarded
async def api_status(request):
    return ok(
        connected=S.connected(),
        transport=S.transport_name,
        app_version=S.app_version,
        device_status=i18n.render(S.last_status, lang_of(request)),
        busy=bool(S.device and S.device.busy.locked()),
        flipper_request=S.flipper_request(),
        bridge=BRIDGE.info(),
        tag=S.tag_info(),
    )


@guarded
async def api_ports(request):
    return ok(ports=SerialTransport.list_ports())


@guarded
async def api_ble_scan(request):
    return ok(devices=await BleTransport.scan(5.0))


@guarded
async def api_connect(request):
    body = await request.json()
    await _disconnect()
    kind = body.get("type")
    if kind == "usb":
        port = body.get("port")
        if not port:
            return err(i18n.Msg("no_port"), request=request)
        transport = SerialTransport(port)
    elif kind == "ble":
        address = body.get("address")
        if not address:
            return err(i18n.Msg("no_ble_device"), request=request)
        transport = BleTransport(address)
    else:
        return err(i18n.Msg("bad_type"), request=request)

    rpc = FlipperRPC(transport)
    try:
        await rpc.open()
        await rpc.ping()

        def status(s):
            S.last_status = s

        def request(kind):
            S.request_id += 1
            S.request_kind = kind
            S.request_at = time.monotonic()

        device = OptDevice(rpc, status, request)
        try:
            version = await device.start_app(body.get("app_path") or DEFAULT_APP_PATH)
        except Exception:
            device.close()
            raise
    except Exception:
        await rpc.close()
        raise
    S.request_kind = None

    def on_disconnect():
        S.device = None
        S.last_status = i18n.Msg("st_disconnected")
        asyncio.ensure_future(BRIDGE.unshare())

    rpc.on_disconnect = on_disconnect
    S.rpc, S.device = rpc, device
    S.transport_name = transport.name
    S.app_version = version
    S.last_status = i18n.Msg("st_connected")
    await BRIDGE.follow_device(device)  # in sync with Connect: share the Flipper at once
    return ok(transport=transport.name, app_version=version)


@guarded
async def api_disconnect(request):
    await _disconnect()
    return ok()


# ------------------------------------------------------------------ tag IO --


def _need_device():
    if not S.connected():
        raise i18n.error(DeviceError, "not_connected")
    return S.device


@guarded
async def api_read(request):
    dev = _need_device()
    S.last_status = i18n.Msg("st_hold_tag")
    r = await dev.read_tag(timeout=30)
    S.image = r["memory"]
    S.uid = r["uid"]
    S.block_count = r["block_count"] or 80
    S.block_size = r["block_size"] or 4
    S.source = "tag"
    S.last_status = i18n.Msg("st_read")
    await BRIDGE.sync_tag(S.image, S.uid, S.block_count, S.block_size, S.source)
    return ok(tag=S.tag_info())


def _encode(body) -> bytes:
    return codec.encode(S.image, body.get("main") or {}, body.get("aux"), S.block_count, S.block_size)


@guarded
async def api_preview(request):
    """Encode without writing: sizes and validation for the editor."""
    body = await request.json()
    img = _encode(body)
    d = codec.decode(img)
    return ok(regions=d.get("regions"), validation=d.get("validation"), remaining_weight=d.get("remaining_weight"))


@guarded
async def api_write(request):
    dev = _need_device()
    body = await request.json()
    img = _encode(body)
    same = bool(body.get("same_tag_only")) and S.uid is not None and S.source in ("tag", "spool")
    S.last_status = i18n.Msg("st_hold_tag")
    r = await dev.write_tag(img, S.uid if same else None, timeout=30)
    S.image = img
    S.uid = r["uid"]
    S.source = "tag"
    S.last_status = i18n.Msg("st_written")
    await BRIDGE.sync_tag(S.image, S.uid, S.block_count, S.block_size, S.source)
    return ok(message=r["message"], written=r["written"], tag=S.tag_info())


@guarded
async def api_reject(request):
    """The page cannot do what the Flipper asked (no data, busy): tell the Flipper."""
    body = await request.json()
    if S.device:
        await S.device.reject(str(body.get("text") or "")[:60])
    return ok()


@guarded
async def api_cancel(request):
    if S.device:
        await S.device.cancel()
    S.last_status = i18n.Msg("st_cancelled")
    return ok()


# ----------------------------------------------------------- data handling --


@guarded
async def api_new(request):
    """With a UID the empty data stands for that tag (a spool's saved tag is being loaded):
    a same_tag_only write then goes to it and no other."""
    body = await request.json() if request.can_read_body else {}
    uid = bytes.fromhex(str(body.get("uid") or ""))
    S.image = None
    S.uid = uid or None
    S.block_count, S.block_size = 80, 4
    S.source = "spool" if uid else "new"
    return ok(tag=S.tag_info())


@guarded
async def api_import(request):
    name = request.query.get("name", "")
    raw = await request.read()
    if name.lower().endswith(".nfc"):
        d = codec.parse_flipper_nfc(raw.decode("utf-8", errors="replace"))
        S.image, S.uid = d["memory"], d["uid"]
        S.block_count, S.block_size = d["block_count"], d["block_size"]
    else:
        S.image, S.uid = raw, None
        S.block_count, S.block_size = max(1, len(raw) // 4), 4
    S.source = "file"
    await BRIDGE.sync_tag(S.image, S.uid, S.block_count, S.block_size, S.source)
    return ok(tag=S.tag_info())


@guarded
async def api_export(request):
    body = await request.json()
    fmt = body.get("format", "bin")
    if fmt == "json":
        data = json.dumps({"main": body.get("main"), "aux": body.get("aux")}, indent=2, ensure_ascii=False).encode()
        return web.Response(body=data, content_type="application/json",
                            headers={"Content-Disposition": 'attachment; filename="openprinttag.json"'})
    img = _encode(body)
    return web.Response(body=img, content_type="application/octet-stream",
                        headers={"Content-Disposition": 'attachment; filename="openprinttag.bin"'})


@guarded
async def api_uuids(request):
    body = await request.json()
    return ok(uuids=codec.derive_uuids(body.get("main") or {}, S.uid))


@guarded
async def api_schema(request):
    return ok(schema=codec.schema())


# ------------------------------------------------------------------ bridge --


def _remember_bridge():
    """Keep the link for the next start (token and key encrypted, see bridge_store)."""
    if BRIDGE.linked:
        bridge_store.save(BRIDGE.url, BRIDGE.token, BRIDGE.key,
                          BRIDGE.fingerprint.hex() if BRIDGE.fingerprint else "", BRIDGE.auto)


@guarded
async def api_bridge_link(request):
    """Link to a Connect server; with share=true its page may use this Flipper."""
    body = await request.json()
    await BRIDGE.link(
        str(body.get("url") or ""), str(body.get("token") or ""), str(body.get("key") or ""),
        str(body.get("fingerprint") or ""),
    )
    # share=true keeps this computer in sync with Connect: the Flipper is shared whenever it
    # is connected (now, or when it connects later) and tags go to Connect's editor by themselves.
    BRIDGE.auto = bool(body.get("share"))
    _remember_bridge()
    if BRIDGE.auto and S.connected():
        await BRIDGE.share(S.device)
    return ok(bridge=BRIDGE.info())


@guarded
async def api_bridge_share(request):
    body = await request.json()
    BRIDGE.auto = bool(body.get("on"))
    _remember_bridge()
    if BRIDGE.auto:
        await BRIDGE.share(_need_device())
    else:
        await BRIDGE.unshare()
    return ok(bridge=BRIDGE.info())


@guarded
async def api_bridge_unlink(request):
    await BRIDGE.unlink()
    bridge_store.clear()  # an unlink is deliberate: the next start does not link again
    return ok(bridge=BRIDGE.info())


@guarded
async def api_bridge_push(request):
    """Send this page's tag into Connect's editor."""
    if S.image is None:
        raise ValueError("There is no tag data to send yet: read a tag or load a file first.")
    await BRIDGE.push(S.image, S.uid, S.block_count, S.block_size, S.source)
    return ok(bridge=BRIDGE.info())


@guarded
async def api_bridge_pull(request):
    """Take the tag of Connect's editor into this page."""
    t = await BRIDGE.pull()
    S.image, S.uid = t["image"], t["uid"]
    S.block_count, S.block_size = t["block_count"], t["block_size"]
    S.source = "file"
    return ok(tag=S.tag_info(), bridge=BRIDGE.info())


@guarded
async def api_bridge_api(request):
    """Spools, links and printer slots: the page asks Connect through this server."""
    body = await request.json()
    data = await BRIDGE.api(
        str(body.get("module") or ""), str(body.get("method") or ""), str(body.get("path") or ""),
        body.get("query"), body.get("body"),
    )
    return ok(data=data)


def _build() -> str:
    """Changes whenever a file of the page changes; it makes the browser fetch the new ones."""
    return str(int(max(p.stat().st_mtime for p in STATIC.iterdir() if p.is_file())))


async def index(request):
    page = (STATIC / "index.html").read_text(encoding="utf-8")
    page = page.replace('"/static/style.css"', f'"/static/style.css?v={_build()}"')
    page = page.replace('"/static/materials.js"', f'"/static/materials.js?v={_build()}"')
    page = page.replace('"/static/app.js"', f'"/static/app.js?v={_build()}"')
    return web.Response(text=page, content_type="text/html")


async def _revalidate_page(request, response):
    """The page and its scripts are asked for again at every load. Without this the browser
    may keep an old app.js for hours (it only has Last-Modified to go by) and an app update
    would not reach the window."""
    if not request.path.startswith("/api/"):
        response.headers["Cache-Control"] = "no-cache"


class Window:
    """Whether a page is open. Every open page holds a connection to /api/alive; the server
    notices when it breaks (window closed, browser gone). A reload or a second window connects
    again within a moment, so only a page that stays away for GRACE seconds counts as closed."""

    GRACE = 3.0  # seconds without any page (reload) before the window counts as closed

    def __init__(self):
        self.pages = 0  # open /api/alive connections
        self.bye_at: float | None = None  # when the last one broke
        self.seen = False  # a page has connected since the window was opened
        self.on_closed = None  # called once when the window was closed

    def closed(self) -> bool:
        """A page was open and is gone (not: none has loaded yet)."""
        return self.pages == 0 and self.seen


WINDOW = Window()
BRIDGE.page_open = lambda: WINDOW.pages > 0
LOOP = web.AppKey("loop", asyncio.AbstractEventLoop)  # the server's event loop, for the tray thread


async def api_alive(request):
    """Kept open by every page for as long as it is shown (server-sent events, a comment line
    every 2 seconds). The page sends nothing; the broken connection is the signal. A beacon on
    pagehide is not delivered when an app window is closed."""
    resp = web.StreamResponse(headers={"Content-Type": "text/event-stream", "Cache-Control": "no-cache"})
    await resp.prepare(request)
    WINDOW.pages += 1
    WINDOW.seen = True
    WINDOW.bye_at = None
    try:
        while True:
            await resp.write(b": alive\n\n")
            await asyncio.sleep(2)
    except (ConnectionError, asyncio.CancelledError):
        pass
    finally:
        WINDOW.pages -= 1
        if WINDOW.pages <= 0:
            WINDOW.pages = 0
            WINDOW.bye_at = asyncio.get_running_loop().time()
    return resp


async def _watch_window(app):
    async def watch():
        loop = asyncio.get_running_loop()
        while True:
            await asyncio.sleep(1)
            if WINDOW.pages == 0 and WINDOW.bye_at is not None and loop.time() - WINDOW.bye_at > WINDOW.GRACE:
                WINDOW.bye_at = None
                if WINDOW.on_closed:
                    WINDOW.on_closed()

    task = asyncio.ensure_future(watch())
    app[LOOP] = asyncio.get_running_loop()
    yield
    task.cancel()


async def on_shutdown(app):
    await _disconnect()
    await BRIDGE.close()


def make_app() -> web.Application:
    app = web.Application(client_max_size=4 * 1024 * 1024, middlewares=[local_only])
    app.router.add_get("/", index)
    app.router.add_static("/static/", STATIC)
    r = app.router
    r.add_get("/api/status", api_status)
    r.add_get("/api/alive", api_alive)
    r.add_post("/api/show", api_show)
    r.add_get("/api/schema", api_schema)
    r.add_get("/api/ports", api_ports)
    r.add_get("/api/ble/scan", api_ble_scan)
    r.add_post("/api/connect", api_connect)
    r.add_post("/api/disconnect", api_disconnect)
    r.add_post("/api/read", api_read)
    r.add_post("/api/write", api_write)
    r.add_post("/api/cancel", api_cancel)
    r.add_post("/api/reject", api_reject)
    r.add_post("/api/preview", api_preview)
    r.add_post("/api/new", api_new)
    r.add_post("/api/import", api_import)
    r.add_post("/api/export", api_export)
    r.add_post("/api/uuids", api_uuids)
    r.add_post("/api/bridge/link", api_bridge_link)
    r.add_post("/api/bridge/share", api_bridge_share)
    r.add_post("/api/bridge/unlink", api_bridge_unlink)
    r.add_post("/api/bridge/api", api_bridge_api)
    r.add_post("/api/bridge/push", api_bridge_push)
    r.add_post("/api/bridge/pull", api_bridge_pull)
    app.on_response_prepare.append(_revalidate_page)
    app.on_shutdown.append(on_shutdown)
    app.cleanup_ctx.append(_watch_window)
    return app


def _app_window(url: str) -> bool:
    """Open url as a standalone app window (Edge/Chrome/Chromium --app mode: no tabs, no address bar)."""
    import shutil
    import subprocess
    cands = []
    for env in ("PROGRAMFILES(X86)", "PROGRAMFILES", "LOCALAPPDATA"):
        base = os.environ.get(env)
        if base:
            cands += [os.path.join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
                      os.path.join(base, "Google", "Chrome", "Application", "chrome.exe")]
    cands += [shutil.which(n) or "" for n in ("msedge", "google-chrome", "chromium", "chromium-browser", "chrome")]
    for exe in cands:
        if exe and os.path.isfile(exe):
            try:
                subprocess.Popen([exe, f"--app={url}"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
                return True
            except OSError:
                continue
    return False


class Opener:
    """Opens the app's window, but only one: a window that is already open comes to the front instead."""

    STARTING = 5.0  # seconds a just started browser gets until its window can be found

    def __init__(self, url: str):
        self.url = url
        self._lock = threading.Lock()  # called from the server and from the tray's thread
        self._opened_at: float | None = None

    def show(self, window: bool):
        with self._lock:
            if tray_mod.focus_window():
                return
            if self._opened_at is not None and time.monotonic() - self._opened_at < self.STARTING and not WINDOW.closed():
                return  # a double click: the window is on its way
            self._opened_at = time.monotonic()
            WINDOW.seen = False
            # The address carries the build of the page files: after an update the browser cannot
            # show an old copy of the page from its cache, it is a different address.
            page = f"{self.url}?v={_build()}"
            if not (window and _app_window(page)):
                webbrowser.open(page)


OPENER = web.AppKey("opener", Opener)


async def api_show(request):
    """A second start of the app asks the running one to show its window."""
    body = await request.json()
    await asyncio.to_thread(request.app[OPENER].show, bool(body.get("window")))
    return ok()


def _show_running(port: int, window: bool) -> bool:
    """Ask the app that already runs on this port to show its window."""
    tray_mod.allow_focus()
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=10)
    try:
        conn.request("POST", "/api/show", json.dumps({"window": window}), {"Content-Type": "application/json"})
        return conn.getresponse().status == 200
    except (OSError, http.client.HTTPException):
        return False
    finally:
        conn.close()


def main():
    ap = argparse.ArgumentParser(description="OpenPrintTag PC – Flipper Zero als NFC-Leser/-Schreiber")
    ap.add_argument("--port", type=int, default=8765)
    ap.add_argument("--bridge-url", help="module address on the Connect server (token and bridge key come from OPT_BRIDGE_TOKEN and OPT_BRIDGE_KEY)")
    ap.add_argument("--no-browser", action="store_true")
    ap.add_argument("--window", action="store_true", help="open the page as a standalone app window (Edge/Chrome app mode) instead of a browser tab")
    ap.add_argument("-v", "--verbose", action="store_true")
    a = ap.parse_args()
    if sys.stdout is None or sys.stderr is None:  # started with pythonw (no console)
        sys.stdout = sys.stderr = open(os.devnull, "w")
    logging.basicConfig(level=logging.DEBUG if a.verbose else logging.INFO, format="%(levelname)s %(name)s: %(message)s")
    if a.bridge_url:
        try:
            BRIDGE.preset(a.bridge_url, os.environ.get("OPT_BRIDGE_TOKEN", ""), os.environ.get("OPT_BRIDGE_KEY", ""))
        except BridgeError as e:
            ap.error(str(e))
    elif (saved := bridge_store.load()) is not None:  # the link of the last start
        try:
            BRIDGE.restore(saved["url"], saved["token"], saved["key"], saved["fingerprint"], saved["auto"])
        except BridgeError:
            bridge_store.clear()
    url = f"http://127.0.0.1:{a.port}/"

    opener = Opener(url)

    def show_window():
        opener.show(a.window)

    try:
        # Taken before the window opens, so that two starts at once cannot both become the server.
        sock = socket.create_server(("127.0.0.1", a.port))
    except OSError:  # second launch: just show the running app again
        if not a.no_browser and not _show_running(a.port, a.window):
            show_window()  # an older version is still running
        return
    if not a.no_browser:
        show_window()
    print(f"OpenPrintTag PC läuft auf {url}  (Strg+C beendet)")
    app = make_app()
    app[OPENER] = opener

    def quit_app():  # from the tray's thread: stop the server the way Ctrl+C does
        def stop():
            raise web.GracefulExit()
        app[LOOP].call_soon_threadsafe(stop)

    tray = tray_mod.Tray(show_window, quit_app)
    if tray.start():
        WINDOW.on_closed = lambda: tray.notify(tray_mod.text("closed_title"), tray_mod.text("closed_text"))
    try:
        web.run_app(app, sock=sock, print=None)
    finally:
        tray.stop()


if __name__ == "__main__":
    main()
