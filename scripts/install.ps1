$ErrorActionPreference = 'Stop'

$repo = if ($env:SSHERIF_REPO) { $env:SSHERIF_REPO } else { 'yellowscope/ssherif' }
$arch = $env:PROCESSOR_ARCHITECTURE
if ($arch -ne 'AMD64') {
  throw "ssherif: unsupported architecture: $arch"
}

$asset = 'ssherif_windows_amd64.zip'
$installDir = if ($env:SSHERIF_INSTALL_DIR) {
  $env:SSHERIF_INSTALL_DIR
} elseif ($env:LOCALAPPDATA) {
  Join-Path $env:LOCALAPPDATA 'Programs\ssherif'
} else {
  Join-Path $HOME 'AppData\Local\Programs\ssherif'
}

$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ([System.IO.Path]::GetRandomFileName())
New-Item -ItemType Directory -Path $tmp | Out-Null

try {
  $baseOverride = $env:SSHERIF_DOWNLOAD_BASE
  $downloadBase = if ($baseOverride) {
    $baseOverride.TrimEnd('/')
  } else {
    "https://github.com/$repo/releases/latest/download"
  }

  if ($env:SSHERIF_DOWNLOAD_BASE) {
    Invoke-WebRequest -UseBasicParsing -Uri "$downloadBase/$asset" -OutFile (Join-Path $tmp $asset)
    Invoke-WebRequest -UseBasicParsing -Uri "$downloadBase/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt')
  } elseif ($env:GITHUB_TOKEN) {
    $apiHeaders = @{
      Authorization = "Bearer $($env:GITHUB_TOKEN)"
      Accept        = 'application/vnd.github+json'
    }
    $release = Invoke-RestMethod -Headers $apiHeaders -Uri "https://api.github.com/repos/$repo/releases/latest"
    $assetInfo = $release.assets | Where-Object { $_.name -eq $asset } | Select-Object -First 1
    $checksumInfo = $release.assets | Where-Object { $_.name -eq 'checksums.txt' } | Select-Object -First 1
    if (-not $assetInfo) {
      throw "ssherif: asset $asset not found in the latest release"
    }
    if (-not $checksumInfo) {
      throw 'ssherif: checksums.txt not found in the latest release'
    }

    $downloadHeaders = @{
      Authorization = "Bearer $($env:GITHUB_TOKEN)"
      Accept        = 'application/octet-stream'
    }
    Invoke-WebRequest -UseBasicParsing -Headers $downloadHeaders -Uri $assetInfo.url -OutFile (Join-Path $tmp $asset)
    Invoke-WebRequest -UseBasicParsing -Headers $downloadHeaders -Uri $checksumInfo.url -OutFile (Join-Path $tmp 'checksums.txt')
  } else {
    Invoke-WebRequest -UseBasicParsing -Uri "$downloadBase/$asset" -OutFile (Join-Path $tmp $asset)
    Invoke-WebRequest -UseBasicParsing -Uri "$downloadBase/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt')
  }

  $checksumLine = Get-Content (Join-Path $tmp 'checksums.txt') |
    Where-Object { $_ -match "\s$([regex]::Escape($asset))$" } |
    Select-Object -First 1
  if ($checksumLine) {
    $expected = ($checksumLine -split '\s+')[0].ToLowerInvariant()
    $actual = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $asset)).Hash.ToLowerInvariant()
    if ($actual -ne $expected) {
      throw "ssherif: checksum mismatch for $asset"
    }
  }

  Expand-Archive -Path (Join-Path $tmp $asset) -DestinationPath $tmp -Force
  New-Item -ItemType Directory -Force -Path $installDir | Out-Null
  Copy-Item -Path (Join-Path $tmp 'ssherif.exe') -Destination (Join-Path $installDir 'ssherif.exe') -Force

  $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
  if (($userPath -split ';') -notcontains $installDir) {
    $newPath = if ([string]::IsNullOrWhiteSpace($userPath)) { $installDir } else { "$($userPath.TrimEnd(';'));$installDir" }
    [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
    Write-Host "Added $installDir to the user PATH. Restart your terminal to use it."
  }

  Write-Host "ssherif installed to $(Join-Path $installDir 'ssherif.exe')"
} finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
