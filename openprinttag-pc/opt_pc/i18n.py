"""
Tiny message catalogue for texts that reach the user (errors, status lines).

The browser sends its UI language in the `X-Lang` header ("en" or "de");
everything defaults to English.
"""

from __future__ import annotations

LANGS = ("en", "de")
DEFAULT_LANG = "en"

MESSAGES: dict[str, dict[str, str]] = {
    # --- connection / transports
    "cli_no_answer": {
        "en": "Flipper CLI did not answer. Close qFlipper / lab.flipper.net and make sure the Flipper is unlocked.",
        "de": "Die Flipper-CLI antwortet nicht. qFlipper / lab.flipper.net schließen und den Flipper entsperrt lassen.",
    },
    "ble_pair_hint": {
        "en": "Bluetooth connection failed. The Flipper has to be paired once in the operating system: "
        "Windows Settings > Bluetooth & devices > Add device > Bluetooth > choose the Flipper and enter the "
        "PIN the Flipper shows. Then connect here again. "
        "If the Flipper is currently connected to your phone, disconnect it there first. (Details: {details})",
        "de": "Bluetooth-Verbindung fehlgeschlagen. Der Flipper muss einmal im Betriebssystem gekoppelt sein: "
        "Windows-Einstellungen > Bluetooth und Geräte > Gerät hinzufügen > Bluetooth > Flipper wählen und die "
        "PIN eingeben, die der Flipper anzeigt. Danach hier erneut verbinden. "
        "Ist der Flipper gerade mit dem Handy verbunden, dort erst trennen. (Details: {details})",
    },
    "flipper_disconnected": {"en": "Flipper disconnected", "de": "Flipper getrennt"},
    "not_connected": {"en": "Not connected to the Flipper", "de": "Nicht mit dem Flipper verbunden"},
    "no_port": {"en": "No COM port selected", "de": "Kein COM-Port gewählt"},
    "no_ble_device": {"en": "No Bluetooth device selected", "de": "Kein Bluetooth-Gerät gewählt"},
    "bad_type": {"en": "type must be usb or ble", "de": "type muss usb oder ble sein"},
    "timeout": {"en": "Timeout – no answer from the Flipper", "de": "Zeitüberschreitung – keine Antwort vom Flipper"},
    # --- Flipper app
    "app_locked": {
        "en": "Another app is open on the Flipper. Close it (back to the main screen) and retry.",
        "de": "Auf dem Flipper ist eine andere App geöffnet. Bitte schließen (zurück zum Hauptbildschirm) und erneut versuchen.",
    },
    "app_not_found": {"en": "App not found on the Flipper: {path}", "de": "App auf dem Flipper nicht gefunden: {path}"},
    "app_cant_start": {"en": "Could not start the app: {error}", "de": "App konnte nicht gestartet werden: {error}"},
    "app_no_pc_mode": {
        "en": "App started but did not enter PC mode (old app version?)",
        "de": "App gestartet, aber nicht im PC-Modus (alte App-Version?)",
    },
    "app_closed": {"en": "App closed right after start", "de": "App wurde direkt nach dem Start beendet"},
    "no_tag": {"en": "No tag detected (timeout)", "de": "Kein Tag erkannt (Zeitüberschreitung)"},
    # --- status lines (shown in the read/write dialog)
    "st_disconnected": {"en": "Connection lost", "de": "Verbindung getrennt"},
    "st_connected": {"en": "connected", "de": "verbunden"},
    "st_hold_tag": {"en": "Hold the tag to the Flipper…", "de": "Tag an den Flipper halten…"},
    "st_read": {"en": "Tag read", "de": "Tag gelesen"},
    "st_written": {"en": "Written", "de": "Geschrieben"},
    "st_cancelled": {"en": "cancelled", "de": "abgebrochen"},
    # --- other readers (docs/multi-reader/)
    "reader_off": {
        "en": "Other readers are off. Allow a serial port with --reader-port or OPENPRINTTAG_READER_PORTS.",
        "de": "Andere Leser sind aus. Einen seriellen Port mit --reader-port oder OPENPRINTTAG_READER_PORTS freigeben.",
    },
    "reader_not_allowed": {
        "en": "This port is not on the list of allowed reader ports.",
        "de": "Dieser Port steht nicht auf der Liste der freigegebenen Leser-Ports.",
    },
    "reader_not_listed": {
        "en": "The port {port} is not present. Is the reader plugged in?",
        "de": "Der Port {port} ist nicht vorhanden. Ist der Leser angeschlossen?",
    },
    "reader_is_flipper": {
        "en": "{port} is a Flipper. Connect it as USB, not as another reader.",
        "de": "{port} ist ein Flipper. Ihn als USB verbinden, nicht als anderen Leser.",
    },
    "reader_open_failed": {
        "en": "Could not open the port {port}: {details}",
        "de": "Der Port {port} ließ sich nicht öffnen: {details}",
    },
    "reader_handshake": {
        "en": "The device on {port} did not answer like a reader (INFO): {details}",
        "de": "Das Gerät an {port} antwortete nicht wie ein Leser (INFO): {details}",
    },
    "reader_bad_tag": {
        "en": "The reader sent a tag that is larger than a tag can be, or with a layout that does not fit its size.",
        "de": "Der Leser sandte einen Tag, der größer ist als ein Tag sein kann, oder dessen Layout nicht zur Größe passt.",
    },
    "reader_cancelled": {"en": "cancelled", "de": "abgebrochen"},
    # --- codec
    "invalid_or_too_big": {
        "en": "Invalid value or data too large for the region",
        "de": "Wert ungültig oder Daten zu groß für den Bereich",
    },
    "unknown_value": {"en": "Unknown value {value}", "de": "Unbekannter Wert {value}"},
    "nfc_no_data": {
        "en": "No 'Data Content' line (not an ISO15693 dump?)",
        "de": "Keine 'Data Content'-Zeile (kein ISO15693-Dump?)",
    },
    "no_opt_data": {"en": "No OpenPrintTag data: {details}", "de": "Keine OpenPrintTag-Daten: {details}"},
}


def pick_lang(value: str | None) -> str:
    """Language from an `X-Lang` header value; anything unknown means English."""
    v = (value or "").strip().lower()[:2]
    return v if v in LANGS else DEFAULT_LANG


def t(key: str, lang: str = DEFAULT_LANG, **params) -> str:
    texts = MESSAGES[key]
    return texts.get(lang, texts[DEFAULT_LANG]).format(**params)


class Msg:
    """A message that is rendered in the requester's language later."""

    def __init__(self, key: str, **params):
        self.key = key
        self.params = params

    def render(self, lang: str = DEFAULT_LANG) -> str:
        return t(self.key, lang, **self.params)

    def __str__(self):
        return self.render()


def error(cls: type[Exception], key: str, **params) -> Exception:
    """Exception of `cls` with an English text and the message attached for translation."""
    e = cls(t(key, DEFAULT_LANG, **params))
    e.i18n_msg = Msg(key, **params)
    return e


def render(value, lang: str = DEFAULT_LANG) -> str:
    """Text for a Msg, an exception (translated when it carries a Msg) or a plain string."""
    if isinstance(value, Msg):
        return value.render(lang)
    if isinstance(value, BaseException):
        m = getattr(value, "i18n_msg", None)
        return m.render(lang) if isinstance(m, Msg) else str(value)
    return "" if value is None else str(value)
