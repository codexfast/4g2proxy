# Compila servidor e agente em 4g2proxy/dist
$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
New-Item -ItemType Directory -Force -Path "dist" | Out-Null

$env:CGO_ENABLED = "0"

$targets = @(
    @{ Name = "4g2proxy-server-windows-amd64.exe"; Pkg = "./server"; GOOS = "windows"; GOARCH = "amd64" },
    @{ Name = "4g2proxy-server-linux-amd64";      Pkg = "./server"; GOOS = "linux";   GOARCH = "amd64" },
    @{ Name = "4g2proxy-agent-windows-amd64.exe"; Pkg = "./agent";  GOOS = "windows"; GOARCH = "amd64" },
    @{ Name = "4g2proxy-agent-linux-amd64";       Pkg = "./agent";  GOOS = "linux";   GOARCH = "amd64" },
    @{ Name = "4g2proxy-agent-android-arm64";     Pkg = "./agent";  GOOS = "linux";   GOARCH = "arm64" },
    @{ Name = "4g2proxy-agent-android-arm";       Pkg = "./agent";  GOOS = "linux";   GOARCH = "arm"; GOARM = "7" }
)

foreach ($t in $targets) {
    $env:GOOS = $t.GOOS
    $env:GOARCH = $t.GOARCH
    if ($t.GOARM) { $env:GOARM = $t.GOARM } else { Remove-Item Env:GOARM -ErrorAction SilentlyContinue }
    $out = Join-Path "dist" $t.Name
    Write-Host "building $($t.Name)"
    go build -trimpath -ldflags "-s -w" -o $out $t.Pkg
    if ($LASTEXITCODE -ne 0) { throw "falha ao compilar $($t.Name)" }
}
Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue
Write-Host "ok: arquivos em $root\dist"
