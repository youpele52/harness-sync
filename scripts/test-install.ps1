# Exercise the PowerShell installer with a local build and a mock curl.exe.
$ErrorActionPreference = 'Stop'
$work = Join-Path ([IO.Path]::GetTempPath()) (New-Guid).ToString()
[void][IO.Directory]::CreateDirectory($work)
$env:HS_INSTALL_DIR = Join-Path $work 'test bin'
$binary = Join-Path $work 'local.exe'
go build -mod=readonly -ldflags '-X harness-sync/internal/cli.Version=v0.0.0' -o $binary ./cmd/hs
if ($LASTEXITCODE -ne 0) { throw 'Build failed' }
$hash = (Get-FileHash $binary -Algorithm SHA256).Hash.ToLowerInvariant()
$template = Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot 'install.ps1')
$script = [scriptblock]::Create($template.Replace('@TAG@', 'v0.0.0').Replace('@hs-windows-amd64.exe@', $hash).Replace('@hs-windows-arm64.exe@', $hash))
function curl.exe {
    if ($args[-1] -notmatch '^https://github.com/youpele52/harness-sync/releases/download/v0\.0\.0/hs-windows-(amd64|arm64)\.exe$') { throw 'Wrong URL' }
    [IO.File]::Copy($binary, $args[-2])
    if ($corrupt) { [IO.File]::AppendAllText($args[-2], 'corrupt') }
}
$corrupt = $true
try { & $script; throw 'Accepted corrupt download' } catch { if ($_.Exception.Message -notlike 'SHA-256 mismatch*') { throw } }
$corrupt = $false
& $script
$installed = Join-Path $env:HS_INSTALL_DIR 'hs.exe'
if ((& $installed --version) -ne 'v0.0.0') { throw 'Wrong installed version' }
try { & $script; throw 'Replaced existing hs' } catch { if ($_.Exception.Message -notlike 'Refusing to overwrite*') { throw } }
