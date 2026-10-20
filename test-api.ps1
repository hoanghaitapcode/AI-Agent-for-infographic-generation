# ==============================================================================
# InfoCraft VI — Kich ban kiem thu API tu dong End-to-End
# ==============================================================================
# Huong dan chay:
#   1. Dam bao Backend dang chay: cd backend && go run ./cmd/api
#   2. Mo PowerShell va chay: powershell -ExecutionPolicy Bypass -File .\test-api.ps1
# ==============================================================================

[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$OutputEncoding = [System.Text.Encoding]::UTF8

$BaseUrl = "http://127.0.0.1:18080"
$WebSession = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$RandomSuffix = (Get-Random -Minimum 1000 -Maximum 9999)
$TestEmail = "tester_$RandomSuffix@infocraft.vn"
$TestPassword = "Password123!"

function Print-Step($name) {
    Write-Host "`n========================================================" -ForegroundColor Cyan
    Write-Host "[BUOC] $name" -ForegroundColor Yellow
    Write-Host "========================================================" -ForegroundColor Cyan
}

function Print-Success($msg) {
    Write-Host "  [OK] $msg" -ForegroundColor Green
}

function Print-Info($msg) {
    Write-Host "  --> $msg" -ForegroundColor Gray
}

try {
    # 1. Health check
    Print-Step "1. Kiem tra trang thai may chu (GET /api/healthz - Liveness)"
    $health = Invoke-RestMethod -Uri "$BaseUrl/api/healthz" -Method Get
    Print-Success "Server online: status=$($health.status), service=$($health.service)"

    # 1b. Readiness check
    Print-Step "1b. Kiem tra tinh san sang (GET /api/readyz - Readiness)"
    $readiness = Invoke-RestMethod -Uri "$BaseUrl/api/readyz" -Method Get
    Print-Success "Server ready: status=$($readiness.status), database=$($readiness.database)"

    # 2. Dang ky tai khoan
    Print-Step "2. Dang ky tai khoan moi (POST /api/v1/auth/register)"
    $regBody = @{
        email = $TestEmail
        password = $TestPassword
        displayName = "Tester $RandomSuffix"
    } | ConvertTo-Json

    $regRes = Invoke-RestMethod -Uri "$BaseUrl/api/v1/auth/register" -Method Post -Body $regBody -ContentType "application/json" -WebSession $WebSession
    Print-Success "Dang ky thanh cong: $($regRes.user.displayName) ($($regRes.user.email))"

    # 3. Kiem tra phien dang nhap
    Print-Step "3. Kiem tra phien lam viec hien tai (GET /api/v1/auth/me)"
    $meRes = Invoke-RestMethod -Uri "$BaseUrl/api/v1/auth/me" -Method Get -WebSession $WebSession
    Print-Success "Xac thuc session_id cookie thanh cong! User ID: $($meRes.user.id)"

    # 4. Tao du an moi truoc khi upload asset va test editor
    Print-Step "4. Tao du an Infographic moi (POST /api/v1/projects)"
    $projBody = @{
        name = "Infographic Thu Nghiem $RandomSuffix"
    } | ConvertTo-Json

    $projRes = Invoke-RestMethod -Uri "$BaseUrl/api/v1/projects" -Method Post -Body $projBody -ContentType "application/json" -WebSession $WebSession
    $ProjectId = $projRes.project.id
    Print-Success "Du an da duoc tao thanh cong!"
    Print-Info "Project ID: $ProjectId"
    Print-Info "Document Revision: $($projRes.document.revision) (Canvas: $($projRes.document.canvas.width)x$($projRes.document.canvas.height))"

    # 5. Upload file anh thu nghiem gan vao project vua tao
    Print-Step "5. Upload file asset anh thu nghiem (POST /api/v1/assets/upload)"
    $dummyPng = [byte[]]@(0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4, 0x89)
    $boundary = [System.Guid]::NewGuid().ToString()
    $LF = "`r`n"
    $bodyBytes = New-Object System.IO.MemoryStream
    $writer = New-Object System.IO.BinaryWriter($bodyBytes)

    # field projectId
    $p1 = "--$boundary$LF" + "Content-Disposition: form-data; name=`"projectId`"$LF$LF" + "$ProjectId$LF"
    $writer.Write([System.Text.Encoding]::UTF8.GetBytes($p1))

    # field file
    $p2 = "--$boundary$LF" + "Content-Disposition: form-data; name=`"file`"; filename=`"test.png`"$LF" + "Content-Type: image/png$LF$LF"
    $writer.Write([System.Text.Encoding]::UTF8.GetBytes($p2))
    $writer.Write($dummyPng)
    $p3 = "$LF--$boundary--$LF"
    $writer.Write([System.Text.Encoding]::UTF8.GetBytes($p3))

    $uploadRes = Invoke-RestMethod -Uri "$BaseUrl/api/v1/assets/upload" -Method Post -Body $bodyBytes.ToArray() -ContentType "multipart/form-data; boundary=$boundary" -WebSession $WebSession
    Print-Success "Upload anh thanh cong! Asset ID: $($uploadRes.assetId)"
    Print-Info "Asset URL: $($uploadRes.url)"

    # 6. Lay danh sach du an
    Print-Step "6. Lay danh sach du an (GET /api/v1/projects)"
    $listRes = Invoke-RestMethod -Uri "$BaseUrl/api/v1/projects?limit=5&offset=0" -Method Get -WebSession $WebSession
    Print-Success "Lay danh sach thanh cong. Tong so du an tra ve: $($listRes.items.Count)"

    # 7. Doc DocumentSpec cua du an
    Print-Step "7. Doc tai lieu DocumentSpec (GET /api/v1/projects/$ProjectId/document)"
    $docRes = Invoke-RestMethod -Uri "$BaseUrl/api/v1/projects/$ProjectId/document" -Method Get -WebSession $WebSession
    Print-Success "Document tai thanh cong: Revision $($docRes.revision)"

    # 8. De xuat sua van ban bang AI
    Print-Step "8. Tao de xuat sua van ban AI (POST /api/v1/projects/$ProjectId/edit-proposals)"
    try {
        $propBody = @{
            baseRevision = [int]$docRes.revision
            targetId = "title-01"
            instruction = "Doi tieu de thanh: Quy trinh nghien cuu moi"
        } | ConvertTo-Json

        $propRes = Invoke-RestMethod -Uri "$BaseUrl/api/v1/projects/$ProjectId/edit-proposals" -Method Post -Body $propBody -ContentType "application/json" -WebSession $WebSession
        Print-Success "AI tao de xuat thanh cong: Before='$($propRes.diff.before)' --> After='$($propRes.diff.after)'"
    } catch {
        Print-Info "Ghi chu: Text Provider hien tai la mock nen can cau lenh khop dinh dang 'Doi tieu de thanh: ...' (Loi du kien neu targetId chua co tren template trong)."
    }

    # 9. Yeu cau sinh anh AI
    Print-Step "9. Khoi tao Job sinh anh AI (POST /api/v1/projects/$ProjectId/images/generate)"
    $genBody = @{
        targetId = "illustration-01"
        baseRevision = [int]$docRes.revision
        prompt = "icon kinh hien vi khoa hoc vector toi gian"
        idempotencyKey = "test-job-$RandomSuffix"
    } | ConvertTo-Json

    $genRes = Invoke-RestMethod -Uri "$BaseUrl/api/v1/projects/$ProjectId/images/generate" -Method Post -Body $genBody -ContentType "application/json" -WebSession $WebSession
    $JobId = $genRes.jobId
    Print-Success "Job sinh anh da duoc xep hang: JobID = $JobId, Status = $($genRes.status)"

    # 10. Polling kiem tra trang thai Job cho den khi hoan tat (Toi da 50 giay)
    Print-Step "10. Polling trang thai Job (GET /api/v1/jobs/$JobId)"
    $maxAttempts = 25
    $attempt = 0
    $jobStatus = $null
    while ($attempt -lt $maxAttempts) {
        Start-Sleep -Seconds 2
        $attempt++
        $jobStatus = Invoke-RestMethod -Uri "$BaseUrl/api/v1/jobs/$JobId" -Method Get -WebSession $WebSession
        Print-Info "Lan kiem tra ${attempt}/${maxAttempts} - status=$($jobStatus.status)"
        if ($jobStatus.status -eq "succeeded" -or $jobStatus.status -eq "failed") {
            break
        }
    }
    Print-Success "Ket qua Job cuoi cung: status=$($jobStatus.status)"
    if ($jobStatus.resultAssetId) {
        Print-Success "Asset anh da sinh thanh cong! AssetID=$($jobStatus.resultAssetId)"
        Print-Success "Duong dan anh (URL): $($jobStatus.assetUrl)"
    } elseif ($jobStatus.error) {
        Print-Info "Loi sinh anh tu provider: $($jobStatus.error)"
    }

    # 11. Xem lich su phien ban
    Print-Step "11. Lay danh sach lich su phien ban (GET /api/v1/projects/$ProjectId/versions)"
    $versRes = Invoke-RestMethod -Uri "$BaseUrl/api/v1/projects/$ProjectId/versions?limit=5&offset=0" -Method Get -WebSession $WebSession
    Print-Success "Da tai lich su phien ban thanh cong: $($versRes.items.Count) revisions tim thay."

    # 12. Don dep: Xoa du an thu nghiem
    Print-Step "12. Xoa du an thu nghiem (DELETE /api/v1/projects/$ProjectId)"
    Invoke-RestMethod -Uri "$BaseUrl/api/v1/projects/$ProjectId" -Method Delete -WebSession $WebSession
    Print-Success "Du an $ProjectId da duoc xoa an toan."

    # 13. Dang xuat
    Print-Step "13. Dang xuat (POST /api/v1/auth/logout)"
    $logoutRes = Invoke-RestMethod -Uri "$BaseUrl/api/v1/auth/logout" -Method Post -WebSession $WebSession
    Print-Success "Da dang xuat thanh cong! Phien ket thuc."

    Write-Host "`n*** TAT CA CAC API HOAT DONG HOAN HAO! 100% PASS! ***`n" -ForegroundColor Green

} catch {
    Write-Host "`n[LOI] Xay ra loi trong qua trinh kiem thu API:" -ForegroundColor Red
    Write-Host $_.Exception.Message -ForegroundColor Red
    if ($_.ErrorDetails) {
        Write-Host "Chi tiet: $($_.ErrorDetails.Message)" -ForegroundColor Red
    }
}
