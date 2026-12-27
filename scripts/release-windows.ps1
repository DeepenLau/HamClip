[CmdletBinding()]
param(
    [string]$Version = "",
    [string]$OutDir = "dist\windows",
    [switch]$Sign,
    [string]$ReleaseBaseUrl = "",
    [string]$UpdateFeed = "",
    [string]$UpdatePublicKey = "",
    [switch]$DisableUpdates,
    [string]$Notes = "",
    [string]$NotesFile = "",
    [string]$UpdateKeyFile = "",
    [switch]$UnsignedManifest
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
Push-Location $RepoRoot

try {
    if ([string]::IsNullOrWhiteSpace($Version)) {
        $MyGoJsonPath = Join-Path $RepoRoot "mygo.json"
        if (Test-Path $MyGoJsonPath) {
            $meta = Get-Content -Raw -Encoding UTF8 $MyGoJsonPath | ConvertFrom-Json
            if ($meta.version) {
                $Version = [string]$meta.version
            }
        }
        if ([string]::IsNullOrWhiteSpace($Version)) {
            $Version = "0.1.0"
        }
    }

    if ([string]::IsNullOrWhiteSpace($ReleaseBaseUrl)) {
        $ReleaseBaseUrl = "https://github.com/DeepenLau/HamClip/releases/download/v$Version"
    }
    $ReleaseBaseUrl = $ReleaseBaseUrl.TrimEnd("/")

    $DefaultUpdateFeed = "https://github.com/DeepenLau/HamClip/releases/latest/download/update-windows-{arch}.json"
    $cliHasFeed = -not [string]::IsNullOrWhiteSpace($UpdateFeed)
    $cliHasKey = -not [string]::IsNullOrWhiteSpace($UpdatePublicKey)

    if ([string]::IsNullOrWhiteSpace($UpdateFeed) -and -not [string]::IsNullOrWhiteSpace($env:HAMCLIP_UPDATE_FEED)) {
        $UpdateFeed = $env:HAMCLIP_UPDATE_FEED
    }
    if ([string]::IsNullOrWhiteSpace($UpdatePublicKey) -and -not [string]::IsNullOrWhiteSpace($env:HAMCLIP_UPDATE_PUBLIC_KEY)) {
        $UpdatePublicKey = $env:HAMCLIP_UPDATE_PUBLIC_KEY
    }

    if ($DisableUpdates) {
        if ($cliHasFeed -or $cliHasKey) {
            throw "-DisableUpdates cannot be combined with -UpdateFeed or -UpdatePublicKey."
        }
        $UpdateFeed = ""
        $UpdatePublicKey = ""
    } elseif ($Sign) {
        if ([string]::IsNullOrWhiteSpace($UpdateFeed)) {
            $UpdateFeed = $DefaultUpdateFeed
        }
        if ([string]::IsNullOrWhiteSpace($UpdatePublicKey)) {
            throw "-Sign requires an auto-update public key so official direct builds do not ship with updates disabled. Pass -UpdatePublicKey <base64> or set HAMCLIP_UPDATE_PUBLIC_KEY (default feed: $DefaultUpdateFeed). To intentionally build without auto-updates, pass -DisableUpdates."
        }
    } else {
        if (-not [string]::IsNullOrWhiteSpace($UpdatePublicKey) -and [string]::IsNullOrWhiteSpace($UpdateFeed)) {
            $UpdateFeed = $DefaultUpdateFeed
        } elseif (-not [string]::IsNullOrWhiteSpace($UpdateFeed) -and [string]::IsNullOrWhiteSpace($UpdatePublicKey)) {
            throw "-UpdateFeed (HAMCLIP_UPDATE_FEED) requires -UpdatePublicKey (HAMCLIP_UPDATE_PUBLIC_KEY)."
        }
    }

    $hasFeed = -not [string]::IsNullOrWhiteSpace($UpdateFeed)
    $hasKey = -not [string]::IsNullOrWhiteSpace($UpdatePublicKey)

    $TarCmd = Get-Command "tar.exe" -ErrorAction SilentlyContinue
    if (-not $TarCmd) {
        $TarCmd = Get-Command "tar" -ErrorAction SilentlyContinue
    }
    if (-not $TarCmd) {
        throw "tar.exe not found in PATH. Windows 10/11 built-in tar.exe is required to build MyGo .tar.gz update archives."
    }

    $env:CGO_ENABLED = "0"
    if ([string]::IsNullOrWhiteSpace($env:GOTOOLCHAIN)) {
        if (-not [string]::IsNullOrWhiteSpace($env:HAMCLIP_GOTOOLCHAIN)) {
            $env:GOTOOLCHAIN = $env:HAMCLIP_GOTOOLCHAIN
        } else {
            $env:GOTOOLCHAIN = "go1.27.4"
        }
    }

    if ($Sign) {
        if ([string]::IsNullOrWhiteSpace($env:WINDOWS_CERT_PFX) -or [string]::IsNullOrWhiteSpace($env:WINDOWS_CERT_PASSWORD)) {
            throw "Authenticode signing (-Sign) requires WINDOWS_CERT_PFX and WINDOWS_CERT_PASSWORD environment variables (never commit certificates)."
        }
        if (-not (Test-Path $env:WINDOWS_CERT_PFX)) {
            throw "WINDOWS_CERT_PFX path does not exist: $($env:WINDOWS_CERT_PFX)"
        }
        if (-not (Get-Command "signtool.exe" -ErrorAction SilentlyContinue)) {
            throw "signtool.exe not found in PATH. Install Windows SDK Signing Tools before using -Sign."
        }
    }

    $TimestampUrl = if (-not [string]::IsNullOrWhiteSpace($env:WINDOWS_TIMESTAMP_URL)) {
        $env:WINDOWS_TIMESTAMP_URL
    } else {
        "http://timestamp.digicert.com"
    }

    function Invoke-AuthenticodeSign {
        param([Parameter(Mandatory = $true)][string]$TargetPath)
        if (-not $Sign) { return }
        Write-Host "Signing $TargetPath..."
        & signtool.exe sign `
            /fd SHA256 `
            /f $env:WINDOWS_CERT_PFX `
            /p $env:WINDOWS_CERT_PASSWORD `
            /tr $TimestampUrl `
            /td SHA256 `
            $TargetPath
        if ($LASTEXITCODE -ne 0) {
            throw "signtool.exe failed for $TargetPath (exit $LASTEXITCODE)"
        }
    }

    if (-not [System.IO.Path]::IsPathRooted($OutDir)) {
        $OutDirAbs = Join-Path $RepoRoot $OutDir
    } else {
        $OutDirAbs = $OutDir
    }
    New-Item -ItemType Directory -Force -Path $OutDirAbs | Out-Null

    $WorkDir = Join-Path ([System.IO.Path]::GetTempPath()) ("hamclip-win-release-" + [System.Guid]::NewGuid().ToString("N"))
    New-Item -ItemType Directory -Force -Path $WorkDir | Out-Null

    try {
        $Arches = @("amd64", "arm64")
        $Artifacts = New-Object System.Collections.Generic.List[string]
        $ArchUpdateArtifact = @{}
        $updatesStatus = if ($hasFeed -and $hasKey) { "enabled" } else { "disabled" }

        Write-Host "[1/5] Building zero-CGO Windows binaries (version=$Version, updates=$updatesStatus)"
        foreach ($arch in $Arches) {
            $stageDir = Join-Path $WorkDir "stage-$arch"
            New-Item -ItemType Directory -Force -Path $stageDir | Out-Null
            $exePath = Join-Path $stageDir "HamClip.exe"

            # Without production=1 mygo treats the build as a development one, and its
            # updater stays off whatever the feed.
            $ldflags = "-s -w -H=windowsgui -X 'github.com/egoist/mygo.production=1' -X 'github.com/egoist/mygo.packageVersion=$Version' -X 'github.com/DeepenLau/HamClip/internal/ui.AppVersion=$Version'"
            if ($hasFeed -and $hasKey) {
                $archFeed = $UpdateFeed.Replace("{arch}", $arch)
                $ldflags += " -X 'github.com/egoist/mygo.packageUpdateFeed=$archFeed' -X 'github.com/egoist/mygo.packageUpdateKey=$UpdatePublicKey'"
            }

            $env:GOOS = "windows"
            $env:GOARCH = $arch
            & go build -tags mygo_noinspector "-ldflags=$ldflags" -o $exePath ./cmd/hamclip
            if ($LASTEXITCODE -ne 0) {
                throw "go build failed for windows/$arch (exit $LASTEXITCODE)"
            }

            Invoke-AuthenticodeSign -TargetPath $exePath

            $zipName = "HamClip-$Version-windows-$arch.zip"
            $zipPath = Join-Path $OutDirAbs $zipName
            if (Test-Path $zipPath) { Remove-Item -Force $zipPath }
            Compress-Archive -Path $exePath -DestinationPath $zipPath -CompressionLevel Optimal
            $Artifacts.Add($zipName)

            # Package MyGo updater archive (HamClip.exe at archive root, matching update.ExtractArchive + swapFiles).
            $tarName = "HamClip-$Version-windows-$arch.tar.gz"
            $tarPath = Join-Path $OutDirAbs $tarName
            if (Test-Path $tarPath) { Remove-Item -Force $tarPath }
            & $TarCmd.Source -czf $tarPath -C $stageDir HamClip.exe
            if ($LASTEXITCODE -ne 0) {
                throw "tar failed creating $tarName (exit $LASTEXITCODE)"
            }
            $Artifacts.Add($tarName)
            $ArchUpdateArtifact[$arch] = $tarName
            Write-Host "  packed $zipName and $tarName"
        }

        Remove-Item Env:GOOS -ErrorAction SilentlyContinue
        Remove-Item Env:GOARCH -ErrorAction SilentlyContinue

        Write-Host "[2/5] Checking installer toolchains (Inno Setup / WiX)"
        $iscc = Get-Command "ISCC.exe" -ErrorAction SilentlyContinue
        $wix = Get-Command "wix.exe" -ErrorAction SilentlyContinue

        if ($iscc) {
            foreach ($arch in $Arches) {
                $stageExe = Join-Path (Join-Path $WorkDir "stage-$arch") "HamClip.exe"
                $archAllowed = if ($arch -eq "arm64") { "arm64" } else { "x64compatible" }
                $setupBase = "HamClip-$Version-windows-$arch-setup"
                $issPath = Join-Path $WorkDir "$setupBase.iss"

                $issContent = @"
[Setup]
AppId={{com.deepen.hamclip}}
AppName=HamClip
AppVersion=$Version
AppPublisher=HamClip
DefaultDirName={autopf}\HamClip
DefaultGroupName=HamClip
DisableProgramGroupPage=yes
ArchitecturesAllowed=$archAllowed
ArchitecturesInstallIn64BitMode=$archAllowed
PrivilegesRequiredOverridesAllowed=dialog
OutputDir=$OutDirAbs
OutputBaseFilename=$setupBase
Compression=lzma2
SolidCompression=yes
WizardStyle=modern

[Files]
Source: "$stageExe"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\HamClip"; Filename: "{app}\HamClip.exe"

[Run]
Filename: "{app}\HamClip.exe"; Description: "Launch HamClip"; Flags: nowait postinstall skipifsilent
"@
                Set-Content -Path $issPath -Value $issContent -Encoding UTF8
                & $iscc.Source $issPath
                if ($LASTEXITCODE -ne 0) {
                    throw "ISCC.exe failed for $arch (exit $LASTEXITCODE)"
                }
                $setupFile = "$setupBase.exe"
                $setupPath = Join-Path $OutDirAbs $setupFile
                Invoke-AuthenticodeSign -TargetPath $setupPath
                $Artifacts.Add($setupFile)
                Write-Host "  built Inno Setup installer $setupFile"
            }
        } elseif ($wix) {
            $stageExe = Join-Path (Join-Path $WorkDir "stage-amd64") "HamClip.exe"
            $wxsPath = Join-Path $WorkDir "HamClip.wxs"
            $msiName = "HamClip-$Version-windows-amd64.msi"
            $msiPath = Join-Path $OutDirAbs $msiName
            $msiVersion = ($Version -replace '-.*$', '')
            $wxsContent = @"
<Wix xmlns="http://wixtoolset.org/schemas/v4/wxs">
  <Package Name="HamClip" Manufacturer="HamClip" Version="$msiVersion" UpgradeCode="6F1E9D90-6C4A-4A9E-9A5D-9E6A4E5D2B10">
    <MajorUpgrade DowngradeErrorMessage="A newer version of HamClip is already installed." />
    <MediaTemplate EmbedCab="yes" />
    <StandardDirectory Id="ProgramFiles64Folder">
      <Directory Id="INSTALLFOLDER" Name="HamClip">
        <Component Id="MainExecutable" Guid="*">
          <File Source="$stageExe" KeyPath="yes" />
        </Component>
      </Directory>
    </StandardDirectory>
  </Package>
</Wix>
"@
            Set-Content -Path $wxsPath -Value $wxsContent -Encoding UTF8
            & $wix.Source build $wxsPath -o $msiPath
            if ($LASTEXITCODE -ne 0) {
                throw "wix.exe build failed (exit $LASTEXITCODE)"
            }
            Invoke-AuthenticodeSign -TargetPath $msiPath
            $Artifacts.Add($msiName)
            Write-Host "  built WiX MSI installer $msiName"
        } else {
            Write-Host "  ISCC.exe and wix.exe not found in PATH; skipping installer packaging (portable .zip packages created)."
        }

        Write-Host "[3/5] Computing SHA256SUMS.txt"
        $sumLines = New-Object System.Collections.Generic.List[string]
        foreach ($name in $Artifacts) {
            $full = Join-Path $OutDirAbs $name
            $hash = (Get-FileHash -Algorithm SHA256 -Path $full).Hash.ToLowerInvariant()
            $sumLines.Add("$hash  $name")
        }
        Set-Content -Path (Join-Path $OutDirAbs "SHA256SUMS.txt") -Value ($sumLines -join "`n") -Encoding ASCII

        if ($DisableUpdates -and [string]::IsNullOrWhiteSpace($UpdateKeyFile) -and [string]::IsNullOrWhiteSpace($env:HAMCLIP_UPDATE_SIGNING_KEY)) {
            Write-Host "[4/5] Skipping update manifests (-DisableUpdates)"
        } else {
            Write-Host "[4/5] Emitting MyGo update manifests"
            foreach ($arch in $Arches) {
                $artifactName = $ArchUpdateArtifact[$arch]
                $artifactPath = Join-Path $OutDirAbs $artifactName
                $manifestOut = Join-Path $OutDirAbs "update-windows-$arch.json"
                $downloadUrl = "$ReleaseBaseUrl/$artifactName"

                $goArgs = @(
                    "run", "./scripts/update_manifest.go",
                    "--version", $Version,
                    "--file", $artifactPath,
                    "--url", $downloadUrl,
                    "--out", $manifestOut
                )
                if (-not [string]::IsNullOrWhiteSpace($Notes)) {
                    $goArgs += @("--notes", $Notes)
                }
                if (-not [string]::IsNullOrWhiteSpace($NotesFile)) {
                    $goArgs += @("--notes-file", $NotesFile)
                }
                if (-not [string]::IsNullOrWhiteSpace($UpdateKeyFile)) {
                    $goArgs += @("--key-file", $UpdateKeyFile)
                } elseif ($UnsignedManifest -or ((-not $Sign) -and [string]::IsNullOrWhiteSpace($env:HAMCLIP_UPDATE_SIGNING_KEY))) {
                    $goArgs += @("--unsigned")
                }

                & go @goArgs
                if ($LASTEXITCODE -ne 0) {
                    throw "update_manifest.go failed for windows/$arch (exit $LASTEXITCODE)"
                }
            }
        }

        Write-Host "[5/5] Windows release artifacts ready in $OutDirAbs"
        Get-ChildItem -Path $OutDirAbs | Format-Table Name, Length, LastWriteTime -AutoSize
    } finally {
        if (Test-Path $WorkDir) {
            Remove-Item -Recurse -Force $WorkDir
        }
    }
} finally {
    Pop-Location
}
