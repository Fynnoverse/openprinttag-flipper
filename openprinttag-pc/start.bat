@echo off
rem Starts OpenPrintTag PC (creates the Python environment on first run).
rem The environment lives under a short path on purpose: Windows does not load
rem DLLs (e.g. for Bluetooth/WinRT) from paths longer than 260 characters.
cd /d "%~dp0"
set "VENV=%LOCALAPPDATA%\OpenPrintTagPC\venv"
if not exist "%VENV%\Scripts\python.exe" (
  echo Creating the Python environment / Lege Python-Umgebung an...
  py -3 -m venv "%VENV%" || python -m venv "%VENV%" || (echo Python 3.10+ is required / Python 3.10+ wird benoetigt & pause & exit /b 1)
  "%VENV%\Scripts\python.exe" -m pip install -q -r requirements.txt || (pause & exit /b 1)
)
rem Default: run without a console window (the app opens as its own window) and let this window close.
rem "start.bat --console" keeps the console with log output (Ctrl+C stops the app).
if /i "%~1"=="--console" (
  shift
  "%VENV%\Scripts\python.exe" run.py --window %1 %2 %3 %4 %5 %6 %7 %8 %9
  exit /b
)
start "" "%VENV%\Scripts\pythonw.exe" run.py --window %*
