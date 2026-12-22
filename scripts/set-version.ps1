# Writes a release version into the Windows resource info, the installer
# metadata and build/config.yml. Usage: scripts/set-version.ps1 1.2.3
param([Parameter(Mandatory)][string]$Version)

$ErrorActionPreference = 'Stop'
$Version = $Version.TrimStart('v')
# Windows version resources only accept numbers: drop any "-beta.1" suffix there.
$numeric = ($Version -split '[-+]')[0]
if ($numeric -notmatch '^\d+\.\d+\.\d+$') { throw "Version must look like 1.2.3, got '$Version'" }

$root = Split-Path $PSScriptRoot -Parent

$info = Join-Path $root 'build/windows/info.json'
$json = Get-Content $info -Raw | ConvertFrom-Json
$json.fixed.file_version = $numeric
$json.fixed.product_version = $numeric
$json.info.'0409'.FileVersion = $numeric
$json.info.'0409'.ProductVersion = $Version
$json | ConvertTo-Json -Depth 5 | Set-Content $info -Encoding utf8

$nsh = Join-Path $root 'build/windows/nsis/wails_tools.nsh'
(Get-Content $nsh -Raw) -replace '!define INFO_PRODUCTVERSION "[^"]*"', "!define INFO_PRODUCTVERSION `"$numeric`"" |
    Set-Content $nsh -Encoding utf8 -NoNewline

$cfg = Join-Path $root 'build/config.yml'
(Get-Content $cfg -Raw) -replace '(?m)^(\s*version:\s*)"[^"]*"', "`${1}`"$Version`"" |
    Set-Content $cfg -Encoding utf8 -NoNewline

Write-Host "Version set to $Version"
