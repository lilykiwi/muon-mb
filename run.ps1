# starts muon. the audio dlls still come from msys2 for now
$env:Path = "C:\msys64\ucrt64\bin;$env:Path"
Start-Process "$PSScriptRoot\build\bin\muon.exe"
