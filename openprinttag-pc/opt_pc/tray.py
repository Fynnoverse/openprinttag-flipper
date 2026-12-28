"""
Notification-area (system tray) icon of OpenPrintTag PC, Windows only.

The app's window is only a browser window on a local server; closing it does not stop the
server. The icon shows that the server is still running, tells so when the window is closed,
and its menu opens the window again or quits the server. Plain ctypes on the Windows API, so
no extra package is needed; on other systems `Tray` does nothing.
"""

from __future__ import annotations

import ctypes
import logging
import sys
import threading
from collections import deque
from collections.abc import Callable
from pathlib import Path

log = logging.getLogger("opt_pc.tray")

ACTIVE = sys.platform == "win32"
ICON = Path(__file__).with_name("static") / "icon.ico"

if ACTIVE:
    from ctypes import wintypes as w

    WM_USER = 0x0400
    WM_TRAY = WM_USER + 1  # the icon's mouse events
    WM_NOTE = WM_USER + 2  # a balloon to show, queued from another thread
    WM_QUIT_LOOP = WM_USER + 3
    WM_COMMAND = 0x0111
    WM_DESTROY = 0x0002
    WM_LBUTTONUP = 0x0202
    WM_LBUTTONDBLCLK = 0x0203
    WM_RBUTTONUP = 0x0205
    NIM_ADD, NIM_MODIFY, NIM_DELETE = 0, 1, 2
    NIF_MESSAGE, NIF_ICON, NIF_TIP, NIF_INFO = 0x1, 0x2, 0x4, 0x10
    NIIF_INFO = 0x1
    TPM_RIGHTBUTTON = 0x0002
    MF_STRING = 0x0
    ID_OPEN, ID_QUIT = 1, 2
    LPARAM = ctypes.c_ssize_t
    WPARAM = ctypes.c_size_t
    WNDPROC = ctypes.WINFUNCTYPE(LPARAM, w.HWND, w.UINT, WPARAM, LPARAM)

    class WNDCLASS(ctypes.Structure):
        _fields_ = [
            ("style", w.UINT), ("lpfnWndProc", WNDPROC), ("cbClsExtra", ctypes.c_int),
            ("cbWndExtra", ctypes.c_int), ("hInstance", w.HINSTANCE), ("hIcon", w.HICON),
            ("hCursor", w.HANDLE), ("hbrBackground", w.HBRUSH), ("lpszMenuName", w.LPCWSTR),
            ("lpszClassName", w.LPCWSTR),
        ]

    class NOTIFYICONDATA(ctypes.Structure):
        _fields_ = [
            ("cbSize", w.DWORD), ("hWnd", w.HWND), ("uID", w.UINT), ("uFlags", w.UINT),
            ("uCallbackMessage", w.UINT), ("hIcon", w.HICON), ("szTip", w.WCHAR * 128),
            ("dwState", w.DWORD), ("dwStateMask", w.DWORD), ("szInfo", w.WCHAR * 256),
            ("uTimeout", w.UINT), ("szInfoTitle", w.WCHAR * 64), ("dwInfoFlags", w.DWORD),
            ("guidItem", ctypes.c_byte * 16), ("hBalloonIcon", w.HICON),
        ]

    user32, shell32, kernel32 = ctypes.windll.user32, ctypes.windll.shell32, ctypes.windll.kernel32
    user32.DefWindowProcW.argtypes = [w.HWND, w.UINT, WPARAM, LPARAM]
    user32.DefWindowProcW.restype = LPARAM
    user32.CreateWindowExW.argtypes = [w.DWORD, w.LPCWSTR, w.LPCWSTR, w.DWORD, ctypes.c_int, ctypes.c_int,
                                       ctypes.c_int, ctypes.c_int, w.HWND, w.HMENU, w.HINSTANCE, w.LPVOID]
    user32.CreateWindowExW.restype = w.HWND
    user32.PostMessageW.argtypes = [w.HWND, w.UINT, WPARAM, LPARAM]
    user32.AppendMenuW.argtypes = [w.HMENU, w.UINT, ctypes.c_size_t, w.LPCWSTR]
    user32.TrackPopupMenu.argtypes = [w.HMENU, w.UINT, ctypes.c_int, ctypes.c_int, ctypes.c_int, w.HWND, w.LPVOID]
    user32.SetForegroundWindow.argtypes = [w.HWND]
    user32.DestroyWindow.argtypes = [w.HWND]
    user32.DestroyMenu.argtypes = [w.HMENU]
    user32.CreatePopupMenu.restype = w.HMENU
    user32.LoadIconW.argtypes = [w.HINSTANCE, ctypes.c_void_p]
    user32.LoadIconW.restype = w.HICON
    user32.LoadImageW.argtypes = [w.HINSTANCE, w.LPCWSTR, w.UINT, ctypes.c_int, ctypes.c_int, w.UINT]
    user32.LoadImageW.restype = w.HANDLE
    shell32.Shell_NotifyIconW.argtypes = [w.DWORD, ctypes.POINTER(NOTIFYICONDATA)]
    kernel32.GetModuleHandleW.restype = w.HINSTANCE
    WNDENUMPROC = ctypes.WINFUNCTYPE(w.BOOL, w.HWND, LPARAM)
    user32.EnumWindows.argtypes = [WNDENUMPROC, LPARAM]
    user32.IsWindowVisible.argtypes = [w.HWND]
    user32.IsIconic.argtypes = [w.HWND]
    user32.ShowWindow.argtypes = [w.HWND, ctypes.c_int]
    user32.GetWindowTextW.argtypes = [w.HWND, w.LPWSTR, ctypes.c_int]
    user32.GetClassNameW.argtypes = [w.HWND, w.LPWSTR, ctypes.c_int]


def _german() -> bool:
    return ACTIVE and (kernel32.GetUserDefaultUILanguage() & 0x3FF) == 0x07  # LANG_GERMAN


TEXTS = {
    "open": ("Open window", "Fenster öffnen"),
    "quit": ("Quit OpenPrintTag PC", "OpenPrintTag PC beenden"),
    "tip": ("OpenPrintTag PC (running)", "OpenPrintTag PC (läuft)"),
    "closed_title": ("OpenPrintTag PC is still running", "OpenPrintTag PC läuft weiter"),
    "closed_text": (
        "Only the window was closed. The server keeps running (Flipper and Connect bridge stay active). "
        "Right-click this icon and choose Quit to stop it.",
        "Nur das Fenster wurde geschlossen. Der Server läuft weiter (Flipper und Connect-Bridge bleiben aktiv). "
        "Rechtsklick auf dieses Symbol und „Beenden“ stoppt ihn.",
    ),
}


def text(key: str) -> str:
    return TEXTS[key][1 if _german() else 0]


def focus_window() -> bool:
    """Bring the open app window (Edge/Chrome app mode, titled like the page) to the front; False if there is none."""
    if not ACTIVE:
        return False
    found = []

    @WNDENUMPROC
    def check(hwnd, _):
        title, cls = ctypes.create_unicode_buffer(64), ctypes.create_unicode_buffer(64)
        user32.GetWindowTextW(hwnd, title, 64)
        user32.GetClassNameW(hwnd, cls, 64)
        if title.value == "OpenPrintTag PC" and cls.value.startswith("Chrome_WidgetWin") and user32.IsWindowVisible(hwnd):
            found.append(hwnd)
        return True

    user32.EnumWindows(check, 0)
    if not found:
        return False
    if user32.IsIconic(found[0]):
        user32.ShowWindow(found[0], 9)  # SW_RESTORE
    user32.SetForegroundWindow(found[0])
    return True


def allow_focus():
    """Let the running app bring its window to the front: Windows grants that only to the program just started."""
    if ACTIVE:
        user32.AllowSetForegroundWindow(w.DWORD(-1))  # ASFW_ANY


class Tray:
    """The icon with its menu. `on_open` and `on_quit` are called from the tray's own thread."""

    def __init__(self, on_open: Callable[[], None], on_quit: Callable[[], None]):
        self._on_open, self._on_quit = on_open, on_quit
        self._hwnd = None
        self._notes: deque[tuple[str, str]] = deque()
        self._ready = threading.Event()
        self._thread: threading.Thread | None = None
        self._proc = None  # keeps the window procedure alive
        self._icon = None

    # ----------------------------------------------------------- public --

    def start(self) -> bool:
        if not ACTIVE:
            return False
        self._thread = threading.Thread(target=self._run, name="tray", daemon=True)
        self._thread.start()
        self._ready.wait(5)
        return self._hwnd is not None

    def notify(self, title: str, message: str):
        """A balloon notification next to the icon; safe from any thread."""
        if self._hwnd:
            self._notes.append((title, message))
            user32.PostMessageW(self._hwnd, WM_NOTE, 0, 0)

    def stop(self):
        if self._hwnd:
            user32.PostMessageW(self._hwnd, WM_QUIT_LOOP, 0, 0)
            if self._thread:
                self._thread.join(2)

    # ---------------------------------------------------------- private --

    def _data(self, flags: int) -> NOTIFYICONDATA:
        d = NOTIFYICONDATA()
        d.cbSize = ctypes.sizeof(NOTIFYICONDATA)
        d.hWnd, d.uID, d.uFlags = self._hwnd, 1, flags
        return d

    def _menu(self):
        menu = user32.CreatePopupMenu()
        user32.AppendMenuW(menu, MF_STRING, ID_OPEN, text("open"))
        user32.AppendMenuW(menu, MF_STRING, ID_QUIT, text("quit"))
        pt = w.POINT()
        user32.GetCursorPos(ctypes.byref(pt))
        user32.SetForegroundWindow(self._hwnd)  # else the menu stays open when clicking elsewhere
        user32.TrackPopupMenu(menu, TPM_RIGHTBUTTON, pt.x, pt.y, 0, self._hwnd, None)
        user32.PostMessageW(self._hwnd, 0, 0, 0)
        user32.DestroyMenu(menu)

    def _balloon(self):
        while self._notes:
            title, message = self._notes.popleft()
            d = self._data(NIF_INFO)
            d.szInfoTitle, d.szInfo, d.dwInfoFlags = title[:63], message[:255], NIIF_INFO
            shell32.Shell_NotifyIconW(NIM_MODIFY, ctypes.byref(d))

    def _proc_fn(self, hwnd, msg, wparam, lparam):
        try:
            if msg == WM_TRAY:
                if lparam in (WM_LBUTTONUP, WM_LBUTTONDBLCLK):
                    self._on_open()
                elif lparam == WM_RBUTTONUP:
                    self._menu()
                return 0
            if msg == WM_COMMAND:
                (self._on_open if (wparam & 0xFFFF) == ID_OPEN else self._on_quit)()
                return 0
            if msg == WM_NOTE:
                self._balloon()
                return 0
            if msg == WM_QUIT_LOOP:
                user32.DestroyWindow(hwnd)
                return 0
            if msg == WM_DESTROY:
                shell32.Shell_NotifyIconW(NIM_DELETE, ctypes.byref(self._data(0)))
                user32.PostQuitMessage(0)
                return 0
        except Exception:  # a callback must never unwind into Windows
            log.exception("tray callback failed")
        return user32.DefWindowProcW(hwnd, msg, wparam, lparam)

    def _run(self):
        try:
            self._proc = WNDPROC(self._proc_fn)
            cls = WNDCLASS()
            cls.lpfnWndProc = self._proc
            cls.hInstance = kernel32.GetModuleHandleW(None)
            cls.lpszClassName = "OpenPrintTagPCTray"
            user32.RegisterClassW(ctypes.byref(cls))
            self._hwnd = user32.CreateWindowExW(0, cls.lpszClassName, "OpenPrintTag PC", 0, 0, 0, 0, 0,
                                                None, None, cls.hInstance, None)
            if not self._hwnd:
                return
            # the app's icon in the small size of the notification area (1 = IMAGE_ICON, 0x10 = from a file)
            icon = user32.LoadImageW(None, str(ICON), 1, user32.GetSystemMetrics(49), user32.GetSystemMetrics(50), 0x10)
            if not icon:
                icon = user32.LoadIconW(None, 32512)  # the stock application icon
            self._icon = icon
            d = self._data(NIF_MESSAGE | NIF_ICON | NIF_TIP)
            d.uCallbackMessage, d.hIcon, d.szTip = WM_TRAY, icon, text("tip")
            if not shell32.Shell_NotifyIconW(NIM_ADD, ctypes.byref(d)):
                log.warning("the tray icon could not be added")
                self._hwnd = None
                return
        finally:
            self._ready.set()
        msg = w.MSG()
        while user32.GetMessageW(ctypes.byref(msg), None, 0, 0) > 0:
            user32.TranslateMessage(ctypes.byref(msg))
            user32.DispatchMessageW(ctypes.byref(msg))
        self._hwnd = None
