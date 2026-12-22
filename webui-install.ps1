# Install and start the Myaaw WebUI static PWA bundle on Windows (no Node.js required).
#
# Note: For most Windows users, the native Myaaw Desktop installer
# (`Myaaw-<version>-windows-amd64-setup.exe` on GitHub Releases) is recommended.
#
# Usage (PowerShell):
#   irm https://raw.githubusercontent.com/Shiyinq/myaaw/main/webui-install.ps1 -OutFile webui-install.ps1
#   powershell -ExecutionPolicy Bypass -File .\webui-install.ps1
#   powershell -ExecutionPolicy Bypass -File .\webui-install.ps1 -Connect https://abc.ngrok-free.app
#   powershell -ExecutionPolicy Bypass -File .\webui-install.ps1 -Connect https://abc.ngrok-free.app -Public
#
# Options:
#   -Version <tag>   Install a specific release tag (default: latest)
#   -Port <port>     WebUI port (default: 6369)
#   -ApiUrl <url>    Control-plane URL (default: http://localhost:16369)
#   -Connect <url>   Alias for -ApiUrl (remote control plane)
#   -Public          Public hosting: disable /setup and hide host hints

param(
    [string]$Version = "",
    [int]$Port = 6369,
    [string]$ApiUrl = "http://localhost:16369",
    [string]$Connect = "",
    [switch]$Public
)

$ErrorActionPreference = "Stop"
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

if ($Connect) { $ApiUrl = $Connect }

$Repo = "Shiyinq/myaaw"
$WebUIDir = Join-Path $HOME ".myaaw\webui"

Write-Host "================================================="
Write-Host "Welcome to Myaaw WebUI Setup"
Write-Host "================================================="

if (-not (Get-Command tar -ErrorAction SilentlyContinue)) {
    Write-Host "tar is required but was not found. Use Windows 10 (1803+) or install bsdtar." -ForegroundColor Red
    exit 1
}

if ($Version) {
    $ReleaseUrl = "https://api.github.com/repos/$Repo/releases/tags/$Version"
} else {
    $ReleaseUrl = "https://api.github.com/repos/$Repo/releases/latest"
}

Write-Host "Fetching the WebUI bundle..."
$Release = Invoke-RestMethod -Uri $ReleaseUrl -Headers @{ "User-Agent" = "myaaw-webui-install" }
$Asset = $Release.assets | Where-Object { $_.name -like "myaaw-webui-*.tar.gz" } | Select-Object -First 1

if (-not $Release.tag_name -or -not $Asset) {
    Write-Host "Could not find a WebUI bundle in the release." -ForegroundColor Red
    Write-Host "Check https://github.com/$Repo/releases"
    exit 1
}

Write-Host "Downloading $($Asset.name)..."
$Tmp = Join-Path $env:TEMP ("myaaw-webui-" + [System.Guid]::NewGuid().ToString() + ".tar.gz")
$ChecksumFile = "$Tmp.sha256"
$ChecksumAsset = $Release.assets | Where-Object { $_.name -ceq "SHA256SUMS" } | Select-Object -First 1
try {
    Invoke-WebRequest -Uri $Asset.browser_download_url -OutFile $Tmp -ErrorAction Stop

    if ($ChecksumAsset.browser_download_url) {
        Write-Host "Verifying WebUI bundle checksum..."
        Invoke-WebRequest -Uri $ChecksumAsset.browser_download_url -OutFile $ChecksumFile -UseBasicParsing -ErrorAction Stop
        $Expected = $null
        foreach ($Line in (Get-Content -LiteralPath $ChecksumFile -ErrorAction Stop)) {
            $Fields = $Line.Trim() -split '\s+'
            if ($Fields.Count -ge 2 -and $Fields[1].TrimStart('*') -ceq $Asset.name) {
                $Expected = $Fields[0]
                break
            }
        }
        if (-not $Expected) { throw "SHA256SUMS does not list $($Asset.name)" }
        $Actual = (Get-FileHash -LiteralPath $Tmp -Algorithm SHA256 -ErrorAction Stop).Hash
        if ($Actual -ine $Expected) { throw "Checksum mismatch for $($Asset.name)" }
    }

    Write-Host "Installing to $WebUIDir\current..."
    $Current = Join-Path $WebUIDir "current"
    if (Test-Path $Current) { Remove-Item -Recurse -Force $Current }
    New-Item -ItemType Directory -Force -Path $Current | Out-Null
    tar -xzf $Tmp -C $Current
    if ($LASTEXITCODE -ne 0) { throw "Could not extract $($Asset.name)" }
} finally {
    if (Test-Path $Tmp) { Remove-Item -Force $Tmp }
    if (Test-Path $ChecksumFile) { Remove-Item -Force $ChecksumFile }
}

$Config = @{
    port    = "$Port"
    api_url = $ApiUrl
    version = $Release.tag_name
    public  = [bool]$Public
} | ConvertTo-Json
Set-Content -Path (Join-Path $WebUIDir "config.json") -Value $Config -Encoding UTF8

Write-Host "WebUI static bundle installed at $Current ($($Release.tag_name))" -ForegroundColor Green

# Locate myaaw.exe to serve the static bundle without Node.js.
$MyaawExe = $null
$Cmd = Get-Command myaaw -ErrorAction SilentlyContinue
if ($Cmd) {
    $MyaawExe = $Cmd.Source
} else {
    $DefaultExe = Join-Path ($env:LOCALAPPDATA) "Programs\myaaw\myaaw.exe"
    if (Test-Path $DefaultExe) { $MyaawExe = $DefaultExe }
}

if ($MyaawExe) {
    $Log = Join-Path $WebUIDir "webui.log"
    $ErrLog = Join-Path $WebUIDir "webui.err.log"
    $ArgsList = @("webui", "run", "--port", "$Port", "--api-url", $ApiUrl)
    if ($Public) { $ArgsList += "--public" }

    Start-Process -FilePath $MyaawExe -ArgumentList $ArgsList -WorkingDirectory $Current `
        -RedirectStandardOutput $Log -RedirectStandardError $ErrLog -WindowStyle Hidden

    Write-Host "WebUI started on http://127.0.0.1:$Port (control plane: $ApiUrl)" -ForegroundColor Green
    Write-Host "Logs: $Log"
    Write-Host ""
    Write-Host "Open http://127.0.0.1:$Port in your browser."
    if ($Public) {
        Write-Host "Public hosting: /setup and the login host hints are disabled."
    }
} else {
    Write-Host ""
    Write-Host "myaaw.exe was not found on this machine." -ForegroundColor Yellow
    Write-Host "For Windows, install the native Myaaw Desktop app (Myaaw-<version>-windows-amd64-setup.exe) from:"
    Write-Host "  https://github.com/$Repo/releases"
    Write-Host "Or serve the extracted static PWA folder ($Current\build) with any static web server."
}
