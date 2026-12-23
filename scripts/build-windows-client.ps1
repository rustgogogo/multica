<#
.SYNOPSIS
    Build the unpacked Multica Windows desktop executable (win-unpacked\Multica.exe).

.DESCRIPTION
    Builds the Electron bundles, bundles the matching Go CLI (multica.exe) and
    voice engine, and runs electron-builder with `--win dir --x64` to output
    `apps\desktop\dist\win-unpacked\Multica.exe` without creating an installer.
#>
[CmdletBinding()]
param()

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$TargetExe = Join-Path $RepoRoot "apps\desktop\dist\win-unpacked\Multica.exe"

foreach ($cmd in @("node", "pnpm", "go")) {
    if (-not (Get-Command $cmd -ErrorAction SilentlyContinue)) {
        throw "Required command '$cmd' was not found in PATH."
    }
}

Write-Host "==> Building $TargetExe" -ForegroundColor Cyan

Push-Location $RepoRoot
$previousSignEnv = $env:CSC_IDENTITY_AUTO_DISCOVERY
try {
    $env:CSC_IDENTITY_AUTO_DISCOVERY = "false"

    & pnpm --filter @multica/desktop package -- --win dir --x64 --publish never
    if ($LASTEXITCODE -ne 0) {
        throw "Build failed with exit code $LASTEXITCODE."
    }

    if (-not (Test-Path $TargetExe)) {
        throw "Expected executable was not found: $TargetExe"
    }

    $sizeMB = [math]::Round((Get-Item $TargetExe).Length / 1MB, 2)
    Write-Host "==> Done: $TargetExe ($sizeMB MB)" -ForegroundColor Green
} finally {
    if ($null -eq $previousSignEnv) {
        Remove-Item Env:CSC_IDENTITY_AUTO_DISCOVERY -ErrorAction SilentlyContinue
    } else {
        $env:CSC_IDENTITY_AUTO_DISCOVERY = $previousSignEnv
    }
    Pop-Location
}
