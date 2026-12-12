[CmdletBinding()]
param([string]$Channel='stable', [switch]$Public, [switch]$VerifyOnly,
      [string]$ProviderCA, [string]$Resume, [string]$TrustedHostKey,
      [int]$SshForwardPort, [switch]$RefreshUnclaimed, [switch]$RefreshClaimed)
$ErrorActionPreference = 'Stop'
$repo = 'baldbandit01/oikela'
function Read-OikelaRelease([string]$Path) {
    if ($Public) { return Invoke-RestMethod "https://api.github.com/repos/$repo/$Path" }
    $json = gh api --hostname github.com "repos/$repo/$Path"
    if ($LASTEXITCODE) { throw 'Check channel and private access with gh auth status on this workstation.' }
    return ($json | ConvertFrom-Json)
}
$num = '(0|[1-9][0-9]{0,8})'
$stable = "^v$num[.]$num[.]$num"
$experimental = "$stable-(alpha|beta|rc)[.][1-9][0-9]{0,8}\z"
$active = '^v0[.]4[.]0-alpha[.][1-9][0-9]{0,8}\z'
if ($Channel -ceq 'prerelease') {
    $page = 1
    $tags = do {
        $batch = @(Read-OikelaRelease "releases?per_page=100&page=$page")
        $batch | Where-Object { $_.published_at -and $_.draft -eq $false -and $_.prerelease -eq $true -and $_.tag_name -cmatch $active } |
            ForEach-Object { $_.tag_name }
        $page++
    } while ($batch.Count -eq 100)
    $Channel = $tags | Sort-Object { [int]($_.Split('.')[-1]) } | Select-Object -Last 1
    if (!$Channel) { throw 'No published alpha on the active line. Check repository access.' }
}
if ($Channel -ceq 'stable') { $r = Read-OikelaRelease 'releases/latest' }
elseif ($Channel -cmatch ($stable+'\z') -or $Channel -cmatch $experimental) { $r = Read-OikelaRelease "releases/tags/$Channel" }
else { throw 'Choose stable, prerelease or an exact version tag.' }
$tag = $r.tag_name
if ($r.draft -ne $false -or !$r.published_at -or
    ($Channel -ceq 'stable' -and $tag -cnotmatch ($stable+'\z')) -or
    ($Channel -cne 'stable' -and $Channel -cne $tag) -or
    $r.prerelease -ne ($tag -cmatch $experimental)) { throw 'Unexpected release channel.' }
$kit = New-Item -ItemType Directory -Path "oikela-$tag-$([guid]::NewGuid())"
$archive = "oikela-$($tag.Substring(1))-windows-amd64.zip"
foreach ($file in @('get-oikela.ps1', $archive)) {
    $items = @($r.assets | Where-Object { $_.name -ceq $file })
    $a = $items[0]
    if ($items.Count -ne 1 -or $a.state -ne 'uploaded' -or $a.id -notmatch '^\d+$' -or
        $a.digest -cnotmatch '^sha256:[0-9a-f]{64}$') { throw "Missing or ambiguous asset or digest for $file" }
    $path = Join-Path $kit.FullName $file
    if ($Public) {
        Invoke-WebRequest "https://api.github.com/repos/$repo/releases/assets/$($a.id)" -Headers @{Accept='application/octet-stream'} -OutFile $path
    } else {
        gh release download $tag --repo "github.com/$repo" --pattern $file --dir $kit.FullName
        if ($LASTEXITCODE) { throw 'Download failed. Check gh auth status and retry.' }
    }
    if ((Get-FileHash -LiteralPath $path).Hash -ne $a.digest.Substring(7)) { throw "Damaged $file" }
}
Write-Host "Selected $tag. Keep $kit for offline use."
$params = @{}
foreach ($key in $PSBoundParameters.Keys) {
    if ($key -notin @('Channel','Public')) { $params[$key] = $PSBoundParameters[$key] }
}
$tokens = @{}
try {
    foreach ($key in 'GH_TOKEN','GITHUB_TOKEN','GH_ENTERPRISE_TOKEN','GITHUB_ENTERPRISE_TOKEN') {
        $tokens[$key] = [Environment]::GetEnvironmentVariable($key)
        [Environment]::SetEnvironmentVariable($key, $null)
    }
    & (Join-Path $kit.FullName 'get-oikela.ps1') -ArchivePath (Join-Path $kit.FullName $archive) @params
} finally {
    foreach ($key in $tokens.Keys) { [Environment]::SetEnvironmentVariable($key, $tokens[$key]) }
}
