# Image Generation & Asset Service Spec (`image-generation.md`)

Tài liệu này đặc tả kiến trúc, luồng xử lý (sequence diagram), giao diện hợp đồng (`ImageAdapter`, `AssetStore`), kịch bản lỗi, tính đảm bảo Idempotency, và kế hoạch chuyển đổi từ `MockAdapter` sang `GPTi2Adapter`.

---

## 1. Mô tả tổng quan (Overview)

InfoCraft cung cấp tính năng sinh ảnh minh họa AI để chèn trực tiếp vào các phần tử (`kind: image`) trên Canvas đồ họa. Hệ thống áp dụng cơ chế bất đồng bộ (Asynchronous Job Polling) với các tiêu chuẩn:
- **Contract Isolation**: Toàn bộ hệ thống giao tiếp qua interface `ImageAdapter` duy nhất.
- **Cost Saving & Testing (Tuần 1)**: Sử dụng `MockAdapter` trả ảnh placeholder tĩnh (360x360) mà không gọi API tốn chi phí.
- **Storage Independence**: File binary của Asset được lưu ở `AssetStore` (Supabase Storage / Local FileStore), cơ sở dữ liệu chỉ lưu metadata và `storage_path`.

---

## 2. Luồng chính (Main Workflow & Sequence Diagram)

```mermaid
sequenceDiagram
    autonumber
    actor FE as Frontend (Fabric Canvas)
    participant API as Go Backend API
    participant SVC as Image Service
    participant ADP as ImageAdapter (Mock / GPTi2)
    participant STR as AssetStore (Supabase / File)

    FE->>API: POST /api/v1/projects/:id/images/generate<br/>{ targetElementId, prompt, idempotencyKey }
    API->>SVC: GenerateImage(projectID, targetElementID, prompt, idempotencyKey)
    SVC->>ADP: Submit(ctx, req)
    ADP-->>SVC: GenerateResult { ProviderJobID, Status: "pending" }
    SVC-->>API: Job record (status: "pending")
    API-->>FE: 202 Accepted { jobId, status: "pending", providerJobId }

    loop Polling mỗi 2 giây
        FE->>API: GET /api/v1/jobs/:jobId
        API->>SVC: GetJobStatus(ctx, jobId)
        SVC->>ADP: Poll(ctx, providerJobID)
        alt Trạng thái còn Pending
            ADP-->>SVC: GenerateResult { Status: "pending" }
            SVC-->>FE: 200 OK { jobId, status: "pending" }
        else Trạng thái Done
            ADP-->>SVC: GenerateResult { Status: "done", ImageBytes }
            SVC->>STR: Save(ctx, contentHash, mimeType, bytes)
            STR-->>SVC: storagePath
            SVC->>SVC: Tạo Asset record & cập nhật Job (status: "done", resultAssetId)
            SVC-->>FE: 200 OK { jobId, status: "done", resultAssetId, assetUrl }
        end
    end

    FE->>FE: Cập nhật element `assetId` & Render ảnh lên Canvas
```

---

## 3. Endpoints API

### 3.1 Upload Asset thủ công
- **Method & Route**: `POST /api/v1/assets/upload`
- **Content-Type**: `multipart/form-data`
- **Fields**: `file` (binary), `project_id` (optional), `prompt` (optional)
- **Response**: `201 Created`
```json
{
  "assetId": "asset-e3b0c44298fc1c14",
  "url": "/api/v1/assets/asset-e3b0c44298fc1c14",
  "mimeType": "image/png",
  "sizeBytes": 10240,
  "createdAt": "2026-09-20T22:00:00Z"
}
```

### 3.2 Lấy file Asset byte
- **Method & Route**: `GET /api/v1/assets/:id`
- **Response**: `200 OK` với header `Content-Type: image/png` và dữ liệu binary.

### 3.3 Khởi tạo Job sinh ảnh minh họa
- **Method & Route**: `POST /api/v1/projects/:id/images/generate`
- **Request Body**:
```json
{
  "targetElementId": "step-1-image",
  "prompt": "Vẽ hình minh họa quy trình làm việc dạng phẳng 2D",
  "idempotencyKey": "idemp-step1-001"
}
```
- **Response**: `202 Accepted`
```json
{
  "jobId": "job-idemp-step1-001-1758380000",
  "status": "pending",
  "providerJobId": "mock-idemp-step1-001-1758380000"
}
```

### 3.4 Kiểm tra trạng thái Job (Polling)
- **Method & Route**: `GET /api/v1/jobs/:jobId`
- **Response (khi hoàn tất)**: `200 OK`
```json
{
  "jobId": "job-idemp-step1-001-1758380000",
  "status": "done",
  "resultAssetId": "asset-a1b2c3d4e5f67890",
  "assetUrl": "/api/v1/assets/asset-a1b2c3d4e5f67890",
  "createdAt": "2026-09-20T22:00:00Z",
  "updatedAt": "2026-09-20T22:00:02Z"
}
```

---

## 4. Kịch bản lỗi (Error Handling Scenarios)

1. **Provider thất bại (`Status: "failed"`)**:
   - Khi API provider lỗi (timeout, invalid prompt, quota limit): `MockAdapter` / `GPTi2Adapter` trả `GenerateResult{ Status: "failed", Error: "reason" }`.
   - Job status chuyển thành `"failed"`, cập nhật `error_message`. Polling endpoint trả status `"failed"` cùng thông điệp lỗi để Frontend hiển thị toast thông báo.

2. **Mạng đứt quãng khi Polling (Network Interruption)**:
   - Frontend retry sau 2 giây. Do Job record đã được lưu ở Backend, thông tin công việc không bị mất.

3. **Asset Store bị ngắt kết nối (Storage Unavailable)**:
   - Nếu `AssetStore.Save` thất bại khi lưu kết quả sinh ảnh, Job giữ nguyên trạng thái hoặc trả lỗi để lần poll tiếp theo thử lại (Retryable storage write).

---

## 5. Ràng buộc & Đảm bảo Idempotency (Idempotency & Constraints)

1. **Idempotency Key**:
   - Client gửi `idempotencyKey` trong request `POST /generate`.
   - Nếu nhận request trùng `idempotencyKey`, Backend trả lại ngay Job record đang có thay vì tạo lại job mới với provider.

2. **Deduplication qua Content Hash (SHA-256)**:
   - Mọi asset lưu vào `AssetStore` đều dựa trên SHA-256 hash của mảng byte. Nếu 2 request sinh ảnh tạo ra dữ liệu byte hoàn toàn giống nhau, cùng 1 `storagePath` sẽ được tái sử dụng, tiết kiệm dung lượng lưu trữ.

---

## 6. Kế hoạch Swap Provider (`MockAdapter` -> `GPTi2Adapter`)

Khi nhóm sẵn sàng chi ngân sách:
1. Tạo package `internal/images/gpti2` triển khai `GPTi2Adapter` tuân thủ `ImageAdapter`.
2. Thay đổi việc khởi tạo trong `cmd/api/main.go` / `router.go`:
   ```go
   if apiKey := os.Getenv("GPTI2_API_KEY"); apiKey != "" && os.Getenv("USE_REAL_GPTI2") == "true" {
       imgAdapter = gpti2.NewAdapter(apiKey)
   } else {
       imgAdapter = mock.NewMockAdapter("testdata/placeholder.png")
   }
   ```
3. Mọi endpoint, giao tiếp Frontend-Backend và luồng AssetStore giữ nguyên 100%.

---

## 7. Tiêu chí nghiệm thu (Acceptance Criteria)

- [x] Upload 1 file PNG qua `POST /assets/upload` trả về `assetId` và URL truy cập.
- [x] Send `GET /assets/:id` nhận lại dữ liệu byte PNG hợp lệ.
- [x] Request `POST /projects/:id/images/generate` trả status `"pending"` và `jobId`.
- [x] Poll `GET /jobs/:jobId` nhận status `"done"`, `resultAssetId` và `assetUrl`.
- [x] Unit test phủ đầy đủ `ImageAdapter`, `FileStore`, `Service` và `HTTP Handlers` với tỉ lệ pass 100%.
