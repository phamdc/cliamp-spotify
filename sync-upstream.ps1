# Sync this fork's spotify-layout branch with upstream bjarneo/cliamp
# and push to origin so GitHub Actions builds a fresh Windows cliamp.exe.
$ErrorActionPreference = "Stop"

$branch = (git rev-parse --abbrev-ref HEAD).Trim()
if ($branch -ne "spotify-layout") {
    Write-Host "Switching to branch 'spotify-layout'..." -ForegroundColor Cyan
    git checkout spotify-layout
}

$dirty = git status --porcelain --untracked-files=no
if ($dirty) {
    Write-Host "Working tree has uncommitted changes. Commit or stash them first:" -ForegroundColor Yellow
    Write-Host $dirty
    exit 1
}

Write-Host "Fetching latest commits from upstream..." -ForegroundColor Cyan
git fetch upstream --tags

$behind = [int](git rev-list --count HEAD..upstream/main)
if ($behind -eq 0) {
    Write-Host "Already up to date with upstream/main!" -ForegroundColor Green
    exit 0
}

Write-Host "Found $behind new commit(s) from upstream/main. Rebasing spotify-layout..." -ForegroundColor Cyan
git rebase upstream/main
if ($LASTEXITCODE -ne 0) {
    Write-Host ""
    Write-Host "Rebase hit a conflict. Resolve the conflicted files, then run:" -ForegroundColor Yellow
    Write-Host "  git add <files>"
    Write-Host "  git rebase --continue"
    Write-Host "  git push --force-with-lease origin spotify-layout"
    Write-Host "Or abort with: git rebase --abort"
    exit 1
}

Write-Host "Pushing updated spotify-layout to origin..." -ForegroundColor Cyan
git push --force-with-lease origin spotify-layout

$originUrl = (git remote get-url origin).Trim() -replace '\.git$', ''
Write-Host ""
Write-Host "Done! GitHub Actions is now building your updated cliamp.exe:" -ForegroundColor Green
Write-Host "$originUrl/actions" -ForegroundColor Green
