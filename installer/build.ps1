# Builds the Fanar installer from a fanar.exe.
#   pwsh installer/build.ps1 -Exe fanar.exe [-Version 1.15.0] [-Out fanar.msi]
# The version defaults to the one in internal/core/version.go. Run
# installer/setup-wix.ps1 once first. Windows only: WiX uses Windows
# Installer itself to write the MSI.

param(
    [Parameter(Mandatory)] [string] $Exe,
    [string] $Version,
    [string] $Out
)
$ErrorActionPreference = 'Stop'

$repo = Split-Path -Parent $PSScriptRoot
if (-not $Version) {
    $line = Select-String -Path (Join-Path $repo 'internal\core\version.go') -Pattern 'const Version = "([0-9]+\.[0-9]+\.[0-9]+)"'
    if (-not $line) { throw 'No version in internal/core/version.go.' }
    $Version = $line.Matches[0].Groups[1].Value
}
if ($Version -notmatch '^[0-9]+\.[0-9]+\.[0-9]+$') { throw "The version $Version should look like 1.15.0." }
$Exe = (Resolve-Path $Exe).Path
if (-not $Out) { $Out = Join-Path (Get-Location) "fanar-v$Version.msi" }

wix build (Join-Path $PSScriptRoot 'fanar.wxs') -arch x64 `
    -ext WixToolset.UI.wixext -ext WixToolset.Util.wixext -ext WixToolset.Firewall.wixext `
    -d "Version=$Version" -d "Exe=$Exe" -d "RepoDir=$repo" `
    -o $Out
if ($LASTEXITCODE) { throw 'wix build failed.' }
Remove-Item -ErrorAction SilentlyContinue ([IO.Path]::ChangeExtension($Out, '.wixpdb'))
Write-Host "Built $Out"
