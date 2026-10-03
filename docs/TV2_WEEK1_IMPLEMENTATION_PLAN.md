# Kế hoạch triển khai tuần 1 — Thành viên 2

Ngày lập: 19/09/2026. Ngày 1–5 dưới đây là ngày làm việc tương đối, chưa ấn định lịch bắt đầu.

**Kết quả bạn cần bàn giao:** một dự án có thể tạo, mở, sửa nội dung và lưu xuống Supabase PostgreSQL; mở lại không mất dữ liệu; mỗi lần lưu tạo đúng một revision và snapshot; thao tác từ bản cũ bị từ chối. Bạn trực tiếp làm backend Go và phần FE lưu tài liệu/hiển thị xung đột, phối hợp với canvas của TV1.

Đây là kế hoạch, chưa phải chức năng đã triển khai. Chỉ bổ sung tài liệu; chưa cài DB, dependency hoặc tạo API.

## 1. Căn cứ và phạm vi

- Tài liệu chính cho tuần này: [INFOCRAFT_WEEK1_GUIDE.md](../INFOCRAFT_WEEK1_GUIDE.md), mục TV2-1 đến TV2-4 và cổng nghiệm thu Ngày 5.
- Định hướng dài hạn: [phân công 4 người](phan_cong_cong_viec_4_nguoi.md), TV2 phụ trách chỉnh sửa và bảo toàn thành phần.
- Hiện trạng đã đọc: `backend/go.mod`, `backend/cmd/api/main.go`, router Go, `frontend/package.json`, cấu hình rewrite và README các module.

| Phần | Bạn chịu trách nhiệm tuần 1 | Phối hợp |
|---|---|---|
| Schema, migration, seed | Thiết kế, viết SQL, kiểm tra trên Supabase project test | TV1 review user/Auth mapping; TV3 review assets/jobs; TV4 review version |
| DocumentSpec | Schema, fixture text/shape/image, quy tắc revision | TV1 chuyển đổi DocumentSpec ↔ Fabric |
| Project API | Create/list/get/delete có kiểm tra owner | TV1 làm màn hình project và auth |
| Document API | GET/PUT, validation, transaction, snapshot | TV4 review; dùng chung cơ chế ghi khi làm restore sau này |
| Version API | List và đọc snapshot trong tuần 1 | TV4 phụ trách hướng phát triển lịch sử/restore |
| FE nhỏ của bạn | API client cho document, nút lưu, trạng thái revision, xử lý 409 | TV1 cung cấp canvas và state tài liệu |
| Tài liệu | ERD, mô hình revision, ví dụ request/response, kết quả kiểm tra | Các thành viên review phần giao nhau |

Tuần này chưa triển khai chat sửa bằng AI, edit planner, diff nâng cao, restore, autosave hoặc undo/redo. Các phần này đi sau nền lưu tài liệu. GPTi2 dùng mock do TV3 phụ trách.

## 2. Chốt các điểm lệch trước khi code — 30–45 phút

Các quyết định dưới đây là **đề xuất để nhóm thống nhất**, không phải những thay đổi đã được cả nhóm thông qua.

| Điểm chưa thống nhất | Đề xuất thực hiện |
|---|---|
| Đầu hướng dẫn ghi TV2 làm auth; mục TV1-2 giao auth cho TV1 | **Tuần 2 đã chốt:** không dùng Supabase Auth. TV1 làm login/logout với Go session cookie HttpOnly và bảng `public.users`; TV2 chỉ làm schema dữ liệu nghiệp vụ và seed project/document. Không dùng JWT Supabase hay chạy hai cơ chế auth song song. |
| Phân công cũ giao canvas cho TV2; hướng dẫn tuần 1 giao spike cho TV1 | Tuần 1 TV1 làm canvas spike, TV2 làm lưu tài liệu và UI trạng thái lưu. Cuối tuần bàn giao adapter/state để TV2 tiếp tục editor tuần 2. |
| Hướng dẫn có `contracts/`, `deploy/` ở root; repo yêu cầu tách FE/BE | Đề xuất contract chung ở `docs/contracts/`, SQL ở `backend/db/`; TV4 chọn vị trí Compose trong backend và ghi lệnh từ đúng thư mục. Không tạo project npm ở root. |
| Ví dụ dùng `PORT=8080`, starter đọc `API_ADDR` và chạy 18080 | Giữ local `API_ADDR=127.0.0.1:18080`; TV4 đặt `API_ADDR=0.0.0.0:18080` trong container và đồng bộ proxy. Chưa cần đổi code sang biến PORT. |
| Health ví dụ có `/health`, `/api/v1/health`; hiện tại là `/api/healthz` | Giữ endpoint hiện có; thống nhất probe với TV4. Các API nghiệp vụ mới dùng `/api/v1`. |
| Hướng dẫn cũ có Docker/CI mẫu dùng Go 1.23, Node 22; repo khai báo Go 1.27.0/toolchain 1.27.1, Node 24 trong README | Bỏ Docker. TV4 đồng bộ CI với Supabase project test và secrets; TV2 ghi phiên bản Goose/sqlc đã chạy được để cả nhóm dùng cùng. |
| Seed trong hướng dẫn có `elements: []`, tài khoản Auth chưa có UUID | Bảng `public.users` lưu `id`, `email`, `password_hash`, `display_name`, `status` — không có `auth_user_id`. Seed dùng UUID cố định; tài khoản seed bị `disabled` và không thể đăng nhập. Fixture có text tiếng Việt + shape + image. Asset ảnh thật được TV3 cấp khi tích hợp. |
| Hướng dẫn nói 409 thì retry bằng revision mới | Không tự thay revision rồi gửi lại toàn bộ bản cũ: sẽ ghi đè thay đổi của người khác. Giữ bản nháp, báo xung đột, cho tải bản mới có xác nhận bỏ nháp. |
| Supabase đã có database nhưng migration/seed vẫn chạy thủ công | TV4 tài liệu hóa project dev/test và secrets; TV2 cung cấp lệnh Goose/seed chạy được từ máy thành viên và seed chạy lại an toàn. Không chạy migration test trên project dev dùng chung. |

> **Cập nhật tuần 2:** Mỗi project có **một document** trong MVP. Auth dùng opaque
> session cookie HttpOnly (Go + `public.users`), không phải Supabase Auth JWT.
> TV1 cung cấp middleware `authenticate`; TV2 đăng ký API dưới middleware này.
> DTO và mã lỗi thống nhất theo SHARED_SPEC.

## 3. Khối lượng và lịch triển khai

Ước tính **24–28 giờ tập trung**, chưa tính thời gian học Go/SQL từ đầu. Bảng dưới là 24 giờ công việc; dành thêm 2–4 giờ dự phòng lỗi tích hợp. Đây là khối lượng lớn hơn mức 12–15 giờ/tuần trong phân công chung. Nếu chỉ có 15 giờ, cần thống nhất chia lại việc ở mục 10 ngay đầu tuần.

| Ngày | Ticket và thời lượng | Thứ tự thực hiện | Sản phẩm bàn giao / tiêu chí xong |
|---|---|---|---|
| 1 | W1-TV2-01 — Contract, 1,5 giờ | Chốt phạm vi → ERD nháp → DocumentSpec text/shape/image → request/response và fixture | TV1 có fixture để dựng canvas ngay; TV3 biết cách gắn assetId; ghi các quyết định ở mục 2 |
| 1 | W1-TV2-02 — Migration, 3 giờ | Viết migration 6 bảng → bổ sung ràng buộc/index → chạy up trên DB dev trống | Migration chạy được; schema sẵn sàng review đầu Ngày 2; thông báo các tên bảng/cột cho cả nhóm |
| 2 | W1-TV2-03 — Seed + sqlc, 4 giờ | Review schema → cấu hình sqlc/pgx → viết query → generate → seed user/project/document/snapshot r1 | Seed chạy lại không nhân đôi hoặc ghi đè tài liệu đã sửa; TV1 đăng nhập được khi auth nối xong |
| 3 | W1-TV2-04 — Project APIs, 4 giờ | Service + handler → ownership → create/list/get/delete → tích hợp middleware TV1 | Tạo project sinh kèm document r1 và snapshot trong transaction; CRUD đúng owner; GET document seed hoạt động |
| 4 | W1-TV2-05 — Save + versions, 5 giờ | Validator → transaction lưu → version endpoints → test xung đột/rollback | PUT tăng revision đúng; hai request cùng baseRevision chỉ một thành công; snapshot đúng trạng thái vừa lưu |
| 5 | W1-TV2-06 — FE + tích hợp, 3 giờ | Nối GET/PUT với canvas → nút lưu → trạng thái lỗi/409 → thử reload và 2 tab | Luồng UI → Go → PostgreSQL chạy thật; giữ draft khi lỗi; không báo lưu thành công sớm |
| 5 | W1-TV2-07 — Nghiệm thu + tài liệu, 3,5 giờ | Chạy ca kiểm tra → thử checkout/môi trường sạch với TV4 → hoàn thiện ERD/spec → demo | Có bằng chứng từng ca pass/fail; bàn giao PR và hướng dẫn cho TV1/TV3/TV4 |

**Mốc giao sớm:** fixture cuối Ngày 1; schema được review đầu Ngày 2; seed + query cuối Ngày 2; project API + GET document cuối Ngày 3; PUT/version API cuối Ngày 4. Không đợi Ngày 5 mới gửi API cho FE.

Nếu Supabase project chưa sẵn: tiếp tục contract, SQL, sqlc và validator độc lập. Integration test chạy trên project Supabase test hoặc database PostgreSQL test riêng trước nghiệm thu. Nếu auth chưa xong: dùng identity giả chỉ trong test, không thêm đường bỏ qua auth vào server demo.

## 4. File sẽ tạo hoặc cập nhật

Đây là cấu trúc dự kiến khi triển khai; các file mới bên dưới chưa được tạo bởi kế hoạch này.

```text
backend/
  db/
    migrations/00001_init.sql
    queries/{projects,documents,versions}.sql
    seed.sql
  sqlc.yaml
  internal/
    platform/database/                 # TV1 điều phối pool; TV2 phối hợp
    platform/dbgen/                    # code sqlc sinh, không sửa tay
    projects/{handler,service}.go
    editing/{handler,service,spec,validator}.go
    editing/service_test.go
    editing/service_integration_test.go
    versions/{handler,repository}.go   # TV2 tuần 1, TV4 review và tiếp quản
    platform/httpserver/router.go      # chỉ đăng ký route/dependency cần thiết
  cmd/api/main.go                      # nhận pool/service; phối hợp TV1
  .env.example                        # bổ sung DATABASE_URL
  README.md                           # migrate/seed/generate/test
frontend/src/features/editor/
  api/documents.ts
  hooks/useDocumentPersistence.ts
  components/SaveDocumentButton.tsx
  components/SaveStatus.tsx
docs/
  contracts/schemas/document-spec.json
  contracts/openapi.yaml
  contracts/fixtures/project-seed.json
  design.md                           # phần ERD + DocumentSpec của TV2
  specs/editing.md                     # save/revision/error; phần operation tuần sau
  specs/versioning.md                  # phối hợp TV4, không viết cơ chế ghi thứ hai
  testing/week1-tv2.md                 # ca test và kết quả thực tế
```

Giữ module Go `infocraft.local/api`. Khởi tạo sqlc với schema `db/migrations`, queries `db/queries`, output `internal/platform/dbgen`, driver `pgx/v5`. SQL ở query files là nguồn; commit cả query, cấu hình và code generate để review được.

Luồng backend: `handler → service → sqlc queries → Supabase PostgreSQL`. Handler đọc/ghi HTTP; service kiểm tra nghiệp vụ và quản lý transaction. Không thêm lớp repository trung gian chỉ để lặp lại từng hàm sqlc. Version repository chỉ tập trung truy vấn snapshot; việc ghi snapshot khi save nằm trong cùng transaction của document service.

## 5. Thiết kế DB cần hoàn thiện từ ví dụ

Giữ sáu bảng của hướng dẫn, nhưng chốt thêm các điều kiện sau:

| Bảng | Điều kiện cần bổ sung/chốt |
|---|---|
| `users` | Email unique; `auth_user_id UUID UNIQUE REFERENCES auth.users(id)`; không lưu password hash vì Supabase Auth quản lý mật khẩu; timestamp NOT NULL. ID ứng dụng dùng TEXT để giữ seed `user-seed-01`. |
| `projects` | `owner_id` NOT NULL; tên sau trim dài 1–120 ký tự; index `(owner_id, updated_at DESC, id)` cho list. |
| `documents` | `UNIQUE(project_id)` vì API chỉ có một document/project; revision >= 1; spec JSONB là object; timestamp NOT NULL. |
| `document_versions` | `UNIQUE(document_id, revision)` và revision >= 1; lưu snapshot từ r1; không sửa snapshot cũ. |
| `assets` | Chốt với TV3 asset bắt buộc thuộc project cho tuần 1; upload nhận projectId và kiểm tra owner. size_bytes dùng BIGINT không âm; không xóa/ghi đè bytes còn được version tham chiếu. |
| `jobs` | Chốt tập status với TV3; idempotency key theo phạm vi đã thống nhất. FK document phải có chính sách xóa rõ, tránh DELETE project bị chặn bởi jobs. Đề xuất cascade job khi xóa toàn project; TV3 xử lý poll job đã xóa thành 404. |

Đề xuất khi xóa project: xóa document, versions, jobs trong quan hệ FK; asset metadata bỏ liên kết project hoặc giữ theo chính sách đã chốt, nhưng asset không có owner truy cập được phải bị từ chối serve. Dọn bytes mồ côi là việc sau; chưa thực hiện GC trong tuần 1. Không cascade xóa asset đang còn được snapshot của project tồn tại tham chiếu.

Tách seed dev khỏi migration: chỉ tạo account demo trong Supabase dev/test. Chạy seed trong transaction, dùng ID cố định và `ON CONFLICT ... DO NOTHING`; không đặt lại password hoặc spec mỗi lần khởi động. Trên DB mới, seed tạo cả snapshot r1. Một fixture chuẩn là nguồn nội dung để seed và FE không lệch nhau.

Seed đầu tiên có image `assetId: null` để không phụ thuộc TV3. Đây chỉ là placeholder, **chưa đạt nghiệm thu ảnh thật**. Khi TV3 có upload, gắn assetId thuộc đúng project rồi save và mở lại để nghiệm thu.

## 6. Contract API đề xuất

Tất cả endpoint dưới `/api/v1`, yêu cầu Supabase Auth access token. `ownerId` lấy từ JWT/context do middleware cung cấp, không nhận từ body. Một project của người khác trả 404 như project không tồn tại. Version truy cập qua project cũng phải kiểm tra owner.

| Method + path | Input / output chính | Thành công |
|---|---|---|
| `POST /projects` | `{ "name": "Quy trình đồ án" }` → `{ "project": {...}, "document": DocumentSpec }` | 201; tạo project + document + snapshot r1 nguyên tử |
| `GET /projects` | `?limit=20&offset=0` (limit tối đa 100) → `{ "items": [...], "limit": 20, "offset": 0 }` | 200; chỉ project của owner, sort updatedAt DESC rồi id |
| `GET /projects/{id}` | → `{ "project": {...} }` | 200 |
| `DELETE /projects/{id}` | Không có body | 204 nếu đã xóa; 404 nếu không tìm thấy/không sở hữu |
| `GET /projects/{id}/document` | → DocumentSpec hiện tại | 200 |
| `PUT /projects/{id}/document` | `{ "baseRevision": 1, "spec": DocumentSpec }` → DocumentSpec đã lưu, revision 2 | 200 |
| `GET /projects/{id}/versions` | `?limit=20&offset=0` → `{ "items": [{ "revision": 2, "createdAt": "..." }], "limit": 20, "offset": 0 }` | 200; revision DESC; không trả toàn bộ spec trong list |
| `GET /projects/{id}/versions/{rev}` | → DocumentSpec tại revision được yêu cầu | 200 |

Project DTO dùng `id`, `name`, `createdAt`, `updatedAt`; timestamp RFC3339 UTC. Tên JSON dùng camelCase. Chi tiết schema đầy đủ được chốt trong OpenAPI ở W1-TV2-01, không để UI phải đoán envelope.

Request lưu mang `spec.revision == baseRevision`; server kiểm tra khớp, rồi tự đặt revision mới. `documentId` phải trùng document của project trong URL. Client không được đổi danh tính document hoặc tự quyết định revision kết quả.

Mẫu lỗi xung đột:

```json
{
  "error": {
    "code": "revision_conflict",
    "message": "Tài liệu đã được cập nhật ở phiên làm việc khác.",
    "currentRevision": 2
  }
}
```

Mã lỗi cần chốt: 400 `invalid_json`/`invalid_request`; 401 `unauthenticated`; 403 `invalid_origin` theo middleware TV1; 404 `not_found`; 409 `revision_conflict`; 413 `payload_too_large`; 422 `invalid_document`; 500 `internal_error`. Không trả SQL hoặc connection string ra client.

### DocumentSpec và validator

- Dùng schemaVersion 1; định nghĩa đủ `text`, `shape`, `image` bằng nhánh schema riêng. Shape tuần 1 giới hạn rectangle với fill; image tham chiếu assetId, không lưu bytes/base64 trong spec.
- Giữ ID element ổn định; kiểm tra ID không trùng, đúng kind, trường bắt buộc, canvas/frame có kích thước dương và số hữu hạn. Đề xuất giới hạn document 1 MiB và 200 element cho demo; nhóm điều chỉnh nếu fixture thực tế cần.
- Tạo schema chuẩn độc lập với Fabric. Không lưu trực tiếp `canvas.toJSON()` làm DocumentSpec; adapter TV1 chuyển đổi hai chiều và giữ ID/thuộc tính nghiệp vụ.
- Go kiểm tra dữ liệu runtime theo schema và kiểm tra nghiệp vụ bổ sung: documentId, revision, ID trùng, asset thuộc project. TypeScript type và cột JSONB không thay thế validation này.
- Fixture có text tiếng Việt, rectangle và image placeholder; thêm fixture sai để thử validator.
- Tuần 1 dùng `locks` mặc định false và chưa bật UI khóa. Nếu mở tính năng khóa trong demo, phải thêm validator so sánh bản cũ/bản mới ở backend trước; không tuyên bố bảo toàn thuộc tính khóa khi chỉ mới có field trong JSON.

### Một lần lưu phải diễn ra thế nào?

1. Kiểm tra JWT/Auth context, origin, kích thước payload, JSON và schema.
2. Bắt đầu transaction. Khóa project thuộc owner trước, rồi khóa document bằng `SELECT ... FOR UPDATE`; dùng cùng thứ tự khóa cho các đường ghi khác để giảm nguy cơ deadlock.
3. Nếu `baseRevision` khác revision DB: rollback và trả 409 kèm currentRevision.
4. Kiểm tra asset và các ràng buộc nghiệp vụ; dựng spec mới với revision DB + 1.
5. Cập nhật documents; chèn document_versions chứa **spec mới**; cập nhật projects.updated_at trong cùng transaction.
6. Commit; chỉ sau commit mới trả 200. Bất kỳ bước nào lỗi đều rollback; không có document mới nhưng thiếu snapshot.

Với PostgreSQL, `FOR UPDATE` giữ khóa hàng đến khi transaction kết thúc; request cạnh tranh phải đợi và kiểm tra lại revision sau khi lấy khóa. Xem [tài liệu khóa hàng PostgreSQL 16](https://www.postgresql.org/docs/16/explicit-locking.html#LOCKING-ROWS).

Dùng `WithTx` để các query sqlc chạy trong cùng transaction; không vô tình gọi query qua pool ngoài giao dịch. Xem [sqlc: Using transactions](https://docs.sqlc.dev/en/v1.31.1/howto/transactions.html).

Tuần 1 chưa cần idempotency cho PUT document: nếu phản hồi bị mất, tải trạng thái mới để đối chiếu; không tự động gửi lại với revision mới.

## 7. Phần FE bạn trực tiếp làm

Làm trong feature editor hiện có, phối hợp TV1 để dùng **một nguồn state tài liệu**. Trước khi viết code, đọc `frontend/AGENTS.md` và tài liệu Next.js cục bộ mà file đó yêu cầu.

1. `documents.ts`: các hàm load/save nhận DTO đã thống nhất; gửi URL tương đối `/api/v1/...`, gắn access token qua API client chung, parse mã lỗi backend. Không tạo API client dùng chung thứ hai nếu TV1 đã có.
2. `useDocumentPersistence`: theo dõi revision đã lưu, draft có thay đổi, saving/error; không để refetch ghi đè draft. Dùng TanStack Query theo provider mà TV1 thiết lập nếu đã có.
3. Nút “Lưu”: disable khi không có thay đổi hoặc đang lưu; gửi đúng revision bản đã load. Bản đơn giản tuần 1 khóa chỉnh sửa trong lúc request lưu chạy để tránh làm mất thay đổi phát sinh giữa chừng.
4. Thành công: lấy spec/revision từ response, cập nhật canvas/state, hiển thị “Đã lưu · phiên bản 2”. Thất bại: giữ nguyên draft, mở lại chỉnh sửa và hiện thông báo lỗi.
5. HTTP 409: hiển thị “Tài liệu đã thay đổi ở phiên khác”; giữ draft, cung cấp tải bản mới và xác nhận nếu sẽ bỏ thay đổi chưa lưu. Không tự retry mutation bằng revision mới.

Nghiệm thu cá nhân: chính bạn sửa một tiêu đề trên canvas của TV1, bấm lưu qua component của mình, reload và giải thích được đường đi request đến transaction Go.

## 8. Lệnh kiểm tra dự kiến khi đã triển khai

Chạy từ PowerShell. `DATABASE_URL` phải trỏ Supabase project dev/test do nhóm tạo, ưu tiên connection string Session pooler. Starter hiện chỉ đọc environment của process; copy file `.env` chưa tự nạp biến vào Go. Xem [SUPABASE_SETUP.md](SUPABASE_SETUP.md) trước khi chạy.

```powershell
cd D:\DATN\backend
$env:DATABASE_URL = 'postgresql://...supabase...?...sslmode=require'
go version
goose -version
sqlc version
goose -dir db/migrations postgres "$env:DATABASE_URL" status
goose -dir db/migrations postgres "$env:DATABASE_URL" up
psql "$env:DATABASE_URL" -v ON_ERROR_STOP=1 -f db/seed.sql
sqlc generate
go test ./...
go vet ./...
```

Lệnh trên là checklist tương lai, **chưa chạy cho các tính năng trong plan**. Goose, sqlc, psql cần được cài trước và pin phiên bản đã kiểm chứng trong README; connection string Supabase phải lấy từ Dashboard → Connect và không commit. Goose migration dùng annotation Up/Down theo [tài liệu chính thức](https://pressly.github.io/goose/documentation/annotations/).

Kiểm tra rollback migration chỉ trên Supabase project test có thể tạo lại; không chạy down trên project dev dùng chung. Integration test dùng project test và fixture riêng, không xóa dữ liệu dev để tạo trạng thái test. Với CI, TV4 cấu hình Supabase test và secrets trước khi migrate/test.

Sau thay đổi FE, chạy từ `frontend`: `npm run lint`, `npm run typecheck`, `npm run build`. Kiểm tra hành vi lưu/409 bằng trình duyệt; chỉ build thành công chưa chứng minh luồng lưu đúng.

| Ca kiểm tra bắt buộc | Kết quả cần thấy |
|---|---|
| Migration trên DB trống; down/up trên DB test | Không lỗi; đủ bảng/ràng buộc |
| Seed chạy hai lần | Không trùng account/project/document/version; không mất bản đã sửa |
| Tạo project mới | Project + document r1 + snapshot r1 tồn tại cùng nhau |
| List/get/delete bằng account khác | Không xem/xóa được project của owner khác; dùng user thứ hai trong fixture test |
| Không có hoặc token hết hạn | 401 trên mọi route nghiệp vụ |
| Save document hợp lệ | Revision +1; đúng một snapshot mới; updatedAt project đổi |
| Hai PUT cùng baseRevision | Một 200, một 409; DB chỉ tăng một revision |
| Chèn snapshot bị lỗi trong test | Toàn bộ transaction rollback; document và updatedAt không đổi |
| spec sai, element ID trùng, documentId lệch | Từ chối; không sinh revision/snapshot |
| assetId thuộc project khác | Từ chối dù người gửi biết ID |
| Revision lịch sử và account khác | Snapshot cũ giữ nguyên, route lịch sử không vượt quyền |
| Xóa project có job/asset liên quan | Theo đúng chính sách FK đã chốt; không lỗi 500 hoặc serve asset mất quyền |
| Reload trang/restart API | Tài liệu đã lưu vẫn còn trong Supabase PostgreSQL |
| Network lỗi hoặc 409 ở FE | Draft còn nguyên; không hiện “đã lưu”; không tự ghi đè bản mới |

## 9. PR, bàn giao và demo

Tách thành bốn PR nối tiếp, mỗi PR mô tả dependency nếu PR trước chưa merge:

| PR | Nội dung | Reviewer đề xuất |
|---|---|---|
| `feat/tv2-week1-schema` | Contract, migration, seed, cấu hình sqlc | TV1 + TV3/TV4 review bảng liên quan |
| `feat/tv2-week1-project-api` | Query, CRUD project, GET document, owner check | TV1 |
| `feat/tv2-week1-document-save` | Validation, transaction, snapshot, version API, test | TV4 |
| `feat/tv2-week1-editor-save` | FE lưu/409, nối canvas, tài liệu và kịch bản demo | TV1 |

Không gom toàn bộ công việc vào một PR cuối tuần. Trong buổi tích hợp, TV1 điều phối sửa router/pool để tránh hai người sửa song song entrypoint theo hai cách khác nhau.

**Bàn giao cho TV1:** fixture cuối Ngày 1, contract lỗi, user seed, API create/load/save và component persistence; thống nhất adapter giữ ID.

**Bàn giao cho TV3:** schema assets/jobs, project ownership, quy tắc assetId và cách thay image qua document service. Job không tự ghi JSONB bỏ qua revision.

**Bàn giao cho TV4:** lệnh migrate/seed, env, yêu cầu CI DB, API version, transaction dùng chung. Restore tuần sau tạo revision mới qua service này; không cập nhật đè snapshot cũ.

Kịch bản bạn demo trong khoảng 5 phút:

1. Đăng nhập account seed, mở project có text/shape/image đã tích hợp.
2. Sửa tiêu đề, lưu: revision 1 → 2; reload vẫn thấy nội dung mới.
3. Đọc r1 và r2: r1 giữ tiêu đề cũ, r2 có tiêu đề mới.
4. Mở hai tab ở cùng revision; tab A lưu thành công, tab B lưu bị 409 và giữ bản nháp.
5. Giải thích nhanh schema và transaction; trình bày kết quả test quyền, rollback và lưu đồng thời.

## 10. Nếu chỉ có 12–15 giờ trong tuần

Không thể hứa làm trọn phạm vi trên trong 15 giờ với người mới. Đề xuất thống nhất chuyển bớt việc, vẫn giữ mục tiêu demo chung:

- Bạn giữ contract, migration cốt lõi, seed, GET/PUT document, revision transaction, test cạnh tranh và một phần FE lưu.
- TV1 nhận lại project CRUD vì đây là phần tạo dự án của TV1 trong phân công dài hạn.
- TV4 làm version read APIs và hỗ trợ integration test; vẫn dùng transaction document do bạn xây để ghi snapshot.
- TV3 chủ động viết phần SQL assets/jobs dưới review của bạn; TV4 dựng DB/migration runner.
- Chưa làm màn hình lịch sử riêng, autosave hoặc restore; demo snapshot qua API nếu TV4 chưa có UI.

Nếu không điều chỉnh được nhân lực, phải dời mốc hoàn thành thay vì bỏ kiểm tra owner, revision hoặc tính nguyên tử của lần lưu.

## 11. Checklist trước khi báo hoàn thành

- [ ] Nhóm đã thống nhất các điểm phân công và contract ở mục 2.
- [ ] Schema/fixture được TV1 và TV3 sử dụng, không còn hash giả hoặc seed rỗng để nghiệm thu.
- [ ] Migration/seed chạy trên môi trường sạch; toolchain được ghi lại.
- [ ] Project/document/version APIs kiểm tra JWT/Auth context và owner.
- [ ] Document và snapshot lưu trong cùng transaction; test xung đột và rollback pass.
- [ ] Bạn có code FE lưu/trạng thái lỗi nối API thật; reload giữ nội dung.
- [ ] Text tiếng Việt, shape và image asset thật được mở lại đúng.
- [ ] TV4 chạy được phần migrate/seed/test trong môi trường tích hợp.
- [ ] ERD, spec, hướng dẫn chạy và kết quả kiểm tra phản ánh thực tế.
- [ ] PR được review; phần chưa làm được ghi rõ để lên kế hoạch tuần 2.
