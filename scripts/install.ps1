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
    if ($env:HS_UPGRADE -and $env:HS_UPGRADE -notin @('0','1')) { throw 'HS_UPGRADE must be 0 or 1.' }
    if ($env:HS_UPGRADE -eq '1') {
        if (-not (Test-Path -LiteralPath $destination -PathType Leaf)) { throw 'Upgrade requires an existing hs.exe.' }
    } elseif (Test-Path -LiteralPath $destination) {
        throw "Refusing to overwrite $destination. Use HS_UPGRADE=1 for a verified upgrade."
    }
    [void][IO.Directory]::CreateDirectory($dir)
    $tmp = Join-Path $dir ('.hs-install-' + [guid]::NewGuid().ToString('N'))
    [void][IO.Directory]::CreateDirectory($tmp)
    $file = Join-Path $tmp 'hs.exe'
    try {
        curl.exe -qfsSL --proto '=https' --retry 3 -o $file "https://github.com/youpele52/harness-sync/releases/download/$tag/$asset"
        if ($LASTEXITCODE -ne 0) { throw "Download failed for $asset" }
        if ((Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash -ne $expected) { throw "SHA-256 mismatch for $asset. Nothing installed." }
        & $file __install-release $dir $tag $expected
        if ($LASTEXITCODE -ne 0) { throw "hs installation or skill refresh failed (exit $LASTEXITCODE)." }
    } finally {
        [IO.File]::Delete($file)
        [IO.Directory]::Delete($tmp)
    }
    if (($env:Path -split ';') -notcontains $dir) { Write-Output "Add $dir to PATH before running hs." }
    Write-Output 'Preview with: hs --dry-run'
}

Install-HarnessSync
