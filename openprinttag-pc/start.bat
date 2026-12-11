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
"%VENV%\Scripts\python.exe" run.py %*
