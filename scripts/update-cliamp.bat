@echo off
setlocal
cd /d "%~dp0"

if exist "%~dp0sync-upstream.ps1" (
    powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0sync-upstream.ps1"
) else (
    powershell -NoProfile -ExecutionPolicy Bypass -Command ^
      "$ErrorActionPreference = 'Stop';" ^
      "$repo = 'phamdc/cliamp-spotify';" ^
      "$api = 'https://' + 'api.github.com/repos/' + $repo + '/releases/tags/latest-spotify';" ^
      "$dst = Join-Path $PWD 'cliamp-spotify.exe';" ^
      "Write-Host 'Checking latest release...' -ForegroundColor Cyan;" ^
      "$rel = Invoke-RestMethod -Uri $api -Headers @{ 'User-Agent' = 'cliamp-spotify-updater' };" ^
      "$asset = $rel.assets | Where-Object { $_.name -eq 'cliamp-spotify.exe' } | Select-Object -First 1;" ^
      "if (-not $asset) { throw 'cliamp-spotify.exe not found in latest-spotify release.' };" ^
      "$remoteTime = [DateTime]::Parse($asset.updated_at).ToUniversalTime();" ^
      "if (Test-Path $dst) {" ^
      "  $local = Get-Item $dst;" ^
      "  if ($local.Length -eq $asset.size -and [Math]::Abs(($local.LastWriteTimeUtc - $remoteTime).TotalSeconds) -lt 2) {" ^
      "    Write-Host ('Already up to date! (' + $remoteTime.ToLocalTime().ToString('yyyy-MM-dd HH:mm') + ')') -ForegroundColor Green;" ^
      "    exit 0" ^
      "  }" ^
      "};" ^
      "$running = Get-Process -Name 'cliamp-spotify' -ErrorAction SilentlyContinue;" ^
      "if ($running) { Write-Host 'cliamp-spotify.exe is running. Close it, then press Enter...' -ForegroundColor Yellow; Read-Host | Out-Null };" ^
      "$tmp = Join-Path $PWD 'cliamp-spotify.exe.tmp';" ^
      "Write-Host 'New version found! Downloading cliamp-spotify.exe...' -ForegroundColor Cyan;" ^
      "Invoke-WebRequest -Uri $asset.browser_download_url -OutFile $tmp;" ^
      "if (Test-Path $dst) { Remove-Item -Force $dst };" ^
      "Move-Item -Force $tmp $dst;" ^
      "(Get-Item $dst).LastWriteTimeUtc = $remoteTime;" ^
      "Write-Host ('All done! Updated: ' + $dst) -ForegroundColor Green"
)

echo.
pause
