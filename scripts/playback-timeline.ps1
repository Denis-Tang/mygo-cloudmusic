# Merge playback decisions and Windows audio endpoint changes around an incident.
# Read-only: do not export raw event XML, device identifiers or arbitrary app log lines.
param(
    [datetime]$At = (Get-Date),
    [ValidateRange(1, 86400)][int]$Seconds = 120,
    [string]$LogDir = (Join-Path $env:APPDATA 'MyGo 云音乐/logs')
)

$start = $At.AddSeconds(-$Seconds)
$end = $At.AddSeconds($Seconds)
$channel = 'Microsoft-Windows-Audio/Operational'
$rows = & {
    # The app can stay open across midnight and continue writing to its startup log.
    foreach ($file in Get-ChildItem -LiteralPath $LogDir -Filter 'app-*.log' -File -ErrorAction Stop) {
        if ($file.LastWriteTime -lt $start) { continue }
        $hits = Select-String -LiteralPath $file.FullName -Encoding utf8 -Pattern ' (playback pid=|start pid=|ERROR play \d+ .*暂不支持平台返回的音频格式：)' -ErrorAction Stop
        foreach ($hit in $hits) {
            if ($hit.Line -cnotmatch '^(\d{4}/\d\d/\d\d \d\d:\d\d:\d\d\.\d{6}) (?:ERROR )?(.+)$') { continue }
            $time = [datetime]::ParseExact($Matches[1], 'yyyy/MM/dd HH:mm:ss.ffffff', [cultureinfo]::InvariantCulture)
            if ($time -lt $start -or $time -gt $end) { continue }
            $message = $Matches[2]
            if ($message -cmatch '^playback pid=\d+ gen=\d+ (?:id=-?\d+ )?event=[a-z-]+ ') {
                $detail = $message.Substring(9)
            } elseif ($message -cmatch '^play (-?\d+) \(.*\): 暂不支持平台返回的音频格式：(mp4|m4a)$') {
                $detail = "id=$($Matches[1]) event=legacy-rejected format=$($Matches[2])"
            } elseif ($message -cmatch '^start pid=\d+$') {
                $detail = $message
            } else { continue }
            [pscustomobject]@{ Time = $time; Source = 'app'; Detail = $detail }
        }
    }
    try {
        $events = Get-WinEvent -FilterHashtable @{LogName=$channel; Id=65; StartTime=$start; EndTime=$end} -ErrorAction Stop
        foreach ($event in $events) {
            $data = ([xml]$event.ToXml()).Event.EventData.Data
            $flow = ($data | Where-Object Name -eq 'flow').'#text'
            $state = ($data | Where-Object Name -eq 'NewState').'#text'
            $kind = switch ($flow) { '0' { 'output' } '1' { 'input' } default { 'unknown' } }
            $status = switch ($state) { '1' { 'active' } '2' { 'disabled' } '4' { 'not-present' } '8' { 'unplugged' } default { 'unknown' } }
            [pscustomobject]@{ Time = $event.TimeCreated; Source = 'Windows'; Detail = "endpoint=$kind state=$status" }
        }
    } catch {
        if ($_.FullyQualifiedErrorId -notlike 'NoMatchingEventsFound*') { Write-Warning "Cannot query $channel ($($_.FullyQualifiedErrorId))" }
    }
}
$rows | Sort-Object Time | ForEach-Object { '{0:yyyy-MM-dd HH:mm:ss.ffffff} {1} {2}' -f $_.Time, $_.Source, $_.Detail }
