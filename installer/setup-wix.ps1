# Installs the WiX Toolset command line and the three extensions the Fanar
# installer uses, at fixed versions. Needs the .NET SDK (6 or newer).
#   pwsh installer/setup-wix.ps1
# WiX 5 is under the Microsoft Reciprocal License. Change the version here
# only, and read its release notes first.

$ErrorActionPreference = 'Stop'
$wix = '5.0.2'

if (-not (Get-Command wix -ErrorAction SilentlyContinue) -or ((wix --version) -notlike "$wix*")) {
    dotnet tool uninstall --global wix 2>$null | Out-Null
    dotnet tool install --global wix --version $wix
    if ($LASTEXITCODE) { throw 'Installing the WiX command line failed.' }
    $tools = Join-Path $HOME '.dotnet\tools'
    if ($env:PATH -notlike "*$tools*") { $env:PATH = "$tools;$env:PATH" }
}
foreach ($ext in 'WixToolset.UI.wixext', 'WixToolset.Util.wixext', 'WixToolset.Firewall.wixext') {
    wix extension add --global "$ext/$wix"
    if ($LASTEXITCODE) { throw "Adding $ext failed." }
}
wix --version
