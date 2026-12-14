"""The local server answers only its own page (Host, Origin, Content-Type). No Flipper needed."""

import asyncio
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))

from aiohttp.test_utils import TestClient, TestServer  # noqa: E402

from opt_pc import server  # noqa: E402


def test_local_only():
    async def run():
        client = TestClient(TestServer(server.make_app()))
        await client.start_server()
        try:
            port = client.port
            out = {}
            r = await client.get("/api/status")
            out["own"] = r.status
            r = await client.get("/api/status", headers={"Host": f"evil.example:{port}"})
            out["rebound"] = r.status
            r = await client.post("/api/new", json={}, headers={"Origin": f"http://127.0.0.1:{port}"})
            out["own_origin"] = r.status
            r = await client.post("/api/new", json={}, headers={"Origin": "http://evil.example"})
            out["other_origin"] = r.status
            r = await client.post("/api/new", data="{}", headers={"Content-Type": "text/plain"})
            out["text_plain"] = r.status
            r = await client.post("/api/import?name=x.bin", data=b"\x00" * 8,
                                  headers={"Content-Type": "application/octet-stream"})
            out["import"] = r.status
            return out
        finally:
            await client.close()

    out = asyncio.run(run())
    assert out == {"own": 200, "rebound": 403, "own_origin": 200, "other_origin": 403,
                   "text_plain": 415, "import": 200}
