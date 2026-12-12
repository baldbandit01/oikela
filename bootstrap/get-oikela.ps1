[CmdletBinding()]
param([string]$Resume, [string]$ProviderCA, [string]$TrustedHostKey, [ValidateRange(0,65535)][int]$SshForwardPort, [switch]$RefreshUnclaimed, [switch]$RefreshClaimed)

$ErrorActionPreference = 'Stop'
if (($TrustedHostKey -or $RefreshUnclaimed -or $RefreshClaimed) -and -not $Resume) {
    throw 'Use recovery and refresh options with -Resume and an existing enrollment folder.'
}
# Advance these together after verifying the Forgejo download and source tag.
$version = '0.2.20'
$archiveSHA256 = 'a0fba88b0436acddabf544928e20dcc6c89c5049acfd932c0f689470060958ae'
$registry = $env:OIKELA_RELEASE_PACKAGE_BASE
$registryUri = $null
if (-not [Uri]::TryCreate($registry, [UriKind]::Absolute, [ref]$registryUri) -or $registryUri.Scheme -ne 'https' -or -not $registryUri.Host -or $registryUri.UserInfo -or $registryUri.Query -or $registryUri.Fragment) {
    throw 'Set OIKELA_RELEASE_PACKAGE_BASE to the approved HTTPS package base.'
}
$registry = $registry.TrimEnd('/')
$archiveName = "oikela-$version-windows-amd64.zip"

if ($env:OS -ne 'Windows_NT' -or $env:PROCESSOR_ARCHITECTURE -ne 'AMD64') {
    throw 'Run this launcher in 64-bit PowerShell on a Windows AMD64 workstation.'
}
if ($archiveSHA256 -cnotmatch '^[0-9a-f]{64}$') {
    throw 'This Windows launcher has no verified release archive yet.'
}
foreach ($name in 'ssh.exe', 'ssh-keygen.exe') {
    if (-not (Get-Command $name -CommandType Application -ErrorAction SilentlyContinue)) {
        throw "Enable the Windows OpenSSH Client before running Oikela ($name is missing)."
    }
}

$work = Join-Path ([IO.Path]::GetTempPath()) ('oikela-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
try {
    $archive = Join-Path $work $archiveName
    Write-Host "Downloading Oikela $version from the approved release channel..."
    Invoke-WebRequest -UseBasicParsing -MaximumRedirection 0 -Uri "$registry/$version/$archiveName" -OutFile $archive
    if ((Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash.ToLowerInvariant() -cne $archiveSHA256) {
        throw 'The Oikela archive SHA-256 does not match the release launcher.'
    }
    Expand-Archive -LiteralPath $archive -DestinationPath $work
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
