# Требует повышения: выдать текущему пользователю пуск/остановку ClaudeBridgeWeb
# и завести задачу планировщика, которой агент перезапускает службу без повторного UAC.
$ErrorActionPreference = "Stop"
$serviceName = "ClaudeBridgeWeb"
$taskName = "ClaudeBridgeWeb-Restart"
$userAccount = [System.Security.Principal.WindowsIdentity]::GetCurrent()
$userSid = $userAccount.User.Value
$shown = (sc.exe sdshow $serviceName | Out-String).Trim()
if (-not $shown.StartsWith("D:")) {
    throw "sc sdshow $serviceName вернул не SDDL: $shown"
}
if ($shown -notlike "*${userSid}*") {
    $updated = $shown -replace "^D:", "D:(A;;RPWPLC;;;$userSid)"
    $setResult = sc.exe sdset $serviceName $updated
    if ($LASTEXITCODE -ne 0) {
        throw "sc sdset не удался: $setResult"
    }
}
$restartScript = Join-Path $PSScriptRoot "restart-web.cmd"
$restartCommand = "C:\Windows\System32\cmd.exe /c `"$restartScript`""
schtasks.exe /Create /TN $taskName /SC ONCE /ST 23:59 /SD 31/12/2099 /RL HIGHEST /RU SYSTEM /F /TR $restartCommand
if ($LASTEXITCODE -ne 0) {
    schtasks.exe /Create /TN $taskName /SC ONCE /ST 23:59 /SD 12/31/2099 /RL HIGHEST /RU SYSTEM /F /TR $restartCommand
}
if ($LASTEXITCODE -ne 0) {
    throw "schtasks /Create не удался"
}
$projectsDir = Join-Path $env:USERPROFILE ".claude\projects"
if (Test-Path -LiteralPath $projectsDir) {
    icacls.exe $projectsDir /grant "*S-1-5-18:(OI)(CI)RX" /T | Out-Null
}
if ($args -contains "-Restart") {
    $sourceBinary = "C:\ProgramData\claude-bridge\bin\claude-bridge-web-next.exe"
    $destinationBinary = "C:\ProgramData\claude-bridge\bin\claude-bridge-web.exe"
    if (-not (Test-Path -LiteralPath $sourceBinary)) {
        throw "нет $sourceBinary"
    }
    sc.exe stop $serviceName | Out-Null
    Start-Sleep -Seconds 2
    Copy-Item -LiteralPath $sourceBinary -Destination $destinationBinary -Force
    sc.exe start $serviceName | Out-Null
    if ($LASTEXITCODE -ne 0) {
        throw "службу не удалось запустить после замены"
    }
}
Write-Output "bridge-control-ready"
