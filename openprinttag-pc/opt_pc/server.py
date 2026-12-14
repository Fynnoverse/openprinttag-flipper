"""
Local web UI for reading/editing/writing OpenPrintTag tags through a Flipper Zero.

    python -m opt_pc            (opens http://127.0.0.1:8765)
"""

from __future__ import annotations

import argparse
import asyncio
import json
import logging
import webbrowser
from pathlib import Path

from aiohttp import web

from . import codec, i18n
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
        except (DeviceError, RpcError, codec.EncodeError, ConnectionError, ValueError) as e:
            return err(e, request=request)
        except asyncio.TimeoutError:
            return err(i18n.Msg("timeout"), request=request)
        except Exception as e:  # unexpected
            log.exception("request failed")
            return err(f"{e.__class__.__name__}: {e}", 500)

    return wrapper


# ------------------------------------------------------------- connection --


async def _disconnect():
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

        device = OptDevice(rpc, status)
        version = await device.start_app(body.get("app_path") or DEFAULT_APP_PATH)
    except Exception:
        await rpc.close()
        raise

    def on_disconnect():
        S.device = None
        S.last_status = i18n.Msg("st_disconnected")

    rpc.on_disconnect = on_disconnect
    S.rpc, S.device = rpc, device
    S.transport_name = transport.name
    S.app_version = version
    S.last_status = i18n.Msg("st_connected")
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
    same = bool(body.get("same_tag_only")) and S.uid is not None and S.source == "tag"
    S.last_status = i18n.Msg("st_hold_tag")
    r = await dev.write_tag(img, S.uid if same else None, timeout=30)
    S.image = img
    S.uid = r["uid"]
    S.source = "tag"
    S.last_status = i18n.Msg("st_written")
    return ok(message=r["message"], written=r["written"], tag=S.tag_info())


@guarded
async def api_cancel(request):
    if S.device:
        await S.device.cancel()
    S.last_status = i18n.Msg("st_cancelled")
    return ok()


# ----------------------------------------------------------- data handling --


@guarded
async def api_new(request):
    S.image = None
    S.uid = None
    S.block_count, S.block_size = 80, 4
    S.source = "new"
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


async def index(request):
    return web.FileResponse(STATIC / "index.html")


async def on_shutdown(app):
    await _disconnect()


def make_app() -> web.Application:
    app = web.Application(client_max_size=4 * 1024 * 1024, middlewares=[local_only])
    app.router.add_get("/", index)
    app.router.add_static("/static/", STATIC)
    r = app.router
    r.add_get("/api/status", api_status)
    r.add_get("/api/schema", api_schema)
    r.add_get("/api/ports", api_ports)
    r.add_get("/api/ble/scan", api_ble_scan)
    r.add_post("/api/connect", api_connect)
    r.add_post("/api/disconnect", api_disconnect)
    r.add_post("/api/read", api_read)
    r.add_post("/api/write", api_write)
    r.add_post("/api/cancel", api_cancel)
    r.add_post("/api/preview", api_preview)
    r.add_post("/api/new", api_new)
    r.add_post("/api/import", api_import)
    r.add_post("/api/export", api_export)
    r.add_post("/api/uuids", api_uuids)
    app.on_shutdown.append(on_shutdown)
    return app


def main():
    ap = argparse.ArgumentParser(description="OpenPrintTag PC – Flipper Zero als NFC-Leser/-Schreiber")
    ap.add_argument("--port", type=int, default=8765)
    ap.add_argument("--no-browser", action="store_true")
    ap.add_argument("-v", "--verbose", action="store_true")
    a = ap.parse_args()
    logging.basicConfig(level=logging.DEBUG if a.verbose else logging.INFO, format="%(levelname)s %(name)s: %(message)s")
    url = f"http://127.0.0.1:{a.port}/"
    if not a.no_browser:
        asyncio.get_event_loop_policy()
        webbrowser.open(url)
    print(f"OpenPrintTag PC läuft auf {url}  (Strg+C beendet)")
    web.run_app(make_app(), host="127.0.0.1", port=a.port, print=None)


if __name__ == "__main__":
    main()
