"""Connecting over Bluetooth is retried: Windows often times out on the first attempt."""

import asyncio
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))

import bleak  # noqa: E402

from opt_pc import flipper  # noqa: E402


class FakeClient:
    failures = 0  # connects that time out before one works
    connects = 0
    disconnects = 0

    def __init__(self, target, disconnected_callback=None):
        self.target = target

    async def connect(self, timeout):
        type(self).connects += 1
        if type(self).connects <= type(self).failures:
            raise asyncio.TimeoutError()

    async def disconnect(self):
        type(self).disconnects += 1


def _transport(monkeypatch, failures):
    FakeClient.failures, FakeClient.connects, FakeClient.disconnects = failures, 0, 0

    async def find(address, timeout):
        return None  # not seen in the lookup: the address is tried anyway

    async def setup(self):
        pass

    monkeypatch.setattr(bleak, "BleakClient", FakeClient)
    monkeypatch.setattr(bleak.BleakScanner, "find_device_by_address", staticmethod(find))
    monkeypatch.setattr(flipper.BleTransport, "_setup", setup)
    real_sleep = asyncio.sleep
    monkeypatch.setattr(asyncio, "sleep", lambda _s: real_sleep(0))  # no waiting between attempts
    return flipper.BleTransport("80:E1:26:72:5A:DE")


def test_a_timeout_on_the_first_attempts_is_retried(monkeypatch):
    t = _transport(monkeypatch, failures=2)
    asyncio.run(t.open())
    assert FakeClient.connects == 3 and t.client is not None


def test_it_gives_up_with_the_pairing_hint_after_the_last_attempt(monkeypatch):
    t = _transport(monkeypatch, failures=99)
    with pytest.raises(ConnectionError) as e:
        asyncio.run(t.open())
    assert FakeClient.connects == flipper.BLE_ATTEMPTS
    assert "TimeoutError" in str(e.value) and t.client is None
