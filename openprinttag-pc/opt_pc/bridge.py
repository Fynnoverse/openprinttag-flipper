"""
Bridge to a Prusa Connect server running the OpenPrintTag extension.

The Flipper stays attached to this computer; the bridge connects *out* to Connect, so
this computer may sit behind any router and Connect needs no way in. Two things travel:

* the Flipper itself: the extension asks this computer to read or write a tag
  (long poll, see openprinttag-connect/bridge.go), so Connect's page works with a
  Flipper that is somewhere else;
* tag data: push the tag of this page into Connect's editor, or take the tag of
  Connect's editor into this page.

The address is the module's address on the server, for example
https://connect.local/api/v1/modules/<namespace>, and the token an API credential of
that server with at least the `operate` scope. Besides the token every call carries the
bridge key, a second secret set in the module's options (`bridge_key`) on the server; with
none set the bridge is off. Token and key stay in memory.
"""

from __future__ import annotations

import asyncio
import base64
import hashlib
import ipaddress
import json
import logging
import re
import ssl
from urllib.parse import urlsplit

import aiohttp

from . import i18n

log = logging.getLogger("opt_pc.bridge")

POLL_TIMEOUT = 20.0  # the extension answers a poll after about 8 seconds
CALL_TIMEOUT = 15.0
RETRY_FOR = 60.0  # how long a lost connection is retried before the bridge gives up
MAX_BODY = 256 * 1024
MAX_API_BODY = 4 * 1024 * 1024  # the saved tags of the links and the catalogue are larger

# What this computer's page may ask Connect besides the bridge: exactly what the extension's
# own page asks. "own" is the OpenPrintTag module, "materials" Prusa's Materials module.
MATERIALS = "com.github.aux.prusa3d.materials"
_SEG = r"(?!\.{1,2}(?:/|$))[A-Za-z0-9._-]+"
API_ROUTES = [(module, method, re.compile(path)) for module, method, path in (
    ("own", "GET", r"/links"),
    ("own", "PUT", rf"/links/{_SEG}"),
    ("own", "DELETE", rf"/links/{_SEG}"),
    ("materials", "GET", r"/spools"),
    ("materials", "POST", r"/spools"),
    ("materials", "PATCH", r"/spools/[0-9]+"),
    ("materials", "GET", r"/materials"),
    ("materials", "GET", rf"/materials/{_SEG}"),
    ("materials", "POST", r"/custom-materials"),
    ("materials", "GET", r"/catalogue/brands"),
    ("materials", "GET", r"/printers"),
    ("materials", "GET", rf"/printers/{_SEG}/tools"),
    ("materials", "PUT", rf"/printers/{_SEG}/tools/{_SEG}"),
)]


class BridgeError(Exception):
    """A bridge call failed; the text is for the person using the page."""


class CertError(BridgeError):
    """The server's certificate is not trusted (Connect Local brings its own, self-signed one).

    `fingerprint` is the SHA-256 of the certificate the server showed, as hex, so the page
    can ask the person to trust exactly that certificate.
    """

    def __init__(self, text: str, fingerprint: str = ""):
        super().__init__(text)
        self.fingerprint = fingerprint


def parse_fingerprint(text: str) -> bytes | None:
    """SHA-256 as 64 hex digits (colons and spaces allowed); None when empty, ValueError otherwise."""
    text = re.sub(r"[\s:]", "", text or "")
    if not text:
        return None
    if not re.fullmatch(r"[0-9a-fA-F]{64}", text):
        raise BridgeError("The certificate fingerprint must be a SHA-256 value (64 hex digits).")
    return bytes.fromhex(text)


async def peer_fingerprint(url: str) -> str:
    """SHA-256 (hex) of the certificate the server at `url` shows. Nothing is sent to it."""
    parts = urlsplit(url)
    context = ssl.create_default_context()
    context.check_hostname = False
    context.verify_mode = ssl.CERT_NONE  # only to read the certificate; the person confirms it
    _, writer = await asyncio.wait_for(asyncio.open_connection(parts.hostname, parts.port or 443, ssl=context), 10)
    try:
        der = writer.get_extra_info("ssl_object").getpeercert(binary_form=True)
    finally:
        writer.close()
    return hashlib.sha256(der).hexdigest()


def clean_url(url: str) -> str:
    """The module address without a trailing slash; http(s) with a host, no credentials."""
    url = (url or "").strip().rstrip("/")
    parts = urlsplit(url)
    if parts.scheme not in ("http", "https") or not parts.hostname:
        raise BridgeError("The Connect address must start with http:// or https://")
    if parts.username or parts.password or parts.query or parts.fragment:
        raise BridgeError("The Connect address must not contain a user name, a query or a fragment.")
    return url


def is_secure(url: str) -> bool:
    """https, or http to this computer itself; anything else sends the token in the clear."""
    parts = urlsplit(url)
    if parts.scheme == "https":
        return True
    host = parts.hostname or ""
    if host == "localhost":
        return True
    try:
        return ipaddress.ip_address(host).is_loopback
    except ValueError:
        return False


class Bridge:
    def __init__(self):
        self.url: str | None = None
        self.token: str | None = None
        self.key: str | None = None  # the bridge key set in the module's options
        self.fingerprint: bytes | None = None  # the trusted certificate of the server, if pinned
        self.session: str | None = None  # set while the Flipper works for Connect
        self.error: str = ""
        self._http: aiohttp.ClientSession | None = None
        self._task: asyncio.Task | None = None
        self._jobs: set[asyncio.Task] = set()
        self._device = None
        self._name = "PC"
        self._restore = None
        # In sync with Connect: the Flipper is shared whenever it is connected, and a tag
        # this computer reads, loads or writes goes to Connect's editor by itself.
        self.auto = False
        # Whether this computer's page is open (set by the server). A read picked on the Flipper
        # is done by that page when it is, so the tag is read once, shown here and sent on.
        self.page_open = lambda: False

    # ------------------------------------------------------------ state --

    @property
    def linked(self) -> bool:
        return bool(self.url and self.token and self.key)

    @property
    def sharing(self) -> bool:
        return self.session is not None

    def info(self) -> dict:
        return {
            "linked": self.linked,
            "url": self.url,
            "insecure": bool(self.url) and not is_secure(self.url),
            "pinned": self.fingerprint is not None,
            "auto": self.auto,
            "sharing": self.sharing,
            "error": self.error,
        }

    # ------------------------------------------------------------- http --

    async def _client(self) -> aiohttp.ClientSession:
        if self._http is None or self._http.closed:
            # A pinned certificate replaces the CA check: the server must show exactly it.
            connector = aiohttp.TCPConnector(ssl=aiohttp.Fingerprint(self.fingerprint)) if self.fingerprint else None
            self._http = aiohttp.ClientSession(connector=connector, timeout=aiohttp.ClientTimeout(total=CALL_TIMEOUT))
        return self._http

    async def _call(self, method: str, path: str, body: dict | None = None, timeout: float = CALL_TIMEOUT) -> dict:
        if not self.linked:
            raise BridgeError("Not linked to Connect.")
        # Every call carries the bridge key besides the token; GET has no body, so
        # the module's routes that answer data are POST too.
        body = {**(body or {}), "key": self.key}
        http = await self._client()
        try:
            async with http.request(
                method,
                self.url + path,
                json=body,
                headers={"Authorization": f"Bearer {self.token}", "Accept": "application/json"},
                allow_redirects=False,  # a redirect would carry the token somewhere else
                timeout=aiohttp.ClientTimeout(total=timeout),
            ) as r:
                raw = await r.content.read(MAX_BODY + 1)
                if len(raw) > MAX_BODY:
                    raise BridgeError("Connect answered with more data than expected.")
                if 300 <= r.status < 400:
                    raise BridgeError(f"Connect redirected the request (HTTP {r.status}); check the address.")
                try:
                    data = json.loads(raw or b"{}")
                except ValueError:
                    data = {}
                if r.status == 410:
                    raise GoneError(_problem(data) or "The bridge session ended.")
                if r.status == 401:
                    raise BridgeError("Connect did not accept the token.")
                if r.status == 403:
                    if isinstance(data, dict) and data.get("code", "").endswith("BRIDGE_KEY_REFUSED"):
                        raise BridgeError(_problem(data) or "The bridge key is missing or wrong.")
                    raise BridgeError("The token may not use the OpenPrintTag module (it needs the operate scope).")
                if r.status >= 400:
                    raise BridgeError(_problem(data) or f"Connect answered HTTP {r.status}.")
                return data
        except asyncio.TimeoutError:
            raise BridgeError("Connect did not answer in time.")
        except aiohttp.ServerFingerprintMismatch:
            raise BridgeError("The certificate of Connect is not the one you trusted. Link again to check it.")
        except aiohttp.ClientConnectorCertificateError:
            try:
                shown = await peer_fingerprint(self.url)
            except (OSError, asyncio.TimeoutError, ssl.SSLError, AttributeError):
                shown = ""
            raise CertError("Connect uses a certificate that is not trusted (Connect Local brings its own).", shown)
        except aiohttp.ClientError as e:
            raise BridgeError(f"Connect cannot be reached: {e.__class__.__name__}")

    # ------------------------------------------------- the page's requests --

    async def api(self, module: str, method: str, path: str, query: dict | None = None,
                  body: dict | None = None):
        """One request of the extension's page, made with the token. The bridge key is not
        sent: these are ordinary routes, and Materials must never see it."""
        if not self.linked:
            raise BridgeError("Not linked to Connect.")
        if not any(m == module and v == method and p.fullmatch(path) for m, v, p in API_ROUTES):
            raise BridgeError("This request is not allowed.")
        base = self.url if module == "own" else self.url.rsplit("/", 1)[0] + "/" + MATERIALS
        http = await self._client()
        try:
            async with http.request(
                method,
                base + path,
                params={k: str(v) for k, v in (query or {}).items()},
                json=body,
                headers={"Authorization": f"Bearer {self.token}", "Accept": "application/json"},
                allow_redirects=False,  # a redirect would carry the token somewhere else
            ) as r:
                raw = bytearray()
                async for chunk in r.content.iter_chunked(64 * 1024):
                    raw += chunk
                    if len(raw) > MAX_API_BODY:
                        raise BridgeError("Connect answered with more data than expected.")
                try:
                    data = json.loads(raw or b"{}")
                except ValueError:
                    data = {}
                if r.status >= 300:
                    raise BridgeError(_problem(data) or f"Connect answered HTTP {r.status}.")
                return data
        except asyncio.TimeoutError:
            raise BridgeError("Connect did not answer in time.")
        except aiohttp.ClientError as e:
            raise BridgeError(f"Connect cannot be reached: {e.__class__.__name__}")

    # ------------------------------------------------------------- link --

    async def link(self, url: str, token: str, key: str, fingerprint: str = ""):
        """Remember the address, the token and the bridge key after Connect has accepted them.

        `fingerprint` (SHA-256 of the server's certificate) trusts that one certificate,
        for a Connect that brings its own."""
        url = clean_url(url)
        pinned = parse_fingerprint(fingerprint)
        token, key = (token or "").strip(), (key or "").strip()
        if not token:
            raise BridgeError("Enter the API token.")
        if not key:
            raise BridgeError("Enter the bridge key.")
        if self.sharing:
            await self.unshare()
        await self._drop_client()  # a session keeps the certificate rule it was made with
        self.url, self.token, self.key, self.fingerprint = url, token, key, pinned
        try:
            # The token and the key are checked by a route that changes nothing.
            await self._call("POST", "/bridge/check")
        except BridgeError:
            self.url = self.token = self.key = self.fingerprint = None
            await self._drop_client()
            raise
        self.error = ""

    async def _drop_client(self):
        if self._http and not self._http.closed:
            await self._http.close()
        self._http = None

    def preset(self, url: str, token: str, key: str):
        """Address, token and key from the environment; they are tried at first use."""
        self.url, self.token, self.key = clean_url(url), token.strip(), key.strip()

    def restore(self, url: str, token: str, key: str, fingerprint: str, auto: bool):
        """The link of an earlier start. Nothing is sent to Connect here; the first call that
        fails (Connect off, the token revoked) shows its error on the page."""
        self.url, self.token, self.key = clean_url(url), token, key
        self.fingerprint = parse_fingerprint(fingerprint)
        self.auto = auto

    async def unlink(self):
        await self.unshare()
        self.url = self.token = self.key = self.fingerprint = None
        self.auto = False
        self.error = ""
        await self._drop_client()

    # ----------------------------------------------------------- in sync --

    async def follow_device(self, device):
        """In sync: a Flipper that just connected is shared with Connect at once."""
        if not (self.linked and self.auto) or self.sharing:
            return
        try:
            await self.share(device)
        except BridgeError as e:
            self.error = str(e)

    async def sync_tag(self, image: bytes | None, uid: bytes | None, block_count: int, block_size: int,
                       source: str = "file"):
        """In sync: a tag this computer just got goes to Connect's editor. A failure is shown
        on the page; it never fails the read or the write that caused it."""
        if not (self.linked and self.auto) or image is None:
            return
        try:
            await self.push(image, uid, block_count, block_size, source)
            self.error = ""
        except BridgeError as e:
            self.error = str(e)

    # ------------------------------------------------------ tag exchange --

    async def push(self, image: bytes, uid: bytes | None, block_count: int, block_size: int,
                   source: str = "file"):
        await self._call(
            "POST",
            "/bridge/tag",
            {
                "data": base64.b64encode(image).decode(),
                "uid": (uid or b"").hex(),
                "block_count": block_count,
                "block_size": block_size,
                "source": source,
            },
        )

    async def pull(self) -> dict:
        d = await self._call("POST", "/bridge/pull")
        try:
            image = base64.b64decode(d.get("data") or "", validate=True)
            uid = bytes.fromhex(d.get("uid") or "")
            bc, bs = int(d.get("block_count") or 0), int(d.get("block_size") or 0)
        except (ValueError, TypeError):
            raise BridgeError("Connect sent a tag this app cannot read.")
        if not image or len(image) > 4096 or bs < 1 or bs > 32 or bc < 1 or bc * bs > 4096:
            raise BridgeError("Connect sent a tag that is larger than a tag can be.")
        return {"image": image, "uid": uid or None, "block_count": bc, "block_size": bs}

    # ---------------------------------------------------------- sharing --

    async def share(self, device, name: str = "PC"):
        """Let Connect use this computer's Flipper until unshare() or the link drops."""
        if not self.linked:
            raise BridgeError("Link to Connect first.")
        if self.sharing:
            return
        r = await self._call("POST", "/bridge/attach", {"name": name, "app_version": 2})
        session = r.get("session")
        if not isinstance(session, str) or not session:
            raise BridgeError("Connect did not start a bridge session.")
        self.session, self._device, self._name, self.error = session, device, name, ""
        # What the Flipper says goes to Connect's page as well. A request picked on the Flipper
        # must be started by ONE page, else the tag is read twice:
        #   read  - this computer's page when it is open (it shows the tag and, in sync, sends it
        #           to Connect: one read, both have the data), else Connect's page;
        #   write - Connect's page (its editor holds the data prepared there).
        prev_status, prev_request = device.status_cb, device.request_cb

        def status(text):
            prev_status(text)
            self._event({"status": i18n.render(text, "en")})

        def request(kind):
            if kind == "read" and self.page_open():
                prev_request(kind)
            else:
                self._event({"request": kind})

        device.status_cb, device.request_cb = status, request
        self._restore = (device, prev_status, prev_request)
        self._task = asyncio.get_running_loop().create_task(self._loop(session))

    def _event(self, body: dict):
        if not self.session:
            return
        session = self.session

        async def send():
            try:
                await self._call("POST", "/bridge/event", {"session": session, **body})
            except BridgeError:
                pass

        task = asyncio.get_running_loop().create_task(send())
        self._jobs.add(task)
        task.add_done_callback(self._jobs.discard)

    async def unshare(self):
        session, task = self.session, self._task
        self.session = None
        self._task = None
        self._unwrap()
        if task:
            task.cancel()
            try:
                await task
            except (asyncio.CancelledError, Exception):
                pass
        for job in list(self._jobs):
            job.cancel()
        self._device = None
        if session and self.linked:
            try:
                await self._call("POST", "/bridge/detach", {"session": session}, timeout=5)
            except BridgeError:
                pass

    async def close(self):
        await self.unshare()
        if self._http and not self._http.closed:
            await self._http.close()

    # --------------------------------------------------------- the loop --

    async def _loop(self, session: str):
        lost_since: float | None = None
        loop = asyncio.get_running_loop()
        try:
            while self.session == session:
                try:
                    r = await self._call("POST", "/bridge/next", {"session": session}, timeout=POLL_TIMEOUT)
                    lost_since = None
                except GoneError as e:
                    self._end(session, str(e))
                    return
                except BridgeError as e:
                    now = loop.time()
                    lost_since = lost_since or now
                    if now - lost_since > RETRY_FOR:
                        self._end(session, f"Lost the connection to Connect: {e}")
                        return
                    await asyncio.sleep(2)
                    continue
                cmd = r.get("command")
                if isinstance(cmd, dict):
                    job = loop.create_task(self._run(session, cmd))
                    self._jobs.add(job)
                    job.add_done_callback(self._jobs.discard)
        except asyncio.CancelledError:
            raise

    def _end(self, session: str, text: str):
        if self.session == session:
            self.session = None
            self.error = text
            log.info("bridge ended: %s", text)
        self._unwrap()

    def _unwrap(self):
        if self._restore:
            device, status, request = self._restore
            device.status_cb, device.request_cb = status, request
            self._restore = None

    async def _run(self, session: str, cmd: dict):
        """Do one command on the Flipper and answer it."""
        op, cid = cmd.get("op"), cmd.get("id")
        dev = self._device
        if dev is None:
            return
        try:
            if op == "cancel":
                await dev.cancel()
                return
            if op == "reject":
                await dev.reject(str(cmd.get("text") or "")[:60])
                return
            if op == "read":
                r = await dev.read_tag(timeout=30)
                body = {
                    "ok": True,
                    "memory": base64.b64encode(r["memory"]).decode(),
                    "uid": r["uid"].hex() if r["uid"] else "",
                    "block_count": r["block_count"] or 80,
                    "block_size": r["block_size"] or 4,
                }
            elif op == "write":
                image = base64.b64decode(cmd.get("image") or "", validate=True)
                uid = bytes.fromhex(cmd.get("uid") or "") or None
                r = await dev.write_tag(image, uid, timeout=30)
                body = {
                    "ok": True,
                    "uid": r["uid"].hex() if r["uid"] else "",
                    "written": r["written"],
                    "message": r["message"] or "",
                }
            else:
                return
        except asyncio.CancelledError:
            raise
        except Exception as e:  # the Flipper refused, timed out or the data was bad
            body = {"ok": False, "error": i18n.render(e, "en")}
        try:
            await self._call("POST", "/bridge/result", {"session": session, "id": cid, **body})
        except BridgeError as e:
            log.warning("could not answer %s: %s", op, e)


class GoneError(BridgeError):
    """Connect no longer knows the session."""


def _problem(data: dict) -> str:
    """The detail of a problem+json answer, when it has one."""
    if not isinstance(data, dict):
        return ""
    text = data.get("detail") or data.get("title") or ""
    return text.strip()[:200] if isinstance(text, str) else ""
