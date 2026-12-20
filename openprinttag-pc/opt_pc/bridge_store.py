"""
Keeps the Connect link (address, trusted certificate, API token, bridge key) between starts.

The token and the key are secrets, so they are never written as text: on Windows they are
encrypted with the Windows account (DPAPI), so only this user on this computer can read the
file. On another system nothing is stored and the link has to be made again after a start.
"""

from __future__ import annotations

import base64
import ctypes
import json
import logging
import os
import sys

log = logging.getLogger("opt_pc.bridge_store")

ACTIVE = sys.platform == "win32"
FILE = os.path.join(os.environ.get("LOCALAPPDATA") or os.path.expanduser("~"), "OpenPrintTagPC", "bridge.json")

if ACTIVE:
    from ctypes import wintypes as w

    class _Blob(ctypes.Structure):
        _fields_ = [("cbData", w.DWORD), ("pbData", ctypes.POINTER(ctypes.c_byte))]

    _crypt32, _kernel32 = ctypes.windll.crypt32, ctypes.windll.kernel32
    _kernel32.LocalFree.argtypes = [w.HLOCAL]


def _blob(data: bytes) -> tuple[_Blob, object]:
    buf = (ctypes.c_byte * len(data)).from_buffer_copy(data)
    return _Blob(len(data), ctypes.cast(buf, ctypes.POINTER(ctypes.c_byte))), buf


def _crypt(data: bytes, protect: bool) -> bytes:
    src, _keep = _blob(data)
    out = _Blob()
    fn = _crypt32.CryptProtectData if protect else _crypt32.CryptUnprotectData
    args = (ctypes.byref(src), None, None, None, None, 0, ctypes.byref(out))
    if not fn(*args):
        raise OSError("the Windows data protection refused the data")
    try:
        return ctypes.string_at(out.pbData, out.cbData)
    finally:
        _kernel32.LocalFree(out.pbData)


def save(url: str, token: str, key: str, fingerprint: str, auto: bool) -> bool:
    """Store the link; False when this system cannot protect the secrets (nothing is written)."""
    if not ACTIVE:
        return False
    try:
        doc = {
            "url": url, "fingerprint": fingerprint, "auto": auto,
            "token": base64.b64encode(_crypt(token.encode(), True)).decode(),
            "key": base64.b64encode(_crypt(key.encode(), True)).decode(),
        }
        os.makedirs(os.path.dirname(FILE), exist_ok=True)
        tmp = FILE + ".tmp"
        with open(tmp, "w", encoding="utf-8") as f:
            json.dump(doc, f)
        os.replace(tmp, FILE)
        return True
    except (OSError, ValueError):
        log.exception("the Connect link could not be saved")
        return False


def load() -> dict | None:
    """The stored link as {url, token, key, fingerprint, auto}, or None (nothing stored, another
    Windows account, or a damaged file)."""
    if not ACTIVE or not os.path.isfile(FILE):
        return None
    try:
        with open(FILE, encoding="utf-8") as f:
            doc = json.load(f)
        return {
            "url": str(doc["url"]), "fingerprint": str(doc.get("fingerprint") or ""), "auto": bool(doc.get("auto")),
            "token": _crypt(base64.b64decode(doc["token"]), False).decode(),
            "key": _crypt(base64.b64decode(doc["key"]), False).decode(),
        }
    except (OSError, ValueError, KeyError, TypeError):
        log.warning("the stored Connect link could not be read; link again")
        return None


def clear():
    try:
        os.remove(FILE)
    except FileNotFoundError:
        pass
    except OSError:
        log.exception("the stored Connect link could not be removed")
