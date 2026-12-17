' Starts OpenPrintTag PC as an app window, without a console window.
' First run (no Python environment yet): falls back to start.bat so the setup is visible.
Set fso = CreateObject("Scripting.FileSystemObject")
Set sh = CreateObject("WScript.Shell")
dir = fso.GetParentFolderName(WScript.ScriptFullName)
sh.CurrentDirectory = dir
pyw = sh.ExpandEnvironmentStrings("%LOCALAPPDATA%") & "\OpenPrintTagPC\venv\Scripts\pythonw.exe"
q = Chr(34)
If fso.FileExists(pyw) Then
  sh.Run q & pyw & q & " run.py --window", 0, False
Else
  sh.Run "cmd /c " & q & q & dir & "\start.bat" & q & " --window" & q, 1, False
End If
