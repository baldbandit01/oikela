$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath (Join-Path $env:RUNNER_TEMP 'private kit')
foreach ($line in Get-Content SHA256SUMS) {
    if ($line -cnotmatch '^([a-f0-9]{64})  (.+)$') { throw 'Invalid manifest' }
    if ((Get-FileHash -LiteralPath $Matches[2]).Hash -ne $Matches[1]) { throw 'Damaged asset' }
}
$setupVersion = & .\Oikela-Setup.exe -version
if ($LASTEXITCODE -or $setupVersion -cne ((Get-Content RELEASE)[0]).Substring(8)) { throw 'Wrong setup version' }
$zip = (Get-Item .\*-windows-amd64.zip).FullName
$before = @(Get-ChildItem $env:TEMP -Directory -Filter 'oikela-*').Count
Set-Content broken.zip 'truncated'
try {
    .\get-oikela.ps1 -ArchivePath .\broken.zip -VerifyOnly
    throw 'Accepted damaged ZIP'
} catch {
    if ($_.Exception.Message -notlike '*SHA-256 does not match*') { throw }
}
.\get-oikela.ps1 -ArchivePath $zip -VerifyOnly
if (@(Get-ChildItem $env:TEMP -Directory -Filter 'oikela-*').Count -ne $before) { throw 'Temporary kit leaked' }
Expand-Archive -LiteralPath $zip -DestinationPath 'enrollment files'
$help = & '.\enrollment files\oikela-enroll.exe' enroll --help 2>&1 | Out-String
if ($LASTEXITCODE -ne 1 -or $help -notmatch 'Usage of enroll') { throw 'Unexpected enrollment help' }
# Exercise the selector against the exact staged package before publication.
$version = ((Get-Content RELEASE)[0]).Substring(8)
$assets = foreach ($name in @('get-oikela.ps1', (Split-Path $zip -Leaf))) {
    @{ name=$name; id=1; state='uploaded'; digest='sha256:'+(Get-FileHash $name).Hash.ToLowerInvariant() }
}
$metadata = @{ tag_name="v$version"; draft=$false; published_at='today'; prerelease=$true; assets=$assets }
function gh {
    $global:LASTEXITCODE = 0
    if ($args[0] -eq 'api') {
        if ($probe -and $args[-1] -like '*page=1') {
            $older = $metadata.Clone()
            $older.tag_name = 'v0.4.0-alpha.9'
            return ConvertTo-Json -InputObject (@($older) * 100) -Depth 5
        }
        if ($probe -and $args[-1] -like '*page=2') {
            $later = $metadata.Clone()
            $later.tag_name = 'v0.4.0-alpha.10'
            $invalid = $metadata.Clone()
            $invalid.tag_name = 'v0.4.0-alpha.011'
            return ConvertTo-Json -InputObject @($later, $invalid) -Depth 5
        }
        if ($args[-1] -like '*/tags/v0.4.0-alpha.10' -and $probe) {
            throw 'Selected alpha.10'
        }
        if ($args[-1] -like '*page=*') { return ConvertTo-Json -InputObject @($metadata) -Depth 5 }
        return ConvertTo-Json -InputObject $metadata -Depth 5
    }
    if ($args[0] -ne 'release' -or $args[2] -ne "v$version") { throw 'Wrong release' }
    Copy-Item -LiteralPath $args[6] -Destination $args[8]
}
$selector = "$PSScriptRoot/../bootstrap/select.ps1"
$probe = $true
try {
    & $selector -Channel prerelease -VerifyOnly
    throw 'Wrong numeric order'
} catch {
    if ($_.Exception.Message -ne 'Selected alpha.10') { throw }
}
$probe = $false
try {
    & $selector -VerifyOnly
    throw 'Stable fell back to alpha'
} catch {
    if ($_.Exception.Message -ne 'Unexpected release channel.') { throw }
}
& $selector -Channel prerelease -VerifyOnly
exit 0
