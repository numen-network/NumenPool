# Run only if the Linux wizard reports that Windows RPC is unreachable.
# Run from an elevated Windows PowerShell. Does not expose RPC to the LAN.
param()
$ErrorActionPreference = "Stop"
$principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw "Open Windows PowerShell as Administrator and run this script again."
}
$route = (wsl.exe -e ip -4 route show default | Out-String)
if ($route -notmatch 'default via (\d+\.\d+\.\d+\.\d+)') { throw "Cannot identify the default WSL gateway." }
$gateway = $Matches[1]
$sourceRoute = (wsl.exe -e ip -4 route get $gateway | Out-String)
if ($sourceRoute -notmatch '\bsrc (\d+\.\d+\.\d+\.\d+)') { throw "Cannot identify the WSL guest IPv4 address." }
$guest = $Matches[1]
$adapter = Get-NetIPAddress -AddressFamily IPv4 -IPAddress $gateway -ErrorAction Stop
if ($adapter.InterfaceAlias -notmatch 'WSL' -or $gateway -eq $guest) { throw "Gateway is not identified as a Windows WSL adapter; no changes made." }
$body = '{"jsonrpc":"2.0","method":"chain_getBlockHash","params":[0],"id":1}'
$genesis = Invoke-RestMethod -Uri 'http://127.0.0.1:9944' -Method Post -ContentType 'application/json' -Body $body -TimeoutSec 5
if ($genesis.result -ne '0x7b7c7b93a0454cf907b400703e67691394db8558bb07d470af3d0ac510d91904') {
    throw "Start the Numen mainnet node on Windows localhost:9944 first."
}
$listeners = @(Get-NetTCPConnection -State Listen -LocalPort 9944 -ErrorAction SilentlyContinue)
$mapping = (netsh interface portproxy show v4tov4 | Out-String)
$escaped = [regex]::Escape($gateway)
if ($mapping -match "(?m)^\s*$escaped\s+9944\s+127\.0\.0\.1\s+9944\s*$") {
    Write-Host "Existing correct port proxy retained."
} elseif ($mapping -match "(?m)^\s*$escaped\s+9944\s+" -or ($listeners | Where-Object { $_.LocalAddress -in @($gateway,'0.0.0.0') })) {
    throw "Port 9944 already has a conflicting listener or forwarding rule. Review it manually; no rules overwritten."
} else {
    & netsh interface portproxy add v4tov4 "listenaddress=$gateway" listenport=9944 connectaddress=127.0.0.1 connectport=9944
    if ($LASTEXITCODE -ne 0) { throw "Port proxy creation failed." }
}
# Rule is scoped to this exact guest and host; new guest IPs require rerunning.
$name = "NumenPool-WSL-RPC-$gateway-$guest"
if (-not (Get-NetFirewallRule -Name $name -ErrorAction SilentlyContinue)) {
    New-NetFirewallRule -Name $name -DisplayName $name -Direction Inbound -Action Allow -Protocol TCP -LocalAddress $gateway -LocalPort 9944 -RemoteAddress $guest -InterfaceAlias $adapter.InterfaceAlias | Out-Null
}
Write-Host "Private WSL RPC forwarding configured. Return to WSL and rerun setup or start."
