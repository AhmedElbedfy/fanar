# Installs, updates and removes the Fanar MSI on this Windows machine and
# checks each step. For CI (GitHub's windows-latest runner, an admin): it
# adds and removes the Fanar service, firewall rules and folders, so don't
# run it on a PC you use.
#   pwsh installer/test.ps1 -Exe fanar.exe -Msi fanar-v1.15.0.msi -Next fanar-v1.15.1.msi
# -Next is the same program built as a newer version, for the update test.

param(
    [Parameter(Mandatory)] [string] $Exe,
    [Parameter(Mandatory)] [string] $Msi,
    [Parameter(Mandatory)] [string] $Next
)
$ErrorActionPreference = 'Stop'
$Exe = (Resolve-Path $Exe).Path
$Msi = (Resolve-Path $Msi).Path
$Next = (Resolve-Path $Next).Path

$pf = Join-Path $env:ProgramFiles 'Fanar'
$data = Join-Path $env:ProgramData 'Fanar'
$menu = Join-Path $env:ProgramData 'Microsoft\Windows\Start Menu\Programs'
$shortcut = Join-Path $menu 'Fanar.lnk'
$serverLink = Join-Path $menu 'Fanar server.url'
$setupLink = Join-Path $menu 'Fanar server setup.lnk'
$logs = Join-Path (Get-Location) 'msi-logs'
New-Item -ItemType Directory -Force $logs | Out-Null
$script:n = 0

function Step($text) { Write-Host "`n== $text" -ForegroundColor Cyan }
function Check($ok, $text) {
    if (-not $ok) { throw "FAILED: $text" }
    Write-Host "  ok: $text"
}
function Msi($file, [string[]] $more, [int[]] $want = @(0, 3010)) {
    $script:n++
    $log = Join-Path $logs ("{0:00}-{1}.log" -f $script:n, [IO.Path]::GetFileNameWithoutExtension($file))
    $p = Start-Process msiexec.exe -Wait -PassThru -ArgumentList (@('/i', "`"$file`"", '/qn', '/l*v', "`"$log`"") + $more)
    Check ($want -contains $p.ExitCode) "msiexec /i $([IO.Path]::GetFileName($file)) $($more -join ' ') exited $($p.ExitCode)"
}
function Uninstall($file) {
    $script:n++
    $log = Join-Path $logs ("{0:00}-remove.log" -f $script:n)
    $p = Start-Process msiexec.exe -Wait -PassThru -ArgumentList @('/x', "`"$file`"", '/qn', '/l*v', "`"$log`"")
    Check ($p.ExitCode -in 0, 3010) "msiexec /x exited $($p.ExitCode)"
}
function Svc { Get-CimInstance Win32_Service -Filter "Name='Fanar'" }
function Rules($name) { @(Get-NetFirewallRule -ErrorAction SilentlyContinue | Where-Object DisplayName -eq $name) }
function WaitFor($what, [scriptblock] $test, $seconds = 60) {
    $until = (Get-Date).AddSeconds($seconds)
    while ((Get-Date) -lt $until) {
        try { if (& $test) { return $true } } catch {}
        Start-Sleep -Seconds 2
    }
    Write-Host "  waited $seconds s for $what"
    return $false
}
function Ping($url) {
    $r = & curl.exe -sk --max-time 5 $url
    return ($LASTEXITCODE -eq 0 -and $r -match '"app":\s*"fanar"')
}
# $port and $remote are what the MSI was given (or remembered): the port
# Fanar listens on and the rules allow, and who the rules let in.
function CheckServer([int] $port = 8443, [string[]] $remote = @('LocalSubnet')) {
    $s = Svc
    Check ($null -ne $s) 'the Fanar service exists'
    Check ($s.PathName -like "*\Fanar\Server\fanar.exe*-server -port $port -data*\ProgramData\Fanar*") "it runs the installer's copy with -port $port and the ProgramData folder ($($s.PathName))"
    Check ($s.StartName -eq 'NT AUTHORITY\LocalService') "it runs as LocalService ($($s.StartName))"
    Check ($s.StartMode -eq 'Auto') 'it starts with Windows'
    Check (WaitFor 'the service' { (Svc).State -eq 'Running' }) 'it is running'
    Check (WaitFor "HTTPS on $port" { Ping "https://127.0.0.1:$port/api/ping" }) "it answers on https://127.0.0.1:$port/"
    Check (WaitFor 'the setup code' { Test-Path (Join-Path $data 'setup-code.txt') }) 'it wrote the setup code in ProgramData\Fanar'
    Check (Test-Path $setupLink) 'the Start menu has "Fanar server setup"'
    Check ((Test-Path $serverLink) -and ((Get-Content $serverLink -Raw) -match "URL=https://localhost:$port/")) "the Start menu has ""Fanar server"" for https://localhost:$port/"
    $code = [regex]::Match((Get-Content (Join-Path $data 'setup-code.txt') -Raw), '[A-Z2-7]{4}-[A-Z2-7]{4}-[A-Z2-7]{4}').Value
    $info = & (Join-Path $pf 'fanar.exe') setup-info 2>&1 | Out-String
    Check ($LASTEXITCODE -eq 0 -and $code -and $info.Contains($code)) "fanar setup-info shows the setup code $code"
    Check ($info.Contains("https://localhost:$port/") -and ($info -match [regex]::Escape("https://$($env:COMPUTERNAME):$port/"))) "it shows the server's addresses on port $port"
    $fp = [regex]::Match((Get-Content (Join-Path $data 'fanar.log') -Raw), '(?s).*certificate SHA-256 ([0-9A-F:]{95})').Groups[1].Value
    Check ($fp -and $info.Contains($fp)) 'it shows the certificate fingerprint from fanar.log'
    $fail = & sc.exe qfailure Fanar | Out-String
    Check ($fail -match 'RESTART') 'it restarts after a crash'
    Check (@(Rules 'Fanar server (domain)').Count -eq 1 -and @(Rules 'Fanar server (private)').Count -eq 1) 'the installer added its two firewall rules'
    foreach ($r in @(Rules 'Fanar server (domain)') + @(Rules 'Fanar server (private)')) {
        $pf2 = $r | Get-NetFirewallPortFilter
        $addr = $r | Get-NetFirewallAddressFilter
        Check ($r.Direction -eq 'Inbound' -and $r.Action -eq 'Allow' -and $pf2.Protocol -eq 'TCP' -and $pf2.LocalPort -eq "$port") "$($r.DisplayName) allows TCP $port in"
        $got = @($addr.RemoteAddress)
        Check ($got.Count -eq $remote.Count -and -not ($remote | Where-Object { $want = $_.Split('/')[0]; -not ($got | Where-Object { $_ -eq $want -or $_ -like "$want/*" }) })) "$($r.DisplayName) lets in $($remote -join ', ') only ($($got -join ', '))"
        Check ($got -notcontains 'Any' -and $got -notcontains '*') "$($r.DisplayName) is not open to every address"
        Check ($r.Profile -notmatch 'Public|Any') "$($r.DisplayName) is not on public networks ($($r.Profile))"
    }
    Check (@(Rules 'Fanar').Count -eq 0) 'no rule from "fanar service install" is left'
    $acl = Get-Acl $data
    Check $acl.AreAccessRulesProtected 'the data folder does not inherit permissions'
    $who = $acl.Access | ForEach-Object { $_.IdentityReference.Value }
    Check (($who -contains 'NT AUTHORITY\LOCAL SERVICE') -and ($who -contains 'NT AUTHORITY\SYSTEM') -and ($who -contains 'BUILTIN\Administrators')) "LocalService, SYSTEM and Administrators can open it ($($who -join ', '))"
    Check (-not ($who | Where-Object { $_ -match 'Users|Everyone|Authenticated' })) 'no one else can'
    Check (Test-Path 'HKLM:\SYSTEM\CurrentControlSet\Services\EventLog\Application\Fanar') 'the event log source exists'
}
function CheckNoServer {
    Check ($null -eq (Svc)) 'no Fanar service'
    Check (@(Rules 'Fanar server (domain)').Count + @(Rules 'Fanar server (private)').Count -eq 0) 'no installer firewall rules'
    Check (-not (Test-Path $serverLink) -and -not (Test-Path $setupLink)) 'no server shortcuts in the Start menu'
}

Step 'An older "fanar service install" is taken over by the MSI'
& $Exe service install | Out-Host
Check ($LASTEXITCODE -eq 0) 'fanar service install worked'
Check (@(Rules 'Fanar').Count -ge 1) 'it added its firewall rule "Fanar"'
Check (WaitFor 'the old service' { Ping 'https://127.0.0.1:8443/api/ping' }) 'the old service answers'
Set-Content (Join-Path $data 'keep-me.txt') 'made before the MSI'
Msi $Msi @('MODE=server')
CheckServer
Check (Test-Path (Join-Path $data 'keep-me.txt')) 'the data folder kept its files'
Check (-not (Test-Path $shortcut)) 'no Start menu shortcut in server mode'
Check (Test-Path (Join-Path $pf 'fanar.exe')) 'Program Files\Fanar\fanar.exe is there for the commands'

Step '"fanar service uninstall" leaves the installer''s service alone'
& (Join-Path $pf 'fanar.exe') service uninstall 2>&1 | Out-Host
Check ($LASTEXITCODE -ne 0) 'it refused'
Check ($null -ne (Svc)) 'the service is still there'

Step 'An update keeps server mode, the data and the service'
$before = (Get-Item (Join-Path $data 'setup-code.txt')).LastWriteTimeUtc
Msi $Next @()
CheckServer
Check (Test-Path (Join-Path $data 'keep-me.txt')) 'the data folder kept its files'
Check (-not (Test-Path $shortcut)) 'still no Start menu shortcut, as before'
$ver = (Get-Item (Join-Path $pf 'Server\fanar.exe')).VersionInfo.ProductVersion
Write-Host "  service program version: $ver"

Step 'An older MSI does not replace a newer one'
Msi $Msi @() @(1603, 1638)
CheckServer

Step 'Removing Fanar removes the service and rules and keeps the data'
Uninstall $Next
CheckNoServer
Check (-not (Test-Path (Join-Path $pf 'Server\fanar.exe'))) 'the service program is gone'
Check (-not (Test-Path (Join-Path $pf 'fanar.exe'))) 'the program is gone'
Check (-not (Test-Path 'HKLM:\SYSTEM\CurrentControlSet\Services\EventLog\Application\Fanar')) 'the event log source is gone'
Check (Test-Path (Join-Path $data 'keep-me.txt')) 'the data folder is kept'
Check (Test-Path (Join-Path $data 'server.json')) 'server.json is kept'

# The same MSI run again does nothing (it is installed already), so the
# port and the addresses change at an install or at an update to a newer
# version; the docs say so.
Step 'SERVERPORT and SERVERREMOTE set the port Fanar uses and the rules together, and an update keeps them'
Msi $Msi @('MODE=server', 'SERVERPORT=9443', 'SERVERREMOTE="LocalSubnet,198.51.100.0/24"')
CheckServer 9443 @('LocalSubnet', '198.51.100.0/24')
Check (-not (Ping 'https://127.0.0.1:8443/api/ping')) 'nothing answers on 8443'
Check ((Get-Content (Join-Path $data 'fanar.log') -Raw) -match 'Using port 9443') 'fanar.log says the port came from the installer'
Msi $Next @()
CheckServer 9443 @('LocalSubnet', '198.51.100.0/24')
Uninstall $Next
CheckNoServer

Step 'PC mode (the default) uses the person''s own folder and copies the one-line install''s map'
$oldData = Join-Path $env:LOCALAPPDATA 'Programs\Fanar\data'
$userData = Join-Path $env:LOCALAPPDATA 'Fanar'
Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $userData
New-Item -ItemType Directory -Force $oldData | Out-Null
Copy-Item (Join-Path (Split-Path -Parent $PSScriptRoot) 'examples\fanar.sample.json') (Join-Path $oldData 'fanar.json')
Msi $Msi @()
CheckNoServer
Check (Test-Path $shortcut) 'the Start menu shortcut is there'
$pc = Start-Process (Join-Path $pf 'fanar.exe') -ArgumentList '-hidden' -PassThru
try {
    Check (WaitFor 'the copied map' { Test-Path (Join-Path $userData 'fanar.json') } 30) "the map was copied to $userData"
    Check ((Get-FileHash (Join-Path $userData 'fanar.json')).Hash -eq (Get-FileHash (Join-Path $oldData 'fanar.json')).Hash) 'the copy matches the old map'
    Check (Test-Path (Join-Path $oldData 'fanar.json')) 'the old folder is untouched'
    Check (-not (Test-Path (Join-Path $pf 'data'))) 'nothing was written under Program Files'
    if (WaitFor 'PC mode on 8470' { Ping 'http://127.0.0.1:8470/api/ping' } 20) {
        Write-Host '  ok: PC mode answers on http://127.0.0.1:8470/'
    } else {
        Write-Host '  note: PC mode did not answer on 8470; the runner may have no desktop for the tray' -ForegroundColor Yellow
    }

    Step 'Both modes on one machine, each with its own data'
    Msi $Next @('MODE=both')
    CheckServer
    Check (Test-Path $shortcut) 'PC mode is still installed'
    Check (Test-Path (Join-Path $userData 'fanar.json')) 'PC mode kept its map'
    Check (-not (Test-Path (Join-Path $data 'fanar.json')) -or ((Get-FileHash (Join-Path $data 'fanar.json')).Hash -ne (Get-FileHash (Join-Path $userData 'fanar.json')).Hash)) 'the service did not take PC mode''s map'
} finally {
    Stop-Process -Id $pc.Id -Force -ErrorAction SilentlyContinue
}
Uninstall $Next
CheckNoServer
Check (-not (Test-Path $shortcut)) 'the shortcut is gone'
Check (Test-Path (Join-Path $userData 'fanar.json')) 'PC mode''s data is kept'

Step 'MODE=both installs both at once'
Msi $Msi @('MODE=both')
CheckServer
Check (Test-Path $shortcut) 'the Start menu shortcut is there'
Uninstall $Msi
CheckNoServer

Step 'SERVERREMOTE that would let every address in is refused'
foreach ($bad in '*', 'Any', '0.0.0.0/0') {
    Msi $Msi @('MODE=server', "SERVERREMOTE=$bad") @(1603)
    CheckNoServer
}

Write-Host "`nAll installer checks passed." -ForegroundColor Green
