@echo off
rem Creates a desktop shortcut "OpenPrintTag PC" that starts the app as its own window.
rem Legt eine Desktop-Verknuepfung "OpenPrintTag PC" an, die die App als eigenes Fenster startet.
set "HERE=%~dp0"
powershell -NoProfile -ExecutionPolicy Bypass -Command "$s=(New-Object -ComObject WScript.Shell).CreateShortcut([Environment]::GetFolderPath('Desktop')+'\OpenPrintTag PC.lnk'); $s.TargetPath=$env:SystemRoot+'\System32\wscript.exe'; $s.Arguments='\"'+$env:HERE+'OpenPrintTag.vbs\"'; $s.WorkingDirectory=$env:HERE; $s.Description='OpenPrintTag PC'; $s.IconLocation=$env:SystemRoot+'\System32\shell32.dll,13'; $s.Save()" && echo Shortcut created on the desktop / Verknuepfung auf dem Desktop angelegt.
pause
