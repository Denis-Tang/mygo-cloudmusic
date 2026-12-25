# Run on Windows, where the native home window is part of the gate.
# -BuildTest makes a local, unsigned test build only after all checks pass.
[CmdletBinding()]
param([switch]$Patched, [switch]$BuildTest)
$ErrorActionPreference = 'Stop'
if (-not $IsWindows) { throw 'Run this gate with PowerShell 7 on Windows.' }
Set-Location (Join-Path $PSScriptRoot '..')
$env:CGO_ENABLED = '0'
Remove-Item Env:LIVE, Env:NM_TEST_WIN_PREVIEW_HELPER, Env:NM_TEST_HOME_COVERS -ErrorAction SilentlyContinue

# Explicit passes matter: go test also succeeds for an empty selection or a skipped test.
$required = @(
    'TestHomeArtSettles', 'TestHomeIdleFrameBudget', 'TestWindowsHomeArtSettles',
    'TestArtCacheEvictsOverflowLRU', 'TestArtCacheKeepsCoversWhileIdle',
    'TestSidebarSearchFieldHoverBreathAndSettle', 'TestSidebarPlaylistCollapse',
    'TestNowPlayingTimerBudget', 'TestNowPlayingFrameBudget',
    'TestNowPlayingStylesIdleFrameBudget', 'TestNowPlayingStyleSwitcherLivesOnlyInAppearance',
    'TestNowPlayingStyleSwitchPlacesLyric', 'TestNowPlayingStyleSwitchLeavesLyricsPane',
    'TestNowPlayingStylesCoreInteractions', 'TestNowPlayingStylesCompactAndModes',
    'TestAppearanceDialogSelectsNowPlayingStyle', 'TestNowPlayingStreamSpec',
    'TestTypographyNoFractionalStaticFontSizeGate', 'TestTypographyProseMeasureAndInlineCodeGate',
    'TestTypographyCommentHierarchyGate', 'TestNowPlayingStyleOwnershipGate',
    'TestSyncDropsDeletedPlaylist', 'TestSyncRefreshesOpenPlaylist',
    'TestSyncKeepsWhatIsNewer', 'TestNewSitePlaylistComesFirst',
    'TestAppearanceIconAndAccent', 'TestSettingsIconMigrationPreservesLaterChoice',
    'TestAccentContrast', 'TestWindowsAppIconPreservesEdgeAlpha',
    'TestUpdateWindowResponses', 'TestReleaseAnnouncement', 'TestAnnouncementTone',
    'TestRestoreWaitsForStartup', 'TestRestoreSessionWaitsForAccountAndLibrary',
    'TestPausedMediaCommands', 'TestSongURLMP4',
    'TestCachedMP4', 'TestNetEaseMP4Fallback', 'TestPlaybackDropsReorderedLoads'
)
$run = '^(' + ($required -join '|') + ')$'
$required += 'TestHomeArtSettles/256', 'TestHomeArtSettles/257', 'TestHomeArtSettles/260'
$passed = @{}
$go = @('test')
if ($Patched) { $go = @('run', './scripts/gpu', 'test') }
& go @go -count=1 -json -run $run ./internal/announcement ./internal/app ./internal/netease ./internal/player | ForEach-Object {
    $event = $_ | ConvertFrom-Json
    if ($event.Action -eq 'pass' -and $event.Test) { $passed[$event.Test] = $true }
    if ($event.Action -eq 'output' -and $event.Output -notmatch '^=== (RUN|PAUSE|CONT)') {
        Write-Host -NoNewline $event.Output
    }
}
if ($LASTEXITCODE -ne 0) { throw 'Quality gate failed. No build was started.' }
$missing = @($required | Where-Object { -not $passed.ContainsKey($_) })
if ($missing.Count) { throw "Required checks skipped or missing: $($missing -join ', ')" }
Write-Host "Quality gate passed: $($required.Count)/$($required.Count)"
if (-not $BuildTest) { return }

& go tool mygo vet .
if ($LASTEXITCODE -ne 0) { throw 'MyGo vet failed.' }
& go @go ./internal/... -count=1
if ($LASTEXITCODE -ne 0) { throw 'Internal tests failed.' }
$version = (Get-Content -LiteralPath mygo.json -Raw | ConvertFrom-Json).version
$out = "build/test-$version-$(Get-Date -Format 'yyyyMMdd-HHmmss')"
if (Test-Path -LiteralPath $out) { throw "Already exists: $out" }
Remove-Item Env:MYGO_UPDATER_PRIVATE_KEY -ErrorAction SilentlyContinue
$builder = if ($Patched) { 'run', './scripts/gpu', 'build' } else { 'tool', 'mygo', 'build' }
& go @builder -platform windows/amd64 -o $out
if ($LASTEXITCODE -ne 0) { throw 'Test build failed.' }
$exe = Join-Path $out 'windows-amd64/MyGo 云音乐.exe'
foreach ($file in @($exe, (Join-Path $out 'windows-amd64/icon.png'), (Join-Path $out "windows-amd64/mygo-cloudmusic-setup-$version-amd64.exe"))) {
    if ((Get-Item -LiteralPath $file).Length -eq 0) { throw "Empty artifact: $file" }
}
Write-Host "Test executable: $((Resolve-Path -LiteralPath $exe).Path)"
