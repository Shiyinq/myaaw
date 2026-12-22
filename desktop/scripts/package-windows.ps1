param(
    [string]$Version = "",
    [string]$Commit = "",
    [string]$Arch = "amd64",
    [switch]$SkipInstaller,
    [switch]$RequireInstaller
)

$ErrorActionPreference = "Stop"

$RootDir = (Resolve-Path (Join-Path $PSScriptRoot "..\..")).Path
$DesktopDir = Join-Path $RootDir "desktop"
$BinDir = Join-Path $RootDir "bin"
$AssetsIndex = Join-Path $DesktopDir "assets\index.html"

if (-not (Test-Path $AssetsIndex)) {
    Write-Error "Missing $AssetsIndex. Run 'npm --prefix webui run build' and copy webui/build into desktop/assets first."
    exit 1
}

if (-not $Version) {
    $Version = (& git -C $RootDir tag --sort=-creatordate 2>$null | Select-Object -First 1)
    if (-not $Version) { $Version = "v0.1.0" }
}
if (-not $Commit) {
    $Commit = $env:COMMIT
}
if (-not $Commit) {
    $Commit = (& git -C $RootDir rev-parse --short HEAD 2>$null | Select-Object -First 1)
}
if ($Commit) {
    $Commit = $Commit.Trim()
    if ($Commit.Length -gt 8) {
        $Commit = $Commit.Substring(0, 8)
    }
}
$ShortVersion = $Version.TrimStart('v')
# Windows VI_FIXEDFILEINFO requires dotted numeric version (e.g. 2026.12.7.0).
$NumParts = @($ShortVersion -replace '[^0-9.]', '' -split '\.' | Where-Object { $_ -ne '' })
while ($NumParts.Count -lt 4) { $NumParts += "0" }
$WinFileVersion = ($NumParts[0..3] -join '.')

New-Item -ItemType Directory -Force -Path $BinDir | Out-Null

$OutExe = Join-Path $BinDir "Myaaw-$Version-windows-$Arch.exe"
$WinResDir = Join-Path $DesktopDir "winres"
$SysoPattern = Join-Path $DesktopDir "rsrc_windows_*.syso"

Write-Host "Packaging Myaaw Desktop ($Version, windows/$Arch)..."

# Generate embedded Windows icon + metadata (.syso) via go-winres if available.
$HasWinRes = $false
try {
    New-Item -ItemType Directory -Force -Path $WinResDir | Out-Null
    Copy-Item (Join-Path $DesktopDir "build\appicon.png") (Join-Path $WinResDir "icon.png") -Force

    $WinResJson = @{
        "RT_GROUP_ICON" = @{
            "APP" = @{
                "0000" = @("icon.png")
            }
        }
        "RT_MANIFEST" = @{
            "#1" = @{
                "0409" = @{
                    "identity" = @{
                        "name" = "com.myaaw.desktop"
                        "version" = $WinFileVersion
                    }
                    "description" = "Myaaw Desktop"
                    "minimum-os" = "win10"
                    "execution-level" = "as invoker"
                    "dpi-awareness" = "per monitor v2"
                    "long-path-aware" = $true
                }
            }
        }
        "RT_VERSION" = @{
            "#1" = @{
                "0000" = @{
                    "fixed" = @{
                        "file_version" = $WinFileVersion
                        "product_version" = $WinFileVersion
                    }
                    "info" = @{
                        "0409" = @{
                            "CompanyName" = "Myaaw"
                            "FileDescription" = "Myaaw Desktop"
                            "FileVersion" = $ShortVersion
                            "InternalName" = "Myaaw"
                            "LegalCopyright" = "Copyright (c) 2026 Myaaw"
                            "OriginalFilename" = "Myaaw.exe"
                            "ProductName" = "Myaaw"
                            "ProductVersion" = $ShortVersion
                        }
                    }
                }
            }
        }
    } | ConvertTo-Json -Depth 10

    Set-Content -Path (Join-Path $WinResDir "winres.json") -Value $WinResJson -Encoding UTF8

    Push-Location $DesktopDir
    try {
        & go run github.com/tc-hib/go-winres@v0.3.3 make --arch $Arch
        if ($LASTEXITCODE -eq 0) { $HasWinRes = $true }
    } finally {
        Pop-Location
    }
} catch {
    Write-Warning "go-winres icon embedding skipped: $_"
}

try {
    $env:CGO_ENABLED = "0"
    $env:GOOS = "windows"
    $env:GOARCH = $Arch
    & go -C $DesktopDir build `
        -tags production `
        -ldflags "-H=windowsgui -s -w -X main.Version=$Version -X main.Commit=$Commit" `
        -o $OutExe .
    if ($LASTEXITCODE -ne 0) { throw "go build failed with exit code $LASTEXITCODE" }
    Write-Host "Packaged portable executable: $OutExe"
} finally {
    Get-ChildItem -Path $SysoPattern -ErrorAction SilentlyContinue | Remove-Item -Force
    if (Test-Path $WinResDir) { Remove-Item -Recurse -Force $WinResDir }
}

if (-not $SkipInstaller) {
    $MakensisCmd = Get-Command makensis -ErrorAction SilentlyContinue
    $MakensisPath = if ($MakensisCmd) { $MakensisCmd.Source } else { $null }
    if (-not $MakensisPath) {
        $MakensisPath = @(
            "C:\Program Files (x86)\NSIS\makensis.exe",
            "C:\Program Files\NSIS\makensis.exe"
        ) | Where-Object { Test-Path $_ } | Select-Object -First 1
    }

    if ($MakensisPath) {
        $NsiScript = Join-Path $DesktopDir "build\windows\installer.nsi"
        $SetupExe = Join-Path $BinDir "Myaaw-$Version-windows-$Arch-setup.exe"
        if (Test-Path $NsiScript) {
            Write-Host "Creating NSIS installer: $SetupExe..."
            & $MakensisPath `
                "/DAPP_VERSION=$ShortVersion" `
                "/DSOURCE_EXE=$OutExe" `
                "/DOUT_INSTALLER=$SetupExe" `
                $NsiScript
            if ($LASTEXITCODE -ne 0) { throw "makensis failed with exit code $LASTEXITCODE" }
            Write-Host "Packaged Windows installer: $SetupExe"
        } elseif ($RequireInstaller) {
            throw "NSIS script not found at $NsiScript"
        }
    } elseif ($RequireInstaller) {
        throw "makensis not found in PATH or standard NSIS install directories."
    } else {
        Write-Warning "makensis not found in PATH; skipping NSIS setup installer."
    }
}
