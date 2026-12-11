@echo off
rem OpenPrintTag PC starten (legt beim ersten Mal die Python-Umgebung an).
rem Die Umgebung liegt bewusst unter einem kurzen Pfad: Windows laedt DLLs
rem (z. B. fuer Bluetooth/WinRT) nicht aus Pfaden ueber 260 Zeichen.
cd /d "%~dp0"
set "VENV=%LOCALAPPDATA%\OpenPrintTagPC\venv"
if not exist "%VENV%\Scripts\python.exe" (
  echo Lege Python-Umgebung an...
  py -3 -m venv "%VENV%" || python -m venv "%VENV%" || (echo Python 3.10+ wird benoetigt & pause & exit /b 1)
  "%VENV%\Scripts\python.exe" -m pip install -q -r requirements.txt || (pause & exit /b 1)
)
"%VENV%\Scripts\python.exe" run.py %*
