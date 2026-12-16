param(
    [switch]$Release,
    [string]$OutFile = "SteamSaleChecker.exe"
)

# Build script for SteamSaleChecker (Go + Fyne)
$ErrorActionPreference = "Stop"

# Auto-detect WinLibs gcc/windres if not yet in PATH
if (-not (Get-Command gcc -ErrorAction SilentlyContinue)) {
    $gccExe = Get-ChildItem "$env:LOCALAPPDATA\Microsoft\WinGet\Packages\BrechtSanders.WinLibs*" -Recurse -Filter gcc.exe -ErrorAction SilentlyContinue | Select-Object -First 1 -ExpandProperty FullName
    if ($gccExe) {
        $env:PATH = (Split-Path $gccExe -Parent) + ";" + $env:PATH
    }
}

# Generate/update assets/icon.ico from assets/icon.png (or create placeholder if missing)
go run ./tools/genicon

# Compile Windows icon resource (.syso) so SteamSaleChecker.exe displays the icon in Explorer
if (Get-Command windres -ErrorAction SilentlyContinue) {
    windres -i app.rc -O coff -o rsrc_windows_amd64.syso
}

$env:CGO_ENABLED = "1"
$env:CGO_CFLAGS = "-O0 -g0"

if ($Release) {
    Write-Host "Building release binary: $OutFile ..."
    go build -trimpath -ldflags "-H=windowsgui -s -w" -o $OutFile .
} else {
    Write-Host "Building $OutFile ..."
    go build -ldflags "-H=windowsgui" -o $OutFile .
}
if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
}

Write-Host "Build succeeded: $OutFile"
