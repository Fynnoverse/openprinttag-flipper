"""
OpenPrintTag encode/decode on top of Prusa's reference implementation
(vendor/openprinttag: fields.py, record.py and the data/*.yaml field tables).
"""

from __future__ import annotations

import hashlib
import re
import sys
import uuid
from pathlib import Path

import yaml

from . import i18n

VENDOR = Path(__file__).resolve().parent / "vendor" / "openprinttag"
DATA = VENDOR / "data"
CONFIG = DATA / "config_nfcv.yaml"
sys.path.insert(0, str(VENDOR))

import record as opt_record  # noqa: E402  (vendored reference code)

MIME = b"application/vnd.openprinttag"
AUX_DEFAULT = 32


# ------------------------------------------------------------------ layout --


def usable_size(block_count: int, block_size: int) -> int:
    total = block_count * block_size
    if block_size == 4 and block_count == 80:
        total = 316  # ICODE SLIX2: block 79 is the counter
    total = min(total, 255 * 8)
    return total // 8 * 8


def init_image(size: int, block_size: int = 4, aux_size: int = AUX_DEFAULT) -> bytes:
    """Empty OpenPrintTag structure, byte-identical to Prusa's nfc_initialize.py (no URI record)."""
    assert size % 8 == 0 and size <= 255 * 8
    tlvh = 2
    msg_len = size - 4 - 1 - tlvh
    if msg_len > 0xFE:
        tlvh += 2
        msg_len -= 2
    hdr = 3 + len(MIME)
    payload_start = 4 + tlvh + hdr
    payload_size = msg_len - hdr
    long_rec = payload_size > 255
    if long_rec:
        hdr += 3
        payload_start += 3
        payload_size -= 3
        assert payload_size > 255
    aux_rel = payload_size - aux_size
    aux_rel -= (payload_start + aux_rel) % block_size

    out = bytearray(size)
    o = 0
    out[o : o + 4] = bytes([0xE1, 0x40, size // 8, 0x01])
    o += 4
    if tlvh == 2:
        out[o : o + 2] = bytes([0x03, msg_len])
    else:
        out[o : o + 4] = bytes([0x03, 0xFF, msg_len >> 8, msg_len & 0xFF])
    o += tlvh
    if long_rec:
        out[o : o + 6] = bytes([0xC2, len(MIME)]) + payload_size.to_bytes(4, "big")
        o += 6
    else:
        out[o : o + 3] = bytes([0xD2, len(MIME), payload_size])
        o += 3
    out[o : o + len(MIME)] = MIME
    o += len(MIME)
    assert o == payload_start

    # meta {2: aux_rel} as definite map
    meta = bytes([0xA1, 0x02]) + (bytes([aux_rel]) if aux_rel < 24 else bytes([0x18, aux_rel]) if aux_rel < 256 else bytes([0x19, aux_rel >> 8, aux_rel & 0xFF]))
    out[o : o + len(meta)] = meta
    out[o + len(meta)] = 0xA0  # empty main
    out[o + aux_rel] = 0xA0  # empty aux
    out[o + payload_size] = 0xFE
    return bytes(out)


def _record(image: bytes | bytearray) -> opt_record.Record:
    buf = image if isinstance(image, bytearray) else bytearray(image)
    return opt_record.Record(str(CONFIG), memoryview(buf))


def is_opt(image: bytes) -> bool:
    try:
        _record(image)
        return True
    except Exception:
        return False


# ------------------------------------------------------------------ decode --


def decode(image: bytes) -> dict:
    try:
        rec = _record(image)
    except Exception as e:
        blank = len(image) >= 4 and image[0] not in (0xE1, 0xE2)
        return {"ok": False, "blank": blank, "error": i18n.t("no_opt_data", details=str(e)), "error_detail": str(e)}

    result: dict = {"ok": True, "uri": rec.uri, "regions": {}}
    for name in ("main", "aux"):
        region = rec.regions.get(name)
        if region is None:
            result[name] = None
            continue
        unknown: dict = {}
        try:
            data = region.read(out_unknown_fields=unknown)
        except Exception as e:
            data = {}
            result.setdefault("decode_errors", []).append(f"{name}: {e}")
        result[name] = data
        result[f"{name}_unknown"] = unknown
        result["regions"][name] = region.info_dict()
    try:
        result["validation"] = rec.validate()
    except Exception as e:
        result["validation"] = {"errors": [str(e)], "warnings": []}
    main = result.get("main") or {}
    aux = result.get("aux") or {}
    full = main.get("actual_netto_full_weight", main.get("nominal_netto_full_weight"))
    if full is not None:
        result["remaining_weight"] = round(full - aux.get("consumed_weight", 0), 3)
    return result


# ------------------------------------------------------------------ encode --


class EncodeError(Exception):
    pass


def _clean(values: dict | None) -> dict:
    return {k: v for k, v in (values or {}).items() if v is not None and v != "" and v != []}


def _apply(region, new_values: dict):
    new_values = _clean(new_values)
    if region.is_corrupt:
        region.update(update_fields=new_values, clear=True)
        return
    old = region.read(out_unknown_fields={})
    removed = [k for k in old if k not in new_values]
    changed = {k: v for k, v in new_values.items() if old.get(k) != v}
    if changed or removed:
        region.update(update_fields=changed, remove_fields=removed)


def encode(base: bytes | None, main: dict, aux: dict | None, block_count: int = 80, block_size: int = 4) -> bytes:
    """New tag image: keeps the layout (and unknown fields) of `base` when it is an OpenPrintTag,
    otherwise formats a fresh layout for the given geometry."""
    if base is None or not is_opt(base):
        size = usable_size(block_count, block_size)
        fresh = init_image(size, block_size)
        full = bytearray(base or bytes(block_count * block_size))
        if len(full) < len(fresh):
            full.extend(bytes(len(fresh) - len(full)))
        full[: len(fresh)] = fresh
        buf = full
    else:
        buf = bytearray(base)
    rec = _record(buf)
    try:
        _apply(rec.main_region, main)
        if rec.aux_region is not None and aux is not None:
            _apply(rec.aux_region, aux)
    except AssertionError as e:
        if str(e):
            raise EncodeError(str(e))
        raise i18n.error(EncodeError, "invalid_or_too_big")
    except KeyError as e:
        raise i18n.error(EncodeError, "unknown_value", value=str(e))
    except Exception as e:
        raise EncodeError(f"{e.__class__.__name__}: {e}")
    return bytes(buf)


# ------------------------------------------------------------------- UUIDs --

NS_BRAND = uuid.UUID("5269dfb7-1559-440a-85be-aba5f3eff2d2")
NS_MATERIAL = uuid.UUID("616fc86d-7d99-4953-96c7-46d2836b9be9")
NS_PACKAGE = uuid.UUID("6f7d485e-db8d-4979-904e-a231cd6602b2")
NS_INSTANCE = uuid.UUID("31062f81-b5bd-4f86-a5f8-46367e841508")


def _uuid5(ns: uuid.UUID, data: bytes) -> str:
    h = bytearray(hashlib.sha1(ns.bytes + data).digest()[:16])
    h[6] = (h[6] & 0x0F) | 0x50
    h[8] = (h[8] & 0x3F) | 0x80
    return str(uuid.UUID(bytes=bytes(h)))


def derive_uuids(main: dict, uid: bytes | None = None) -> dict:
    """UUIDs as derived by the spec (used when the explicit fields are absent)."""
    out = {}
    brand = main.get("brand_uuid")
    if not brand and main.get("brand_name"):
        brand = _uuid5(NS_BRAND, str(main["brand_name"]).encode())
    if brand:
        out["brand_uuid"] = brand
        b = uuid.UUID(brand).bytes
        if main.get("material_name"):
            out["material_uuid"] = _uuid5(NS_MATERIAL, b + str(main["material_name"]).encode())
        if main.get("gtin"):
            out["package_uuid"] = _uuid5(NS_PACKAGE, b + str(main["gtin"]).encode())
    if uid and len(uid) == 8:
        u = uid if uid[0] == 0xE0 else bytes(reversed(uid))
        out["instance_uuid"] = _uuid5(NS_INSTANCE, u)
    return out


# ------------------------------------------------------------------ schema --


def _yaml(name: str):
    with open(DATA / name, encoding="utf-8") as f:
        return yaml.safe_load(f)


def _desc(d):
    if isinstance(d, list):
        return " ".join(str(x) for x in d)
    return d or ""


def schema() -> dict:
    """Field tables for the UI, straight from Prusa's YAML files."""

    def fields(file: str):
        out = []
        for row in _yaml(file):
            if row.get("deprecated"):
                continue
            f = {
                "key": row["key"],
                "name": row["name"],
                "type": row["type"],
                "unit": row.get("unit"),
                "category": row.get("category"),
                "required": row.get("required", False),
                "max_length": row.get("max_length"),
                "min": row.get("min"),
                "max": row.get("max"),
                "example": row.get("example"),
                "description": _desc(row.get("description")),
            }
            if "items_file" in row:
                name_field = row.get("name_field", "name")
                disp_field = row.get("display_name_field", "display_name")
                items = []
                for it in _yaml(row["items_file"]):
                    if it.get("deprecated"):
                        continue
                    items.append(
                        {
                            "key": it[row.get("index_field", "key")],
                            "name": it[name_field],
                            "label": it.get(disp_field) or it.get("display_name") or it[name_field],
                            "category": it.get("category"),
                            "description": _desc(it.get("description")),
                            "defaults": it.get("default_properties"),
                        }
                    )
                f["items"] = items
            out.append(f)
        return out

    cats = {c["name"]: c.get("display_name", c["name"]) for c in _yaml("tag_categories_enum.yaml") if "name" in c}
    return {"main": fields("main_fields.yaml"), "aux": fields("aux_fields.yaml"), "tag_categories": cats}


# --------------------------------------------------------------- .nfc file --


def parse_flipper_nfc(text: str) -> dict:
    """Flipper .nfc dump of an ISO15693 / SLIX tag."""
    def get(key):
        m = re.search(rf"^{re.escape(key)}:\s*(.+)$", text, re.M)
        return m.group(1).strip() if m else None

    data = get("Data Content")
    if not data:
        raise i18n.error(ValueError, "nfc_no_data")
    mem = bytes.fromhex(data.replace(" ", ""))
    uid = get("UID")
    bc = get("Block Count")
    bs = get("Block Size")
    return {
        "memory": mem,
        "uid": bytes.fromhex(uid.replace(" ", "")) if uid else None,
        "block_count": int(bc) if bc else len(mem) // 4,
        "block_size": int(bs, 16) if bs else 4,
    }
