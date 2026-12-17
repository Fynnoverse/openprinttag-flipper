"""Errors of the reader layers (see docs/multi-reader/TAG-LAYER.md)."""


class ReaderError(Exception):
    """A read or write failed; the text is for the person using the page."""


class NoTagError(ReaderError):
    """No tag came into the field in time."""


class TransportError(Exception):
    """The link to the tag failed (no answer, CRC error, collision); may be retried."""


class NoResponse(TransportError):
    """Nothing answered within the timeout (no tag, or the tag was silent)."""


class LinkError(TransportError):
    """CRC error, collision, RF error or a busy reader."""


class TagError(Exception):
    """The tag answered with the error flag; never retried."""

    def __init__(self, code: int):
        super().__init__(f"tag error 0x{code:02X}")
        self.code = code
