param(
    [string]$InstallDir = (Join-Path $env:LOCALAPPDATA 'Programs\vii'),
    [string]$ReleaseBaseUrl = 'https://github.com/tnkqq/vii/releases/latest/download',
    [switch]$NoPath
)

$ErrorActionPreference = 'Stop'
$repo = 'tnkqq/vii'
$asset = 'vii-windows-amd64.zip'
$defaultReleaseBase = 'https://github.com/tnkqq/vii/releases/latest/download'
$InstallDir = [IO.Path]::GetFullPath($InstallDir)
$workDir = Join-Path ([IO.Path]::GetTempPath()) ('vii-install-' + [guid]::NewGuid().ToString('N'))
$staged = $null
New-Item -ItemType Directory -Path $workDir | Out-Null

function Get-Asset([string]$Name) {
    $destination = Join-Path $workDir $Name
    if (Test-Path -LiteralPath $ReleaseBaseUrl -PathType Container) {
        Copy-Item -LiteralPath (Join-Path $ReleaseBaseUrl $Name) -Destination $destination
        return
    }
    try {
        Invoke-WebRequest -Uri ($ReleaseBaseUrl.TrimEnd('/') + '/' + $Name) -OutFile $destination -UseBasicParsing
    } catch {
        if ($ReleaseBaseUrl -ne $defaultReleaseBase) {
            throw "Could not download $Name from $ReleaseBaseUrl"
        }
        if (-not (Get-Command gh -ErrorAction SilentlyContinue)) {
            throw "Could not download $Name. Push a v* tag and wait for the Release workflow: https://github.com/$repo/actions"
        }
        if (Test-Path -LiteralPath $destination) {
            Remove-Item -LiteralPath $destination -Force
        }
        & gh release download --repo $repo --pattern $Name --dir $workDir
        if ($LASTEXITCODE -ne 0) {
            throw "Could not download $Name from GitHub Release. Push a v* tag and wait for the Release workflow: https://github.com/$repo/actions"
        }
    }
}

try {
    Get-Asset $asset
    Get-Asset 'SHA256SUMS'

    $expected = $null
    $pattern = '^([0-9a-fA-F]{64})\s+' + [regex]::Escape($asset) + '$'
    foreach ($line in Get-Content -LiteralPath (Join-Path $workDir 'SHA256SUMS')) {
        if ($line -match $pattern) {
            $expected = $Matches[1]
            break
        }
    }
    if (-not $expected) {
        throw "SHA256SUMS does not contain a valid checksum for $asset"
    }
    $actual = (Get-FileHash -LiteralPath (Join-Path $workDir $asset) -Algorithm SHA256).Hash
    if (-not [string]::Equals($actual, $expected, [StringComparison]::OrdinalIgnoreCase)) {
        throw "Checksum mismatch for $asset"
    }

    Expand-Archive -LiteralPath (Join-Path $workDir $asset) -DestinationPath $workDir -Force
    $extracted = Join-Path $workDir 'vii.exe'
    if (-not (Test-Path -LiteralPath $extracted -PathType Leaf)) {
        throw 'The archive does not contain vii.exe'
    }
    & $extracted --help *> $null
    if ($LASTEXITCODE -ne 0) {
        throw 'The downloaded vii.exe cannot start'
    }

    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    $target = Join-Path $InstallDir 'vii.exe'
    $staged = Join-Path $InstallDir ('.vii-install-' + [guid]::NewGuid().ToString('N') + '.exe')
    Copy-Item -LiteralPath $extracted -Destination $staged
    if ([IO.File]::Exists($target)) {
        $backup = Join-Path $InstallDir ('.vii-backup-' + [guid]::NewGuid().ToString('N') + '.exe')
        try {
            [IO.File]::Replace($staged, $target, $backup)
        } catch {
            if (Test-Path -LiteralPath $backup) {
                Remove-Item -LiteralPath $backup -Force
            }
            [IO.File]::Move($target, $backup)
            try {
                [IO.File]::Move($staged, $target)
            } catch {
                [IO.File]::Move($backup, $target)
                throw
            }
        }
        Remove-Item -LiteralPath $backup -Force -ErrorAction SilentlyContinue
    } else {
        [IO.File]::Move($staged, $target)
    }
    $staged = $null

    if (-not $NoPath) {
        $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
        if (@($userPath -split ';') -notcontains $InstallDir) {
            $newUserPath = if ($userPath) { $userPath.TrimEnd(';') + ';' + $InstallDir } else { $InstallDir }
            [Environment]::SetEnvironmentVariable('Path', $newUserPath, 'User')
        }
        if (@($env:Path -split ';') -notcontains $InstallDir) {
            $env:Path = $env:Path.TrimEnd(';') + ';' + $InstallDir
        }
    }
    Write-Host "Installed $target"
    if ($NoPath) {
        Write-Host "Add $InstallDir to PATH to run vii from any directory."
    } else {
        Write-Host 'The vii command is available in this PowerShell session. Open new windows to refresh PATH elsewhere.'
    }
} finally {
    if ($staged -and (Test-Path -LiteralPath $staged)) {
        Remove-Item -LiteralPath $staged -Force
    }
    Remove-Item -LiteralPath $workDir -Recurse -Force
}
