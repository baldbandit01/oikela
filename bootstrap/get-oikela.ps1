[CmdletBinding()]
param([string]$Resume, [string]$ProviderCA, [string]$TrustedHostKey, [ValidateRange(0,65535)][int]$SshForwardPort, [switch]$RefreshUnclaimed, [switch]$RefreshClaimed, [string]$ArchivePath, [switch]$VerifyOnly)

$ErrorActionPreference = 'Stop'
if (($TrustedHostKey -or $RefreshUnclaimed -or $RefreshClaimed) -and -not $Resume) {
    throw 'Use recovery and refresh options with -Resume and an existing enrollment folder.'
}
# Release construction pins this template to one immutable archive.
$version = '@VERSION@'
$archiveSHA256 = '@SHA256@'
$archiveName = "oikela-$version-windows-amd64.zip"

if ($env:OS -ne 'Windows_NT' -or $env:PROCESSOR_ARCHITECTURE -ne 'AMD64') {
    throw 'Run this launcher in 64-bit PowerShell on a Windows AMD64 workstation.'
}
if ($archiveSHA256 -cnotmatch '^[0-9a-f]{64}$') {
    throw 'This Windows launcher has no verified release archive yet.'
}
foreach ($name in 'ssh.exe', 'ssh-keygen.exe') {
    if (-not (Get-Command $name -CommandType Application -ErrorAction SilentlyContinue)) {
        throw "Install Windows OpenSSH Client before running Oikela ($name is missing)."
    }
}

$work = Join-Path ([IO.Path]::GetTempPath()) ('oikela-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
try {
    $archive = Join-Path $work $archiveName
    if ($PSBoundParameters.ContainsKey('ArchivePath')) {
        if (-not (Test-Path -LiteralPath $ArchivePath -PathType Leaf)) { throw 'Missing staged archive.' }
        Copy-Item -LiteralPath $ArchivePath -Destination $archive
    } else {
        Write-Host "Downloading Oikela $version from the approved release channel..."
        $url = "https://github.com/baldbandit01/oikela/releases/download/v$version/$archiveName"
        & curl.exe --disable --globoff --disallow-username-in-url --fail --silent --show-error --location --max-redirs 3 --proto '=https' --proto-redir '=https' --max-time 600 --output $archive --url $url
        if ($LASTEXITCODE -ne 0) { throw 'Release download failed. Retry or use a verified staged archive.' }
    }
    if ((Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash.ToLowerInvariant() -cne $archiveSHA256) {
        throw 'The Oikela archive SHA-256 does not match the release launcher.'
    }
    Expand-Archive -LiteralPath $archive -DestinationPath $work
    if ((Get-Content -LiteralPath (Join-Path $work 'RELEASE')) -cnotcontains "version=$version") {
        throw 'Unexpected release version.'
    }
    foreach ($entry in Get-Content -LiteralPath (Join-Path $work 'SHA256SUMS')) {
        if ($entry -cnotmatch '^([a-f0-9]{64})  (.+)$') { throw 'Invalid package manifest.' }
        $expected = $Matches[1]
        $file = Join-Path $work $Matches[2]
        if ((Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash -ne $expected) {
            throw 'Damaged installation file.'
        }
    }
    if ($VerifyOnly) {
        Write-Host "Verified Oikela $version"
        return
    }
    $arguments = @('enroll', '--binary', (Join-Path $work 'oikela-linux-amd64'))
    if ($Resume) {
        $arguments += @('--resume', $Resume)
    }
    if ($ProviderCA) {
        $arguments += @('--provider-ca', (Resolve-Path -LiteralPath $ProviderCA).Path)
    }
    if ($TrustedHostKey) {
        $arguments += @('--trusted-host-key', (Resolve-Path -LiteralPath $TrustedHostKey).Path)
    }
    if ($SshForwardPort) {
        $arguments += @('--ssh-forward-port', [string]$SshForwardPort)
    }
    if ($RefreshUnclaimed) {
        $arguments += '--refresh-unclaimed'
    }
    if ($RefreshClaimed) {
        $arguments += '--refresh-claimed'
    }
    & (Join-Path $work 'oikela-enroll.exe') @arguments
    if ($LASTEXITCODE -ne 0) {
        throw "Oikela enrollment ended with exit code $LASTEXITCODE."
    }
} finally {
    Remove-Item -LiteralPath $work -Recurse -Force
}
