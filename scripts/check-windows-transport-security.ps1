[CmdletBinding()]
param()
$ErrorActionPreference = 'Stop'
# Read-only diagnostic. Never modifies Defender, launches FRP, or treats
# an absent detection as proof that the transport is approved or safe.
try {
    $status = Get-MpComputerStatus -ErrorAction Stop
    $records = @(Get-MpThreat -ErrorAction Stop | Where-Object {
        $_.ThreatName -match '^(PUA|HackTool):Win(32|64)/FRProxy(?:[!].*)?$'
    })
    $active = @($records | Where-Object { $_.IsActive -eq $true })
    $state = 'REVIEW_REQUIRED'
    $code = 4
    if ($active.Count -gt 0) {
        $state = 'BLOCKED_SECURITY_POLICY'
        $code = 3
    } elseif ($status.AntivirusEnabled -eq $true -and $status.RealTimeProtectionEnabled -eq $true) {
        $state = 'NO_ACTIVE_FRPROXY_RECORD_NOT_CLEARED'
        $code = 0
    }
    [ordered]@{
        state = $state
        checked_at = [DateTimeOffset]::UtcNow.ToString('o')
        antivirus_enabled = $status.AntivirusEnabled
        realtime_enabled = $status.RealTimeProtectionEnabled
        signature_version = $status.AntivirusSignatureVersion
        product_version = $status.AMProductVersion
        active_classifications = @($active | ForEach-Object {
            [ordered]@{ name = $_.ThreatName; id = $_.ThreatID; executed = $_.DidThreatExecute }
        })
        scope = 'Machine-wide FRProxy records only; no file or execution clearance'
        review_url = 'https://www.microsoft.com/en-us/wdsi/filesubmission'
    } | ConvertTo-Json -Depth 5
    exit $code
} catch {
    '{"state":"REVIEW_REQUIRED","reason":"Defender diagnostics unavailable; no security policy was changed"}'
    exit 4
}
