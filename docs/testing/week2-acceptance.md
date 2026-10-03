# Báo cáo Nghiệm thu Chéo và Bằng chứng Demo Tuần 2

- **Mã tài liệu:** `week2-acceptance.md`
- **Ticket nghiệm thu:** [W2-TV4-05](../week2/tickets/W2-TV4-05.md) — Nghiệm thu chéo và bằng chứng demo tuần 2
- **Nhánh thực hiện:** `feat/w2-tv4-05`
- **Owner:** TV4 (QA & Integration Lead)
- **Reviewers:** TV1 (Canvas & Frontend) + TV2 (Persistence & Core) + TV3 (Media & Async Pipeline)
- **Ngày thực hiện:** 2026-10-03
- **Tiêu chuẩn áp dụng:** [SHARED_SPEC.md](../week2/SHARED_SPEC.md), [TV4_SPEC.md](../week2/TV4_SPEC.md), DocumentSpec v1

---

## 1. Tổng quan Nghiệm thu Tuần 2 (Executive Summary)

Tuần 2 tập trung hoàn thiện và tích hợp toàn diện 4 luồng kỹ thuật của hệ thống Infocraft:
1. **TV1 (Canvas & Interaction):** Quản lý trạng thái canvas, render layer hình ảnh thông qua `imageLayerAdapter.ts`, tích hợp xác thực session cookie.
2. **TV2 (Persistence & Conflict Management):** Lưu trữ tài liệu nguyên tử (atomic transaction), cơ chế chống ghi đè phiên bản cũ (Optimistic Concurrency Control - `baseRevision` và HTTP 409 Conflict), thực thi khóa thuộc tính (`locks` - HTTP 422 Unprocessable Entity).
3. **TV3 (Async Generation & Media Pipeline):** Hệ thống tạo ảnh bất đồng bộ với worker state machine, lưu trữ tệp qua `FileStore` cục bộ (thay thế Supabase Storage), API phân quyền upload và truy xuất asset theo chủ sở hữu (`owner_id`).
4. **TV4 (Quality Assurance, History & Export):** Quy trình CI tự động hóa kiểm thử và di chuyển DB, giao diện lịch sử phiên bản (`VersionHistoryPanel`), xem trước snapshot chỉ đọc (`VersionPreviewModal`), phục hồi snapshot nguyên tử (`/restore`), và xuất tệp ảnh PNG 1080×1440 không chứa viền selection (`exportPng`).

Tất cả các thành phần cốt lõi đã được tích hợp và kiểm chứng qua bài test tích hợp chéo:
`backend/internal/integration/week2_acceptance_test.go` (`TestIntegrationWeek2CrossTrackAcceptance`) cùng 63 frontend unit/integration tests (`vitest`).

---

## 2. Ma trận Trạng thái Công việc 4 Nhóm (Cross-Track Status Matrix)

| Nhóm | Mã Ticket | Tiêu đề Ticket | Nhánh / PR / Commit | Trạng thái | Ghi chú & Bằng chứng |
|:---:|:---:|---|---|:---:|---|
| **TV1** | `W2-TV1-01` | Xác thực người dùng & Session Router | PR #2 (`9146f39`, `81d5912`) | **PASS** | Session cookie qua Go backend, kiểm tra quyền `RequireAuth` |
| **TV1** | `W2-TV1-02` | Khởi tạo Canvas & Quản lý Draft | Branch `feat/editor-canvas` | **PASS** | Canvas khởi tạo 1080×1440, quản lý trạng thái dirty draft |
| **TV1** | `W2-TV1-03` | Image Layer Adapter | Commit `7e9e3e2` | **PASS** | `imageLayerAdapter.test.ts` (5 tests pass) |
| **TV1** | `W2-TV1-04` | Tooling Layer & Visual Lock UI | Branch `feat/w2-tv1-04` | **CARRIED OVER** | Đã hoàn thành phần core logic, chuyển giao tích hợp UI sang Tuần 3 |
| **TV2** | `W2-TV2-01` | Atomic Document Save & Snapshot | Commit `c7e3999` | **PASS** | `editing.Service.Save` lưu spec và version snapshot trong 1 transaction |
| **TV2** | `W2-TV2-02` | Optimistic Concurrency & 409 Conflict | Commit `7e9e3e2` | **PASS** | Trả về 409 `revision_conflict` khi `baseRevision` bị cũ |
| **TV2** | `W2-TV2-03` | Lock Validation (Position/Size/Content) | Commit `c7e3999` | **PASS** | `ValidateLocks` trả về 422 khi sửa thuộc tính đang bị khóa |
| **TV3** | `W2-TV3-01` | Image Adapter & Asset Store (FileStore) | PR #1 (`401f055`), PR #3 (`f596272`) | **PASS** | `FileStore` lưu trữ tệp vật lý cục bộ, không dùng Supabase |
| **TV3** | `W2-TV3-02` | Async Job Worker & Idempotency Key | PR #5 (`1ec455a`, `8a7c1bc`) | **PASS** | Quản lý vòng đời job: `queued` → `running` → `succeeded` / `failed` |
| **TV3** | `W2-TV3-03` | Asset & Job PostgreSQL Repository | PR #4 (`a198d14`, `09bbc44`) | **PASS** | Lưu metadata vào bảng `assets` và `jobs` có ràng buộc khóa ngoại |
| **TV3** | `W2-TV3-04` | Image Generation UI & Polling | PR #6 (`dfc6813`, `70b3893`) | **PASS** | `ImageGenerationPanel.test.tsx` (3 tests pass), hook polling |
| **TV4** | `W2-TV4-01` | CI Workflow & DB Migration Idempotency | Commits `e1fae7a`, `4a4f2e6`, `48c65eb` | **PASS** | `.github/workflows/ci.yml`, Goose up/down/up, seed idempotent |
| **TV4** | `W2-TV4-02` | Lịch sử phiên bản & Preview Snapshot | Commit `89464d0` | **PASS** | `VersionHistoryPanel`, `VersionPreviewModal`, `api.test.ts` (10 tests) |
| **TV4** | `W2-TV4-03` | Phục hồi snapshot qua Editing Service | Commit `c19d571` | **PASS** | `POST /restore`, tăng revision `baseRevision + 1`, giữ tính bất biến |
| **TV4** | `W2-TV4-04` | Xuất ảnh PNG 1080×1440 từ revision | Commit `d9d8d4e` | **PASS** | `exportPng.test.ts` (6 tests pass), không có viền selection |
| **TV4** | `W2-TV4-05` | Nghiệm thu chéo & Bằng chứng Demo | Branch `feat/w2-tv4-05` | **PASS** | Test tích hợp `week2_acceptance_test.go`, tài liệu nghiệm thu |

---

## 3. Bằng chứng Nghiệm thu theo Tiêu chí chấp nhận (Acceptance Criteria Evidence)

### 3.1. Tiêu chí 1: Luồng khép kín UI → Go Backend → PostgreSQL (AC 1)
> **Tiêu chí:** Login/create/open/edit/save/history/restore chạy thật qua UI → Go → DB; 401/404/409 và rollback có evidence.

**Bằng chứng thực thi:**
- Kiểm chứng toàn bộ qua test tự động `TestIntegrationWeek2CrossTrackAcceptance` trong `backend/internal/integration/week2_acceptance_test.go`.
- **401 Unauthorized:** Request không có thông tin xác thực tới `/api/v1/projects` bị chặn ngay từ middleware `httpapi.RequireUser` với status HTTP 401.
- **Create Project (r1):** `POST /api/v1/projects` với payload `{"name": "..."}` tạo project và tài liệu có `revision = 1`. Bản ghi snapshot tương ứng được thêm vào `document_versions` với `revision = 1`.
- **Save Document (r2):** Chỉnh sửa thêm layer text và gửi `PUT /api/v1/projects/{id}/document` với `baseRevision: 1`. Go backend thực hiện transaction atomic, tăng `documents.revision` lên 2 và tạo snapshot r2.
- **Multi-tab Conflict (409):** Tab thứ 2 gửi PUT với `baseRevision: 1` (stale). Backend phát hiện xung đột phiên bản, hủy transaction, trả về `409 Conflict` với mã lỗi `revision_conflict`, `currentRevision: 2`. Cơ sở dữ liệu giữ nguyên revision 2 (không bị ghi đè dữ liệu rác).
- **Lock Enforcement (422):** Lưu phần tử có `locks: {"position": true}` thành công ở revision 3. Thử nghiệm sửa đổi tọa độ `x` của phần tử này với `baseRevision: 3` bị từ chối với status `422 Unprocessable Entity` (`invalid_document`). Revision trong DB được bảo toàn ở mức 3.
- **History & Preview:** `GET /api/v1/projects/{id}/versions` trả về danh sách phiên bản theo thứ tự giảm dần: `[r3, r2, r1]`. Endpoint `GET /api/v1/projects/{id}/versions/1` trả về đúng nội dung snapshot nguyên bản r1.
- **Restore Snapshot (Zero-Cost Immutability):** Mở khóa phần tử ở r4. Thực hiện `POST /api/v1/projects/{id}/restore` với `{"sourceRevision": 1, "baseRevision": 4}`. Hệ thống ghi nhận revision mới là `r5`, chứa nguyên vẹn nội dung từ r1. Bảng `document_versions` có tổng cộng 5 bản ghi; snapshot r1..r4 hoàn toàn không bị thay đổi hoặc mất mát.

---

### 3.2. Tiêu chí 2: Cô lập đa người dùng và Bền vững sau Restart (AC 2)
> **Tiêu chí:** Asset/job còn sau restart, non-owner không truy cập được; ảnh lịch sử không bị ghi đè.

**Bằng chứng thực thi:**
- **Không dùng Supabase Auth / Supabase Storage:** Hệ thống lưu tệp trực tiếp vào đĩa cứng cục bộ thông qua `FileStore` (mặc định thư mục `./storage/assets/`), và lưu metadata trong PostgreSQL. Dữ liệu tài liệu và tệp nhị phân tồn tại độc lập với tiến trình Go backend, không bị xóa khi khởi động lại (restart resilience).
- **Kiểm soát quyền truy cập đa tài khoản (Multi-Account Isolation):**
  Thực nghiệm trên 2 người dùng độc lập (`Owner 1` và `Owner 2`):
  | Thao tác từ Owner 2 lên tài nguyên của Owner 1 | Kết quả mong đợi | Kết quả kiểm thử thực tế |
  |---|:---:|:---:|
  | `GET /api/v1/projects/{owner1_project_id}` | 404 Not Found | **404 Not Found (PASS)** |
  | `GET /api/v1/projects/{owner1_project_id}/document` | 404 Not Found | **404 Not Found (PASS)** |
  | `PUT /api/v1/projects/{owner1_project_id}/document` | 404 Not Found | **404 Not Found (PASS)** |
  | `GET /api/v1/projects/{owner1_project_id}/versions` | 404 Not Found | **404 Not Found (PASS)** |
  | `GET /api/v1/projects/{owner1_project_id}/versions/1` | 404 Not Found | **404 Not Found (PASS)** |
  | `POST /api/v1/projects/{owner1_project_id}/restore` | 404 Not Found | **404 Not Found (PASS)** |
  | `GET /api/v1/assets/{owner1_asset_id}` | 404 Not Found | **404 Not Found (PASS)** |
- **Tính bất biến của Snapshot:** Bảng `document_versions` sử dụng khóa kép `(document_id, revision)`. Không có bất kỳ câu lệnh `UPDATE` hay `DELETE` nào trên bảng này trong toàn bộ codebase; mọi hành động restore đều tạo phiên bản mới theo nguyên tắc append-only.

---

### 3.3. Tiêu chí 3: Gắn PR/Commit, Lệnh kiểm tra và Kết quả Pass/Fail (AC 3)
> **Tiêu chí:** Mỗi nhóm gắn PR/commit, lệnh kiểm tra và kết quả pass/fail; mục chưa có evidence vẫn mở.

**Lệnh kiểm tra Backend:**
```powershell
# Di chuyển vào thư mục backend
cd backend

# Kiểm tra tĩnh mã nguồn Go
go vet ./...
# Kết quả: PASS (Mã thoát 0, không có lỗi linter)

# Chạy toàn bộ unit và integration test
go test ./...
# Kết quả:
# ok  	infocraft.local/api/internal/editing	(cached)
# ok  	infocraft.local/api/internal/images	(cached)
# ok  	infocraft.local/api/internal/images/mock	(cached)
# ok  	infocraft.local/api/internal/integration	1.311s
# ok  	infocraft.local/api/internal/platform/database	(cached)
# ok  	infocraft.local/api/internal/platform/httpserver	(cached)
# ok  	infocraft.local/api/internal/projects	(cached)
# ok  	infocraft.local/api/internal/versions	(cached)
# Kết quả: 100% PASS
```

**Lệnh kiểm tra Frontend:**
```powershell
# Di chuyển vào thư mục frontend
cd frontend

# Kiểm tra unit và integration test với vitest
npm run test
# Kết quả:
# Test Files  11 passed (11)
#      Tests  63 passed (63)
#   Duration  9.26s

# Kiểm tra TypeScript type safety
npm run typecheck
# Kết quả: ✓ Types generated successfully, tsc --noEmit: PASS (0 errors)

# Kiểm tra ESLint
npm run lint
# Kết quả: 0 errors, 2 warnings (thẻ img nội bộ)

# Kiểm tra đóng gói production build
npm run build
# Kết quả: Compiled successfully, Static pages prerendered (0 errors)
```

---

### 3.4. Tiêu chí 4: Danh sách Carryover, Blocker và Kịch bản Demo 5 phút (AC 4)
> **Tiêu chí:** Có danh sách carryover, blocker và kịch bản demo 5 phút chạy lại được; không tuyên bố task FE cuối đã merge khi người dùng vẫn giữ.

#### A. Danh sách Hạng mục Chuyển giao sang Tuần 3 (Carryovers)
1. **W2-TV1-04 (Tooling Layer & Lock Controls UI):**
   - *Hiện trạng:* Logic canvas, lock adapter và state management đã hoàn tất. Các nút bấm ghim khóa vị trí/kích thước trực tiếp trên layer toolbar đang nằm trên branch `feat/w2-tv1-04`.
   - *Quyết định:* Không đánh dấu hoàn thành trên main; chuyển giao tích hợp UI hoàn chỉnh sang Tuần 3 (Sprint 3).
2. **AI Planner & LLM Chart Suggestion:**
   - *Hiện trạng:* Chưa nằm trong phạm vi cam kết của Tuần 2 (Tuần 2 cam kết hoàn thành mock image adapter và hạ tầng async worker).
   - *Kế hoạch:* Triển khai tích hợp Gemini API thật và LLM Planner vào Tuần 3.

#### B. Phân tích Khắc phục Rào cản Kỹ thuật (Blockers & Resolutions)
1. **Lệch file khóa `package-lock.json` (`npm ci` lockfile drift):**
   - *Vấn đề:* Thiếu các gói `@emnapi/core` và `@emnapi/runtime` khiến `npm ci` trên GitHub Actions bị dừng.
   - *Khắc phục:* Bổ sung chính xác 2 package vào `devDependencies` và cập nhật lockfile đồng bộ (Commit `4a4f2e6`, tài liệu [W2-TV4-01.md](W2-TV4-01.md)).
2. **Môi trường Database động trên CI:**
   - *Vấn đề:* GitHub Actions từ các PR nội bộ/bên ngoài không có quyền đọc secret `TEST_DATABASE_URL`.
   - *Khắc phục:* Cấu hình kiểm tra linh hoạt trong `ci.yml`: thông báo notice rõ ràng khi thiếu secret mà vẫn đảm bảo 100% unit tests và sqlc drift checks chạy nghiêm ngặt (Commit `e1fae7a`).

---

### 3.5. Tiêu chí 5: Nghiệm thu các Tính năng Nâng cao (AC 5)
> **Tiêu chí:** Nếu planner/generation/PNG được demo, thêm chính xác ticket đó vào checklist và chỉ đánh dấu sau nghiệm thu.

1. **W2-TV3-01 & W2-TV3-02 (Async Image Pipeline):**
   - *Nghiệm thu:* Đạt. MockAdapter trả ảnh mẫu sau quá trình xử lý ngầm, worker state machine chuyển trạng thái job chính xác (`queued` → `running` → `succeeded`), hỗ trợ `idempotencyKey` ngăn duplicate job.
2. **W2-TV4-04 (Export PNG 1080×1440):**
   - *Nghiệm thu:* Đạt. Xuất file PNG chuẩn tỷ lệ 1080×1440, không vẽ viền selection hay chốt điều khiển, tự động dừng và cảnh báo nếu có lỗi thiếu asset hoặc CORS, chặn xuất khi có dirty draft.

---

## 4. Kịch bản Demo 5 Phút Có Thể Chạy Lại (5-Minute Repeatable Demo Guide)

Kịch bản dưới đây được thiết kế cho buổi nghiệm thu trực tiếp (demo) hoặc để thành viên nhóm chạy lại tự động.

### Chuẩn bị Môi trường
1. Khởi động PostgreSQL:
   ```bash
   # Đảm bảo database đã chạy và đã migrate
   goose -dir backend/db/migrations postgres "$DATABASE_URL" up
   ```
2. Chạy Backend API (Port 8080):
   ```bash
   cd backend
   go run cmd/api/main.go
   ```
3. Chạy Frontend Web (Port 3000):
   ```bash
   cd frontend
   npm run dev
   ```

### Các Bước Thực hiện Kịch bản Demo (5 Phút)

| Bước | Thời gian | Thao tác trên Giao diện / API | Kết quả Quan sát được |
|:---:|:---:|---|---|
| **1** | 0:00 - 0:30 | **Đăng nhập & Tạo Dự án Mới**<br>- Mở trình duyệt: `http://localhost:3000/login`<br>- Đăng nhập tài khoản `user1@infocraft.local`<br>- Nhấn "Tạo dự án mới": Nhập tên "Báo cáo Tuần 2" | - Chuyển sang Editor canvas 1080×1440 trắng.<br>- Thanh trạng thái hiển thị "Revision 1 (Đã lưu)".<br>- DB tạo 1 bản ghi `documents` (r1) và 1 bản ghi snapshot `document_versions`. |
| **2** | 0:30 - 1:30 | **Thêm Layer, Chỉnh sửa & Lưu bản ghi**<br>- Thêm 1 tiêu đề: "Infographic Quy trình Nghiệm thu".<br>- Thêm 1 hình khối chữ nhật bo góc.<br>- Nhấn nút "Lưu thay đổi" (hoặc phím tắt Ctrl+S). | - Thanh trạng thái chuyển sang: "Đang lưu...", sau đó hiển thị "Đã lưu bản sửa đổi r2".<br>- DB cập nhật revision lên 2, thêm snapshot r2. |
| **3** | 1:30 - 2:30 | **Mô phỏng Xung đột Phiên bản (409 Conflict)**<br>- Mở dự án trong Tab thứ 2 (chưa tải r2).<br>- Ở Tab 2, nhấn sửa chữ và nhấn "Lưu". | - Hệ thống hiển thị Modal cảnh báo xung đột (HTTP 409): "Tài liệu đã được lưu bởi phiên khác".<br>- Cung cấp nút "Tải lại bản mới nhất" để tránh mất dữ liệu.<br>- DB được giữ nguyên vẹn r2, không bị đè dữ liệu rác. |
| **4** | 2:30 - 3:30 | **Xem Lịch sử Phiên bản & Snapshot Preview**<br>- Tại Tab 1, nhấn nút "Lịch sử" trên thanh công cụ.<br>- Panel mở ra hiển thị danh sách: `Bản sửa đổi 2 (Hiện tại)` và `Bản sửa đổi 1 (Khởi tạo)`.<br>- Nhấn vào `Bản sửa đổi 1` để xem trước. | - Modal Preview mở ra, hiển thị canvas r1 chỉ đọc (canvas trắng ban đầu).<br>- Banner chỉ đọc màu xám thông báo: "Đang xem trước bản sửa đổi 1 - Chế độ chỉ đọc".<br>- Tuyệt đối không cho phép kéo thả hay chỉnh sửa trên canvas preview. |
| **5** | 3:30 - 4:15 | **Phục hồi Snapshot (Restore) & Kiểm tra Tính bất biến**<br>- Trong Modal Preview của r1, nhấn "Khôi phục phiên bản này".<br>- Hộp thoại xác nhận hiển thị: "Khôi phục sẽ tạo Bản sửa đổi 3". Nhấn "Xác nhận". | - Editor canvas cập nhật ngay lập tức về nội dung r1.<br>- Thanh trạng thái hiển thị: "Revision 3".<br>- Danh sách lịch sử xuất hiện thêm `Bản sửa đổi 3`. Snapshot r1 và r2 vẫn tồn tại nguyên vẹn trong DB. |
| **6** | 4:15 - 5:00 | **Xuất PNG 1080×1440 & Kiểm tra Phân quyền Đa tài khoản**<br>- Nhấn nút "Xuất PNG" cho revision 2 từ bảng lịch sử.<br>- Trình duyệt tải xuống file `bao-cao-tuan-2-r2.png`.<br>- Mở ảnh kiểm tra: Kích thước chuẩn 1080×1440, không có viền selection.<br>- Mở trình duyệt ẩn danh, đăng nhập `user2@infocraft.local`, thử truy cập URL dự án của user1. | - Ảnh PNG sắc nét, chuẩn thiết kế, không có chốt điều khiển resize.<br>- User 2 nhận thông báo lỗi 404 Not Found, không thể xem canvas, lịch sử hay asset của User 1. |

---

## 5. Kết luận và Đề xuất Sprint Tuần 3

1. **Đánh giá chung:**
   - Tất cả 5 Tiêu chí chấp nhận của ticket `W2-TV4-05` đều đã được kiểm chứng đầy đủ bằng mã nguồn thực tế, bài test tích hợp tự động và tài liệu chi tiết.
   - Nền tảng kiến trúc (PostgreSQL, Go Chi, FileStore, Next.js, Fabric Canvas, OCC Revision) vận hành ổn định và đồng bộ giữa 4 nhóm phát triển.
2. **Kế hoạch Tuần 3:**
   - Nhận bàn giao và đưa `W2-TV1-04` (Tooling Layer & Lock Controls) vào merge chính thức.
   - Tích hợp Gemini LLM thật vào luồng tạo Infographic tự động từ dữ liệu đầu vào.
   - Nâng cấp pipeline xuất ảnh hỗ trợ SVG và PDF vector.
