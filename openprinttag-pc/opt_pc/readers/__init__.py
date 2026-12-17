"""Reader-independent tag access (draft, see docs/multi-reader/)."""

from . import frames
from .errors import LinkError, NoResponse, NoTagError, ReaderError, TagError, TransportError
from .layer import TagData, TagLayer, Transceiver, WriteResult
from .serialproto import ByteStream, FrameDecoder, SerialTransceiver, crc16, encode_frame

__all__ = [
    "frames",
    "LinkError",
    "NoResponse",
    "NoTagError",
    "ReaderError",
    "TagError",
    "TransportError",
    "TagData",
    "TagLayer",
    "Transceiver",
    "WriteResult",
    "ByteStream",
    "FrameDecoder",
    "SerialTransceiver",
    "crc16",
    "encode_frame",
]
