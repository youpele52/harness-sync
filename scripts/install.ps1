# Release packaging replaces the tag and checksums.
function Install-HarnessSync {
    $ErrorActionPreference = 'Stop'
    $tag = '@TAG@'
    $arch = $env:PROCESSOR_ARCHITEW6432
    if (-not $arch) { $arch = $env:PROCESSOR_ARCHITECTURE }
    switch ($arch) {
        'AMD64' { $asset = 'hs-windows-amd64.exe'; $expected = '@hs-windows-amd64.exe@' }
        'ARM64' { $asset = 'hs-windows-arm64.exe'; $expected = '@hs-windows-arm64.exe@' }
        default { throw "Unsupported Windows architecture: $arch" }
    }
    if ($expected -notmatch '^[a-f0-9]{64}$') { throw 'Use install.ps1 from a published harness-sync release.' }
    $dir = $env:HS_INSTALL_DIR
    if (-not $dir) { $dir = Join-Path $env:USERPROFILE '.local\bin' }
    if ($dir -notmatch '^[a-zA-Z]:[\\/]') { throw 'HS_INSTALL_DIR must be an absolute local path.' }
    $destination = Join-Path $dir 'hs.exe'
    if (Test-Path -LiteralPath $destination) { throw "Refusing to overwrite $destination. Move it aside or set HS_INSTALL_DIR." }
    [void][IO.Directory]::CreateDirectory($dir)
    $tmp = Join-Path $dir ('.hs-install-' + [guid]::NewGuid().ToString('N'))
    [void][IO.Directory]::CreateDirectory($tmp)
    $file = Join-Path $tmp 'hs.exe'
    try {
        curl.exe -qfsSL --proto '=https' --retry 3 -o $file "https://github.com/youpele52/harness-sync/releases/download/$tag/$asset"
        if ($LASTEXITCODE -ne 0) { throw "Download failed for $asset" }
        if ((Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash -ne $expected) { throw "SHA-256 mismatch for $asset. Nothing installed." }
        [IO.File]::Move($file, $destination)
    } finally {
        [IO.File]::Delete($file)
        [IO.Directory]::Delete($tmp)
    }
    Write-Output "Installed hs $tag at $destination"
    if (($env:Path -split ';') -notcontains $dir) { Write-Output "Add $dir to PATH before running hs." }
    Write-Output 'Preview with: hs --dry-run'
}

Install-HarnessSync
