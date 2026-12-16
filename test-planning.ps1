# Run against a local cmd/api connected to a migrated, disposable PostgreSQL DB.
# With DEV_MODE=true, ENABLE_ARTICLE_PLANNING=true and INFOCRAFT_PLANNING_TEXT_PROVIDER=mock,
# also set USE_MOCK_IMAGE_ADAPTER=true and run ./test-planning.ps1 -IncludeBatch
# to check approval, generation, reload and explicit Apply through the normal API.
[CmdletBinding()]
param(
    [uri]$ApiBaseUrl = 'http://127.0.0.1:18080',
    [uri]$WebBaseUrl = 'http://localhost:3000',
    [switch]$IncludeBatch
)

$ErrorActionPreference = 'Stop'
if (-not $ApiBaseUrl.IsLoopback -or $ApiBaseUrl.Scheme -notin @('http', 'https')) {
    throw 'Use a local HTTP server connected to an isolated test database.'
}
$api = $ApiBaseUrl.AbsoluteUri.TrimEnd('/')
$owner = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$otherOwner = New-Object Microsoft.PowerShell.Commands.WebRequestSession

function New-Key { [guid]::NewGuid().ToString() }

function Invoke-Api {
    param($Method, $Path, $Body, $Session = $owner)
    $request = @{
        Method = $Method
        Uri = "$api/api/v1$Path"
        WebSession = $Session
        TimeoutSec = 15
    }
    if ($null -ne $Body) {
        $request.ContentType = 'application/json; charset=utf-8'
        $request.Body = [Text.Encoding]::UTF8.GetBytes(($Body | ConvertTo-Json -Depth 12 -Compress))
    }
    Invoke-RestMethod @request
}

function Assert-That {
    param([bool]$Condition, [string]$Message)
    if (-not $Condition) { throw $Message }
}

function Assert-HttpError {
    param([int]$ExpectedStatus, [scriptblock]$Request)
    try {
        $null = & $Request
    } catch {
        if ($null -eq $_.Exception.Response) { throw }
        $actual = [int]$_.Exception.Response.StatusCode
        Assert-That ($actual -eq $ExpectedStatus) "Expected HTTP $ExpectedStatus, got $actual."
        return
    }
    throw "Expected HTTP $ExpectedStatus, got a successful response."
}

function Get-Utf16Index {
    param([string]$Text, [int]$CodePointOffset)
    Assert-That ($CodePointOffset -ge 0) 'Evidence offset is negative.'
    $index = 0
    for ($point = 0; $point -lt $CodePointOffset; $point++) {
        Assert-That ($index -lt $Text.Length) 'Evidence offset is beyond the source.'
        if ([char]::IsSurrogatePair($Text, $index)) { $index += 2 } else { $index++ }
    }
    return $index
}

function Assert-Evidence {
    param($Evidence, $Source)
    Assert-That ($Evidence.sourceId -eq $Source.id) 'Evidence points to a different source.'
    $start = Get-Utf16Index $Source.text $Evidence.start
    $end = Get-Utf16Index $Source.text $Evidence.end
    Assert-That ($start -lt $end) 'Evidence range must be nonempty.'
    $slice = $Source.text.Substring($start, $end - $start)
    Assert-That ([string]::Equals($slice, $Evidence.quote, [StringComparison]::Ordinal)) 'Evidence quote differs from the code-point slice.'
}

function Register-TestUser {
    param($Session, $Email, $Password)
    $null = Invoke-Api Post '/auth/register' @{
        email = $Email; password = $Password; displayName = 'SCRUM-45 Smoke Test'
    } $Session
}

$runId = (New-Key).Substring(0, 12)
$email = "analysis-$runId@example.test"
$password = 'Scrum45-Test-Only!'
Register-TestUser $owner $email $password
$project = (Invoke-Api Post '/projects' @{ name = "SCRUM-45 smoke $runId" }).project
$artifact = (Invoke-Api Post "/projects/$($project.id)/artifacts" @{ name = 'Article analysis' }).artifact
$artifactPath = "/projects/$($project.id)/artifacts/$($artifact.id)"
$planning = "$artifactPath/planning"

$initial = Invoke-Api Get "$planning/workspace"
Assert-That ($initial.articlePlanning.enabled -and $initial.articlePlanning.textProviderMode -eq 'mock') 'Enable article planning with the mock provider before running the smoke test.'
Assert-That ($initial.workspace.version -eq 0 -and $null -eq $initial.workspace.analysisId) 'A new workspace must start empty.'

if ($IncludeBatch) {
    Assert-That ($initial.generationBatch.enabled -and $initial.generationBatch.providerMode -eq 'mock') 'Batch smoke requires the mock image provider and approved-outline wiring.'
}

# Use a JSON escape so this script also runs in Windows PowerShell 5.1 without a BOM.
$sourceText = ConvertFrom-Json '"\ud83d\udccc Ca\u0301c h\u1ed9 ph\u00e2n lo\u1ea1i r\u00e1c.\r\nN\u0103m 2025, c\u00f3 120 h\u1ed9 tham gia. Ph\u01b0\u1eddng m\u1edf 3 \u0111i\u1ec3m thu gom."'
$source = (Invoke-Api Post "$planning/sources" @{
    title = 'SCRUM-45 Unicode'; text = $sourceText; parentSourceId = $null; idempotencyKey = (New-Key)
}).source
Assert-That ([string]::Equals($source.text, $sourceText, [StringComparison]::Ordinal)) 'Source text changed during save.'
$sha256 = [Security.Cryptography.SHA256]::Create()
try {
    $hash = [BitConverter]::ToString($sha256.ComputeHash([Text.Encoding]::UTF8.GetBytes($sourceText)))
    Assert-That ($source.contentHash -ceq $hash.Replace('-', '').ToLowerInvariant()) 'Source hash differs from SHA-256 of the original UTF-8.'
} finally {
    $sha256.Dispose()
}
$brief = (Invoke-Api Post "$planning/briefs" @{
    content = @{
        goal = 'summarize'; audience = 'Residents'; detail = 'standard'
        contentLanguage = 'vi'; mustKeepNotes = @('120', '999999')
        desiredPageCount = $(if ($IncludeBatch) { 2 } else { 'auto' })
    }
    idempotencyKey = (New-Key)
}).brief
$bindInputs = @{
    baseWorkspaceVersion = $initial.workspace.version
    sourceId = $source.id; briefId = $brief.id; analysisId = $null
    directionSetId = $null; directionId = $null; idempotencyKey = (New-Key)
}
$workspace = (Invoke-Api Put "$planning/workspace" $bindInputs).workspace
Assert-That ($workspace.version -eq 1) 'Input bind must increment the version once.'

$enqueue = @{
    sourceId = $source.id; briefId = $brief.id
    baseWorkspaceVersion = $workspace.version; idempotencyKey = (New-Key)
}
$job = (Invoke-Api Post "$planning/analysis-jobs" $enqueue).job
Assert-That ($job.kind -eq 'analysis' -and $job.providerMode -eq 'mock') 'Unexpected job kind or provider mode.'
$deadline = [DateTime]::UtcNow.AddSeconds(45)
while ($job.status -in @('queued', 'running') -and [DateTime]::UtcNow -lt $deadline) {
    Start-Sleep -Milliseconds 500
    $job = (Invoke-Api Get "$planning/jobs/$($job.id)").job
}
Assert-That ($job.status -eq 'succeeded' -and $job.result.resourceType -eq 'analysis') "Analysis did not succeed: $($job.status) $($job.error.code)"
$lookup = Invoke-Api Get "$planning/jobs?kind=analysis&idempotencyKey=$($enqueue.idempotencyKey)"
Assert-That (@($lookup.items).Count -eq 1 -and $lookup.items[0].id -eq $job.id) 'Job lookup by key did not recover the same job.'
$snapshot = (Invoke-Api Get "$planning/analyses/$($job.result.id)").analysis
Assert-That ($snapshot.sourceId -eq $source.id -and $snapshot.briefId -eq $brief.id -and $snapshot.provider.mode -eq 'mock') 'Snapshot lineage or mode is incorrect.'
Assert-That (@($snapshot.units).Count -ge 1 -and @($snapshot.units).Count -le 30) 'Unexpected unit count.'
$foundNumericFact = $false
foreach ($unit in $snapshot.units) {
    Assert-That (@($unit.evidence).Count -ge 1) 'A unit is missing evidence.'
    foreach ($evidence in $unit.evidence) { Assert-Evidence $evidence $source }
    foreach ($fact in $unit.facts) {
        Assert-Evidence $fact.evidence $source
        Assert-That ($fact.evidence.quote.Contains($fact.literal)) 'Fact literal is missing from its quote.'
        if ($fact.literal -eq '120') { $foundNumericFact = $true }
    }
}
Assert-That $foundNumericFact 'The mock must retain the fixture literal 120.'
Assert-That ($snapshot.unmetMustKeepNotes -contains 1) 'The source never mentioned the second note.'
$unbound = (Invoke-Api Get "$planning/workspace").workspace
Assert-That ($unbound.version -eq $workspace.version -and $null -eq $unbound.analysisId) 'Worker changed the active workspace.'

$bindResult = $bindInputs.Clone()
$bindResult.baseWorkspaceVersion = $workspace.version
$bindResult.analysisId = $snapshot.id
$bindResult.idempotencyKey = New-Key
$bound = (Invoke-Api Put "$planning/workspace" $bindResult).workspace
Assert-That ($bound.analysisId -eq $snapshot.id -and $bound.version -eq 2) 'Analysis bind did not persist.'
$replayed = (Invoke-Api Post "$planning/analysis-jobs" $enqueue).job
Assert-That ($replayed.id -eq $job.id) 'Replaying after workspace version changed must return the original job.'
$differentPayload = $enqueue.Clone()
$differentPayload.baseWorkspaceVersion = $bound.version
Assert-HttpError 409 { Invoke-Api Post "$planning/analysis-jobs" $differentPayload }
$stale = $enqueue.Clone()
$stale.idempotencyKey = New-Key
Assert-HttpError 409 { Invoke-Api Post "$planning/analysis-jobs" $stale }

$suggest = @{
    analysisId = $snapshot.id; briefId = $brief.id
    baseWorkspaceVersion = $bound.version; idempotencyKey = (New-Key)
}
$directions = (Invoke-Api Post "$planning/direction-sets" $suggest).directionSet
Assert-That ($directions.catalogVersion -eq 's4-r2') 'Unexpected direction catalog.'
Assert-That ((@($directions.options | ForEach-Object { $_.format }) -join ',') -eq 'statistics,list') 'Expected grounded statistics followed by list fallback.'
foreach ($option in $directions.options) {
    Assert-That ($option.style -eq 'minimal' -and $option.palette -eq 'green') 'Brief defaults were not applied to the direction.'
    Assert-That (@($option.supportingUnitIds).Count -gt 0 -and $option.reason.Length -gt 0) 'A direction is missing its reason or supporting units.'
    foreach ($unitId in $option.supportingUnitIds) {
        Assert-That (@($snapshot.units | Where-Object { $_.id -eq $unitId }).Count -eq 1) 'A direction references a missing analysis unit.'
    }
}
$beforeDirectionBind = (Invoke-Api Get "$planning/workspace").workspace
Assert-That ($beforeDirectionBind.version -eq $bound.version -and $null -eq $beforeDirectionBind.directionId) 'Suggestion creation selected a direction implicitly.'
$pick = $bindResult.Clone()
$pick.baseWorkspaceVersion = $bound.version
$pick.directionSetId = $directions.id
$pick.directionId = $directions.options[0].id
$pick.idempotencyKey = New-Key
$selected = (Invoke-Api Put "$planning/workspace" $pick).workspace
Assert-That ($selected.directionSetId -eq $directions.id -and $selected.directionId -eq $pick.directionId) 'Direction selection was not saved.'
$directionReplay = (Invoke-Api Post "$planning/direction-sets" $suggest).directionSet
Assert-That ($directionReplay.id -eq $directions.id) 'Suggestion replay after selection did not return the same snapshot.'
$readDirection = (Invoke-Api Get "$planning/direction-sets/$($directions.id)").directionSet
Assert-That ($readDirection.catalogVersion -eq $directions.catalogVersion -and $readDirection.options[0].id -eq $directions.options[0].id) 'Direction reload changed the stored catalog or options.'
$invalidPick = $pick.Clone()
$invalidPick.baseWorkspaceVersion = $selected.version
$invalidPick.directionId = 'not-an-option'
$invalidPick.idempotencyKey = New-Key
Assert-HttpError 422 { Invoke-Api Put "$planning/workspace" $invalidPick }
$halfPair = $pick.Clone()
$halfPair.baseWorkspaceVersion = $selected.version
$halfPair.directionSetId = $null
$halfPair.idempotencyKey = New-Key
Assert-HttpError 422 { Invoke-Api Put "$planning/workspace" $halfPair }
$afterInvalid = (Invoke-Api Get "$planning/workspace").workspace
Assert-That ($afterInvalid.version -eq $selected.version -and $afterInvalid.directionId -eq $pick.directionId) 'Rejected selection changed the workspace.'
$jobsAfterDirections = Invoke-Api Get "$planning/jobs?kind=analysis"
Assert-That (@($jobsAfterDirections.items).Count -eq 1) 'Direction suggestion unexpectedly created another analysis job.'

# S4-05 Outline Job Smoke Test
$enqueueOutline = @{
    analysisId = $snapshot.id
    briefId = $brief.id
    directionSetId = $directions.id
    directionId = $pick.directionId
    baseWorkspaceVersion = $selected.version
    idempotencyKey = (New-Key)
}
$outlineJob = (Invoke-Api Post "$planning/outline-jobs" $enqueueOutline).job
Assert-That ($outlineJob.kind -eq 'outline' -and $outlineJob.providerMode -eq 'mock') 'Unexpected outline job kind or provider mode.'
$outlineDeadline = [DateTime]::UtcNow.AddSeconds(45)
while ($outlineJob.status -in @('queued', 'running') -and [DateTime]::UtcNow -lt $outlineDeadline) {
    Start-Sleep -Milliseconds 500
    $outlineJob = (Invoke-Api Get "$planning/jobs/$($outlineJob.id)").job
}
Assert-That ($outlineJob.status -eq 'succeeded' -and $outlineJob.result.resourceType -eq 'outline') "Outline job did not succeed: $($outlineJob.status) $($outlineJob.error.code)"
$outlineLookup = Invoke-Api Get "$planning/jobs?kind=outline&idempotencyKey=$($enqueueOutline.idempotencyKey)"
Assert-That (@($outlineLookup.items).Count -eq 1 -and $outlineLookup.items[0].id -eq $outlineJob.id) 'Outline job lookup by key did not recover the same job.'
$outlineData = Invoke-Api Get "$planning/outlines/$($outlineJob.result.id)"
$outlineSnapshot = $outlineData.outline
Assert-That ($outlineSnapshot.status -eq 'draft' -and $outlineSnapshot.analysisId -eq $snapshot.id) 'Outline candidate status or lineage is incorrect.'
Assert-That (@($outlineSnapshot.pages).Count -ge 1 -and @($outlineSnapshot.pages).Count -le 5) 'Outline page count out of bounds.'
$unboundOutline = (Invoke-Api Get "$planning/workspace").workspace
Assert-That ($null -eq $unboundOutline.outlineId -and $null -eq $unboundOutline.approvedOutlineId) 'Worker auto-bound outline without user approval.'

if ($IncludeBatch) {
    Assert-That (@($outlineSnapshot.pages).Count -eq 2) 'Batch fixture must generate two outline pages.'
    # Legal outline IDs must work through compilation, request recovery and Apply.
    $outlineSnapshot.pages[0].id = '_page-1'
    $outlineSnapshot.pages[1].id = '-page-2'
}

# S4-06 Outline Draft Save & Approval Smoke Test
$draftContent = @{
    pages = $outlineSnapshot.pages
    requiredUnitIds = $outlineSnapshot.requiredUnitIds
    omittedUnits = $outlineSnapshot.omittedUnits
    repetitions = $outlineSnapshot.repetitions
    acknowledgments = $outlineSnapshot.acknowledgments
}
$draftContent.pages[0].title = 'Tiêu đề ảnh đã chỉnh sửa qua smoke test'
$saveDraftReq = @{
    parentOutlineId = $outlineSnapshot.id
    content = $draftContent
    baseWorkspaceVersion = $selected.version
    idempotencyKey = (New-Key)
}
$draftRes = Invoke-Api Post "$planning/outline-drafts" $saveDraftReq
$savedDraft = $draftRes.outline
$draftWs = $draftRes.workspace
Assert-That ($savedDraft.status -eq 'draft' -and $draftWs.version -eq ($selected.version + 1)) 'Draft save failed to increment workspace version or return draft status.'
Assert-That ($draftWs.outlineId -eq $savedDraft.id -and $null -eq $draftWs.approvedOutlineId) 'Draft save failed to bind outlineId or clear approvedOutlineId.'

if ($IncludeBatch) {
    $batchPath = "$planning/generation-batches"
    $unapproved = @{
        approvedOutlineId = $savedDraft.id; contentHash = $savedDraft.contentHash
        baseWorkspaceVersion = $draftWs.version; idempotencyKey = (New-Key)
    }
    Assert-HttpError 422 { Invoke-Api Post $batchPath $unapproved }
    Assert-That (@((Invoke-Api Get $batchPath).items).Count -eq 0) 'An unapproved draft created a batch.'
}

# S4-06 Approve Outline
$approveReq = @{
    contentHash = $savedDraft.contentHash
    baseWorkspaceVersion = $draftWs.version
    acknowledgments = @('custom_content', 'ambiguities', 'unmet_notes')
    idempotencyKey = (New-Key)
}
$appRes = Invoke-Api Post "$planning/outlines/$($savedDraft.id)/approve" $approveReq
$approvedOutline = $appRes.outline
$appWs = $appRes.workspace
Assert-That ($approvedOutline.status -eq 'approved' -and $appWs.approvedOutlineId -eq $savedDraft.id) 'Approval failed to set approved status or bind approvedOutlineId.'
Assert-That ($appWs.version -eq ($draftWs.version + 1)) 'Approval failed to increment workspace version.'

# S4-07: real API startup, durable worker and coordinator, mock image provider.
if ($IncludeBatch) {
    $startRequest = @{
        approvedOutlineId = $approvedOutline.id; contentHash = $approvedOutline.contentHash
        baseWorkspaceVersion = $appWs.version; idempotencyKey = (New-Key)
    }
    $batch = (Invoke-Api Post $batchPath $startRequest).batch
    Assert-That ($batch.providerMode -eq 'mock' -and @($batch.pages).Count -eq 2) 'Expected a two-page mock batch.'
    $replay = (Invoke-Api Post $batchPath $startRequest).batch
    $list = (Invoke-Api Get "${batchPath}?limit=20").items
    Assert-That ($replay.id -eq $batch.id -and @($list).Count -eq 1 -and $list[0].id -eq $batch.id) 'Reload or replay did not recover exactly one batch.'

    $deadline = [DateTime]::UtcNow.AddSeconds(60)
    while ($batch.status -eq 'running' -and [DateTime]::UtcNow -lt $deadline) {
        Start-Sleep -Milliseconds 500
        $batch = (Invoke-Api Get "$batchPath/$($batch.id)").batch
    }
    Assert-That ($batch.status -eq 'completed') "Batch did not complete: $($batch.status) $($batch.pages.error.code)"
    Assert-That (($batch.pages.pageId -join ',') -eq '_page-1,-page-2') 'The approved page IDs were not preserved.'
    Assert-That ($batch.pages[0].imageJobId -ne $batch.pages[1].imageJobId) 'Different pages reused one image job.'
    foreach ($page in $batch.pages) {
        Assert-That ($page.state -eq 'succeeded' -and $page.imageJobId -and $page.assetId -and $page.application -eq 'none') 'Expected generated but unapplied pages.'
        $apply = @{ baseRevision = $page.baseRevision; idempotencyKey = (New-Key) }
        $result = Invoke-Api Post "$batchPath/$($batch.id)/pages/$($page.pageId)/apply" $apply
        $applied = $result.batch.pages[$page.index]
        Assert-That ($applied.application -eq 'applied' -and $result.document.elements[0].assetId -eq $page.assetId) 'Apply did not save the mapped page image.'
    }
    Write-Host '[PASS] Unapproved draft rejected; two mock jobs completed; one batch recovered; both pages explicitly applied.'
}

# S4-06 Editing after approval clears approval
$postApproveDraftReq = @{
    parentOutlineId = $savedDraft.id
    content = $draftContent
    baseWorkspaceVersion = $appWs.version
    idempotencyKey = (New-Key)
}
$postAppDraftRes = Invoke-Api Post "$planning/outline-drafts" $postApproveDraftReq
$postAppWs = $postAppDraftRes.workspace
Assert-That ($null -eq $postAppWs.approvedOutlineId) 'Editing after approval did not clear active approvedOutlineId.'

Register-TestUser $otherOwner "analysis-other-$runId@example.test" $password
Assert-HttpError 404 { Invoke-Api Get "$planning/workspace" $null $otherOwner }
Assert-HttpError 404 { Invoke-Api Get "$planning/jobs?kind=analysis" $null $otherOwner }
Assert-HttpError 404 { Invoke-Api Get "$planning/jobs/$($job.id)" $null $otherOwner }
Assert-HttpError 404 { Invoke-Api Get "$planning/analyses/$($snapshot.id)" $null $otherOwner }
Assert-HttpError 404 { Invoke-Api Get "$planning/direction-sets/$($directions.id)" $null $otherOwner }
Assert-HttpError 404 { Invoke-Api Get "$planning/outlines/$($outlineJob.result.id)" $null $otherOwner }
Assert-HttpError 404 { Invoke-Api Get "$planning/jobs/$($outlineJob.id)" $null $otherOwner }
$after = (Invoke-Api Get $artifactPath).artifact
Assert-That ($after.revision -eq $artifact.revision) 'Analysis changed the document revision.'

Write-Host '[PASS] Analysis, grounded directions, outline generation, draft save, approval, replay, isolation and zero canvas mutation.'
Write-Host "Open $($WebBaseUrl.AbsoluteUri.TrimEnd('/'))${artifactPath}?mode=analysis"
Write-Host "Test login: $email / $password"
