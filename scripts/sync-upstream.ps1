# 1-click updater for cliamp-spotify:
# - Inside the git repo: syncs & rebases spotify-layout onto upstream/main, pushes to
#   trigger GitHub Actions, waits for the new build, then downloads cliamp-spotify.exe.
# - Outside the git repo (standalone folder): checks Release metadata first and only
#   downloads cliamp-spotify.exe when a newer build is available.
$ErrorActionPreference = "Stop"

Set-Location -Path $PSScriptRoot

$defaultRepo = "phamdc/cliamp-spotify"
$hostName = "github.com"

$inGitRepo = $false
if (Get-Command git -ErrorAction SilentlyContinue) {
    $gitCheck = (& git rev-parse --is-inside-work-tree 2>$null)
    if ($LASTEXITCODE -eq 0 -and ("$gitCheck").Trim() -eq "true") {
        $inGitRepo = $true
    }
}

$repoPath = $defaultRepo
if ($inGitRepo) {
    $rawOrigin = (& git remote get-url origin 2>$null)
    if ($LASTEXITCODE -eq 0 -and $rawOrigin) {
        $originClean = ("$rawOrigin").Trim() -replace '\.git$', ''
        try {
            $uri = [System.Uri]$originClean
            $hostName = $uri.Host
            $repoPath = $uri.AbsolutePath.Trim('/')
        } catch {
            $repoPath = $defaultRepo
        }
    }
}

$scheme = "https"
$repoBase = "${scheme}://${hostName}/${repoPath}"
$apiUrl = "${scheme}://api.${hostName}/repos/${repoPath}/releases/tags/latest-spotify"

function Get-ReleaseAsset {
    try {
        $rel = Invoke-RestMethod -Uri $apiUrl -Headers @{ "User-Agent" = "cliamp-spotify-updater" } -ErrorAction Stop
        return ($rel.assets | Where-Object { $_.name -eq "cliamp-spotify.exe" } | Select-Object -First 1)
    } catch {
        return $null
    }
}

$asset = Get-ReleaseAsset
$oldUpdatedAt = if ($asset) { [string]$asset.updated_at } else { "" }
$needWait = $false

if ($inGitRepo) {
    $branch = ("$(& git rev-parse --abbrev-ref HEAD 2>$null)").Trim()
    if ($branch -and $branch -ne "spotify-layout") {
        Write-Host "Switching to branch 'spotify-layout'..." -ForegroundColor Cyan
        & git checkout spotify-layout
        if ($LASTEXITCODE -ne 0) { exit 1 }
    }

    $dirty = (& git status --porcelain --untracked-files=no)
    if ($dirty) {
        Write-Host "Working tree has uncommitted changes. Commit or stash them first:" -ForegroundColor Yellow
        Write-Host $dirty
        exit 1
    }

    Write-Host "Checking upstream for new updates..." -ForegroundColor Cyan
    & git fetch upstream main --tags
    if ($LASTEXITCODE -ne 0) { exit 1 }

    $behindRaw = ("$(& git rev-list --count HEAD..upstream/main 2>$null)").Trim()
    $behind = 0
    [void][int]::TryParse($behindRaw, [ref]$behind)

    if ($behind -gt 0) {
        Write-Host "Found $behind new commit(s) from upstream/main. Rebasing spotify-layout..." -ForegroundColor Cyan
        & git rebase upstream/main
        if ($LASTEXITCODE -ne 0) {
            Write-Host ""
            Write-Host "Rebase hit a merge conflict. Resolve the conflicted files, then run:" -ForegroundColor Yellow
            Write-Host "  git add <files>"
            Write-Host "  git rebase --continue"
            Write-Host "  git push --force-with-lease origin spotify-layout"
            Write-Host "Or abort with: git rebase --abort"
            exit 1
        }

        Write-Host "Pushing updated branch to GitHub to trigger build..." -ForegroundColor Cyan
        & git push --force-with-lease origin spotify-layout
        if ($LASTEXITCODE -ne 0) { exit 1 }
        $needWait = $true
    } else {
        Write-Host "Branch is already up to date with upstream/main." -ForegroundColor Green
        if (-not $oldUpdatedAt) {
            $needWait = $true
        }
    }
} else {
    Write-Host "Checking latest Release..." -ForegroundColor Cyan
}

if ($needWait) {
    Write-Host "Waiting for GitHub Actions to finish building cliamp-spotify.exe (usually ~3-4 min)..." -ForegroundColor Cyan
    $maxSeconds = 600
    $elapsed = 0
    $step = 15
    while ($elapsed -lt $maxSeconds) {
        Start-Sleep -Seconds $step
        $elapsed += $step
        $curAsset = Get-ReleaseAsset
        $curUpdatedAt = if ($curAsset) { [string]$curAsset.updated_at } else { "" }
        if ($curUpdatedAt -and $curUpdatedAt -ne $oldUpdatedAt) {
            $asset = $curAsset
            Write-Host "New build is ready on GitHub Releases!" -ForegroundColor Green
            break
        }
        $mins = [math]::Floor($elapsed / 60)
        $secs = $elapsed % 60
        Write-Host ("  Still building... ({0}m {1:00}s)" -f $mins, $secs) -ForegroundColor DarkGray
    }
    if ($elapsed -ge $maxSeconds) {
        Write-Host "Timed out waiting for GitHub Actions. Check: $repoBase/actions" -ForegroundColor Yellow
        exit 1
    }
}

if (-not $asset) {
    Write-Host "Could not find cliamp-spotify.exe in Release 'latest-spotify'. Check: $repoBase/releases" -ForegroundColor Yellow
    exit 1
}

$dst = Join-Path $PSScriptRoot "cliamp-spotify.exe"
$remoteTime = [DateTime]::Parse($asset.updated_at).ToUniversalTime()

if (Test-Path $dst) {
    $local = Get-Item $dst
    if ($local.Length -eq $asset.size -and [Math]::Abs(($local.LastWriteTimeUtc - $remoteTime).TotalSeconds) -lt 2) {
        Write-Host ("cliamp-spotify.exe is already up to date! ({0})" -f $remoteTime.ToLocalTime().ToString("yyyy-MM-dd HH:mm")) -ForegroundColor Green
        exit 0
    }
}

$running = Get-Process -Name "cliamp-spotify" -ErrorAction SilentlyContinue
if ($running) {
    Write-Host "cliamp-spotify.exe is currently running. Please close it, then press Enter to continue..." -ForegroundColor Yellow
    Read-Host | Out-Null
}

$tmp = Join-Path $PSScriptRoot "cliamp-spotify.exe.tmp"

Write-Host "New version found! Downloading cliamp-spotify.exe..." -ForegroundColor Cyan
Invoke-WebRequest -Uri $asset.browser_download_url -OutFile $tmp
if (Test-Path $dst) { Remove-Item -Force $dst }
Move-Item -Force $tmp $dst
(Get-Item $dst).LastWriteTimeUtc = $remoteTime

Write-Host ""
Write-Host "All done! Updated: $dst" -ForegroundColor Green
