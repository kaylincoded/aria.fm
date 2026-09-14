# run-c4.ps1 -- Windows half of the per-platform C-4 update run (aria.fm-8l18).
#
# ASCII ONLY. The first version had an em dash in a log string; PowerShell read
# the file as ANSI, the character became mojibake, that broke the surrounding
# quoting, and Set-Content failed on line 1. Everything after it ran against a
# half-initialised state and the result file was never written.
#
# Run in an ADMIN PowerShell:
#   powershell -ExecutionPolicy Bypass -File \\host.lan\Data\aria-c4\run-c4.ps1

$ErrorActionPreference = 'Continue'
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$log  = Join-Path $here 'c4-result.txt'

function Log($m) {
  $line = "{0}  {1}" -f (Get-Date -Format 'HH:mm:ss'), $m
  Write-Host $line
  Add-Content -LiteralPath $log -Value $line -Encoding ASCII
}

function InstalledVersion {
  $roots = @(
    'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*',
    'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*',
    'HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*'
  )
  foreach ($r in $roots) {
    $e = Get-ItemProperty $r -ErrorAction SilentlyContinue |
         Where-Object { $_.DisplayName -like '*aria*' }
    if ($e) { return ($e | Select-Object -First 1).DisplayVersion }
  }
  return $null
}

# Fresh file, ASCII, no interpolation in the header.
Set-Content -LiteralPath $log -Value 'aria.fm C-4 run' -Encoding ASCII
Log ("started " + (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'))
Log ("windows: " + [System.Environment]::OSVersion.VersionString)

$setup = Join-Path $here 'aria-fm-setup-v0.7.3.exe'
$probe = Join-Path $here 'update-probe.exe'
foreach ($f in @($setup, $probe)) {
  if (-not (Test-Path -LiteralPath $f)) { Log ("MISSING: " + $f); exit 2 }
}

Log '=== installing N-1 (v0.7.3) silently ==='
try {
  Start-Process -FilePath $setup -ArgumentList '/S' -Wait -ErrorAction Stop
} catch {
  Log ("install failed: " + $_.Exception.Message); exit 1
}
Start-Sleep -Seconds 8
$before = InstalledVersion
Log ("installed version BEFORE: " + $before)
if (-not $before) { Log 'FAIL: N-1 did not install; nothing to update from'; exit 1 }

Log '=== asking aria.fm updater to find and apply N ==='
# Copy the probe local: running an exe straight off a UNC share can trip
# SmartScreen/zone checks, and a probe that cannot start looks identical to a
# probe that found nothing.
$localProbe = Join-Path $env:TEMP 'update-probe.exe'
Copy-Item -LiteralPath $probe -Destination $localProbe -Force
$out = (& $localProbe -from $before -apply 2>&1 | Out-String)
if ($null -eq $out) { $out = '(no output)' }
Log ("probe: " + $out.Trim())

Log '=== waiting for the NSIS handoff to finish ==='
$deadline = (Get-Date).AddMinutes(5)
$after = $before
while ((Get-Date) -lt $deadline) {
  Start-Sleep -Seconds 10
  $now = InstalledVersion
  if ($now -and $now -ne $before) { $after = $now; break }
}
Log ("installed version AFTER:  " + $after)

if ($after -eq $before) {
  Log ("FAIL: the installed version did not move from " + $before)
  exit 1
}
Log ("PASS: C-4 on windows -- " + $before + " -> " + $after)
exit 0
