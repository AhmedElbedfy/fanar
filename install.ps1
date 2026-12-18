# Installs or updates Fanar for this Windows user. No admin rights needed.
#   irm https://raw.githubusercontent.com/AhmedElbedfy/fanar/main/install.ps1 | iex
# It downloads the newest fanar.exe from the GitHub releases, checks its
# SHA-256, puts it in %LOCALAPPDATA%\Programs\Fanar, adds a Start menu
# shortcut and starts it. Your maps in the data folder beside it are kept.

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$repo = 'AhmedElbedfy/fanar'
$dir = Join-Path $env:LOCALAPPDATA 'Programs\Fanar'
$exe = Join-Path $dir 'fanar.exe'

if (Get-Process -Name fanar -ErrorAction SilentlyContinue) {
    Write-Host 'Fanar is running. Right-click the lighthouse near the clock, choose "Quit and stop monitoring", then run this again.' -ForegroundColor Yellow
    return
}

Write-Host 'Finding the newest Fanar release...'
$rel = Invoke-RestMethod "https://api.github.com/repos/$repo/releases/latest" -Headers @{ 'User-Agent' = 'fanar-install' }
$bin = $rel.assets | Where-Object name -eq 'fanar.exe'
$sum = $rel.assets | Where-Object name -eq 'fanar.exe.sha256'
if (-not $bin -or -not $sum) { throw "Release $($rel.tag_name) has no fanar.exe." }

$tmp = Join-Path ([IO.Path]::GetTempPath()) ('fanar-' + [Guid]::NewGuid().ToString('N'))
try {
    Write-Host "Downloading Fanar $($rel.tag_name)..."
    Invoke-WebRequest $bin.browser_download_url -OutFile "$tmp.exe" -UseBasicParsing
    Invoke-WebRequest $sum.browser_download_url -OutFile "$tmp.sha256" -UseBasicParsing
    $want = (Get-Content -Raw "$tmp.sha256").Trim().Split(' ')[0].ToLower()
    $got = (Get-FileHash "$tmp.exe" -Algorithm SHA256).Hash.ToLower()
    if ($want -ne $got) { throw 'The download does not match its SHA-256 checksum, so nothing was installed.' }

    New-Item -ItemType Directory -Force -Path $dir | Out-Null
    Move-Item -Force "$tmp.exe" $exe
} finally {
    Remove-Item -Force -ErrorAction SilentlyContinue "$tmp.exe", "$tmp.sha256"
}

$lnk = Join-Path ([Environment]::GetFolderPath('Programs')) 'Fanar.lnk'
$sh = (New-Object -ComObject WScript.Shell).CreateShortcut($lnk)
$sh.TargetPath = $exe
$sh.WorkingDirectory = $dir
$sh.Description = 'Fanar network monitor'
$sh.Save()

Write-Host "Installed in $dir" -ForegroundColor Green
Start-Process $exe
