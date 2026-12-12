$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath (Join-Path $env:RUNNER_TEMP 'private kit')
foreach ($line in Get-Content SHA256SUMS) {
    if ($line -cnotmatch '^([a-f0-9]{64})  (.+)$') { throw 'Invalid manifest' }
    if ((Get-FileHash -LiteralPath $Matches[2]).Hash -ne $Matches[1]) { throw 'Damaged asset' }
}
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
        if ($args[-1] -like '*page=*') { return ConvertTo-Json -InputObject @($metadata) -Depth 5 }
        return ConvertTo-Json -InputObject $metadata -Depth 5
    }
    if ($args[0] -ne 'release' -or $args[2] -ne "v$version") { throw 'Wrong release' }
    Copy-Item -LiteralPath $args[6] -Destination $args[8]
}
& "$PSScriptRoot/../bootstrap/select.ps1" -Channel prerelease -VerifyOnly
exit 0
