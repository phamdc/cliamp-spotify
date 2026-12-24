@echo off
setlocal
cd /d "%~dp0"

echo Downloading latest cliamp-spotify.exe from GitHub Releases...
powershell -NoProfile -ExecutionPolicy Bypass -Command ^
  "$ErrorActionPreference = 'Stop';" ^
  "$origin = (git remote get-url origin).Trim() -replace '\.git$', '';" ^
  "$url = $origin + '/releases/download/latest-spotify/cliamp-spotify.exe';" ^
  "$tmp = Join-Path $PWD 'cliamp-spotify.exe.tmp';" ^
  "$dst = Join-Path $PWD 'cliamp-spotify.exe';" ^
  "Invoke-WebRequest -Uri $url -OutFile $tmp;" ^
  "if (Test-Path $dst) { Remove-Item -Force $dst };" ^
  "Move-Item -Force $tmp $dst;" ^
  "Write-Host ('Updated: ' + $dst) -ForegroundColor Green"

if errorlevel 1 (
  echo.
  echo Update failed. Make sure cliamp-spotify.exe is closed and try again.
)
echo.
pause
