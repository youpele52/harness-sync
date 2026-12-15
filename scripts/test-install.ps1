# Run on Windows in a fresh PowerShell process. All downloads use local fixtures.
$ErrorActionPreference = 'Stop'
$work = Join-Path ([IO.Path]::GetTempPath()) (New-Guid).ToString()
[void][IO.Directory]::CreateDirectory($work)
$binary = Join-Path $work 'local.exe'
$previous = Join-Path $work 'previous.exe'
$overlay = Join-Path $work 'overlay.json'
$guide = Join-Path $work 'previous.md'
$utf8 = [Text.UTF8Encoding]::new($false)
[IO.File]::WriteAllText($guide, "# Previous operating guide`n", $utf8)
[IO.File]::WriteAllText($overlay, (@{Replace=@{'skills/harness-sync/SKILL.md'=$guide}} | ConvertTo-Json -Depth 3), $utf8)
go build -mod=readonly -overlay $overlay -ldflags '-X harness-sync/internal/cli.Version=v0.0.0' -o $previous ./cmd/hs
if ($LASTEXITCODE -ne 0) { throw 'Previous fixture build failed' }
go build -mod=readonly -ldflags '-X harness-sync/internal/cli.Version=v0.0.1' -o $binary ./cmd/hs
if ($LASTEXITCODE -ne 0) { throw 'Build failed' }
$hash = (Get-FileHash $binary -Algorithm SHA256).Hash.ToLowerInvariant()
$oldHash = (Get-FileHash $previous -Algorithm SHA256).Hash.ToLowerInvariant()
$template = Get-Content -Raw -LiteralPath (Join-Path $PSScriptRoot 'install.ps1')
$script = [scriptblock]::Create($template.Replace('@TAG@', 'v0.0.1').Replace('@hs-windows-amd64.exe@', $hash).Replace('@hs-windows-arm64.exe@', $hash))
function curl.exe {
    if ($args[-1] -notmatch '^https://github.com/youpele52/harness-sync/releases/download/v0\.0\.1/hs-windows-(amd64|arm64)\.exe$') { throw 'Wrong URL' }
    [IO.File]::Copy($binary, $args[-2])
    if ($corrupt) { [IO.File]::AppendAllText($args[-2], 'corrupt') }
    $global:LASTEXITCODE = 0
}
function Expect-Failure([string]$message) {
    try { & $script } catch {
        if ($_.Exception.Message -notlike $message) { throw }
        return
    }
    throw "Installer succeeded unexpectedly: $message"
}
$env:USERPROFILE = Join-Path $work 'home'
$env:APPDATA = Join-Path $work 'appdata'
$env:LOCALAPPDATA = Join-Path $work 'local'
$env:XDG_CONFIG_HOME = Join-Path $work 'config'
$env:CLAUDE_CONFIG_DIR = Join-Path $work 'claude'
$env:CODEX_HOME = Join-Path $work 'codex'
$env:PI_CODING_AGENT_DIR = Join-Path $work 'pi'
$env:HS_STATE_DIR = Join-Path $work 'state'
$env:HS_INSTALL_DIR = Join-Path $work 'test bin'
$env:HS_UPGRADE = '0'
$corrupt = $true
Expect-Failure 'SHA-256 mismatch*'
$corrupt = $false
& $script
$installed = Join-Path $env:HS_INSTALL_DIR 'hs.exe'
if ((& $installed --version) -ne 'v0.0.1') { throw 'Wrong installed version' }
if (Test-Path -LiteralPath $env:HS_STATE_DIR) { throw 'Fresh install wrote sync state' }
Expect-Failure 'Refusing to overwrite*'
$env:HS_INSTALL_DIR = Join-Path $work 'upgrade bin'
[void][IO.Directory]::CreateDirectory($env:HS_INSTALL_DIR)
$installed = Join-Path $env:HS_INSTALL_DIR 'hs.exe'
& $previous __install-release $env:HS_INSTALL_DIR v0.0.0 $oldHash
if ($LASTEXITCODE -ne 0) { throw 'Failed to prepare old installation' }
foreach ($target in 'opencode','claude-code','codex') {
    & $installed skill install --target $target --yes --state-dir $env:HS_STATE_DIR
    if ($LASTEXITCODE -ne 0) { throw "Could not register $target" }
}
$original = Join-Path $env:XDG_CONFIG_HOME 'opencode\skills\harness-sync\SKILL.md'
$edited = Join-Path $env:CLAUDE_CONFIG_DIR 'skills\harness-sync\SKILL.md'
$deleted = Join-Path $env:USERPROFILE '.agents\skills\harness-sync'
if ((Get-Content -Raw -LiteralPath $original) -notmatch 'Previous operating guide') { throw 'Old fixture not embedded' }
[IO.File]::AppendAllText($edited,'Personal edits')
$editHash = (Get-FileHash $edited).Hash
[IO.Directory]::Move($deleted, (Join-Path $work 'removed'))
$env:HS_UPGRADE = '1'
$marker = Join-Path $env:HS_STATE_DIR 'watch-active.json'
[IO.File]::WriteAllText($marker,'test')
Expect-Failure 'hs installation or skill refresh failed*'
[IO.File]::Delete($marker)
$corrupt = $true
Expect-Failure 'SHA-256 mismatch*'
$corrupt = $false
if ((Get-FileHash $installed).Hash -ne $oldHash) { throw 'Blocked upgrade changed hs.exe' }
& $script
if ((& $installed --version) -ne 'v0.0.1') { throw 'Wrong upgraded version' }
if ((Get-Content -Raw -LiteralPath $original) -match 'Previous operating guide') { throw 'Skill did not refresh' }
if ((Get-FileHash $edited).Hash -ne $editHash -or (Test-Path -LiteralPath $deleted)) { throw 'Changed edited or missing skill' }
& $script
$backups = @(Get-ChildItem -LiteralPath (Join-Path $env:HS_INSTALL_DIR '.hs-install') -Filter 'previous-*.exe')
if ($backups.Count -ne 1 -or (Get-FileHash $backups[0].FullName).Hash -ne $oldHash) { throw 'Previous executable not retained' }
[IO.File]::AppendAllText($installed, 'modified')
$modifiedHash = (Get-FileHash $installed).Hash
Expect-Failure 'hs installation or skill refresh failed*'
if ((Get-FileHash $installed).Hash -ne $modifiedHash) { throw 'Replaced a modified installation' }
# The Actions pwsh wrapper propagates the last native exit even after a caught error.
$global:LASTEXITCODE = 0
Write-Output 'Verified offline installation and upgrade on Windows.'
