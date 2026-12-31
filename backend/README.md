# Backend — InfoCraft VI

Go + chi. Entrypoint: `cmd/api/main.go`. Router và health endpoint: `internal/platform/httpserver`.

Auth dùng `public.users` trong PostgreSQL; **không dùng Supabase Auth**.
Bytes ảnh ở kho file riêng của module `images` (TV3).

## Chạy local

Từ thư mục `backend`:

```powershell
go mod download
go run ./cmd/api
```

Kiểm tra: `GET http://127.0.0.1:18080/api/healthz`.

`API_ADDR` mặc định `127.0.0.1:18080`. Backend tự đọc `backend/.env` (bị ignore trong
`.gitignore`). Tạo từ `backend/.env.example` rồi điền `DATABASE_URL`.

Có thể chạy từ các thư mục khác:

```powershell
# Từ root repo D:\DATN
go -C backend run ./cmd/api
# Từ backend\cmd\api
go run .
# Từ bất kỳ thư mục nào, dùng đường dẫn tuyệt đối tới script
& D:\DATN\run-backend.ps1
```

Backend tìm module `infocraft.local/api` và nạp đúng `.env` của backend,
kể cả khi thư mục hiện tại là root repo hoặc thư mục con. Log
`Loaded backend environment` cho biết đường dẫn file đã nạp.
`go run .` chỉ chạy package trong thư mục hiện tại; ở root repo hãy dùng
lệnh `go -C` hoặc script phía trên.

Biến môi trường trong shell được ưu tiên hơn `.env`. Nếu log vẫn trỏ tới
`localhost:5433` trong khi `.env` cấu hình DB khác, xóa biến cũ ở PowerShell
rồi chạy lại:

```powershell
Remove-Item Env:DATABASE_URL -ErrorAction SilentlyContinue
```

Lỗi `SQLSTATE 28P01` nghĩa là PostgreSQL đã từ chối mật khẩu. Nếu bạn muốn
dùng DB local, cần điền đúng tài khoản/mật khẩu của DB đó vào `DATABASE_URL`.
Log `API listening` chỉ xác nhận HTTP server chạy, không xác nhận DB kết nối được.

## Cài công cụ (chạy một lần mỗi máy)

Project dùng các phiên bản được pin cụ thể để cả nhóm nhất quán:

```powershell
go install github.com/pressly/goose/v3/cmd/goose@v3.27.3
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
```

Sau khi cài, kiểm tra:

```powershell
goose -version   # phải thấy v3.27.3
sqlc version     # phải thấy v1.31.1
```

## Chạy migration

Migration Goose nằm trong `db/migrations`. Nạp connection string rồi chạy:

```powershell
$env:MIGRATION_DATABASE_URL = '<PostgreSQL connection string, sslmode=require>'
goose -dir db/migrations postgres "$env:MIGRATION_DATABASE_URL" status
goose -dir db/migrations postgres "$env:MIGRATION_DATABASE_URL" up
```

**Quy tắc:**
- Luôn dùng `sslmode=require`; không commit connection string thật.
- Chỉ chạy `down`, `redo` hoặc `reset` trên **DB test** có thể xóa.
- Direct connection được ưu tiên cho migration; nếu không có IPv6 dùng Session pooler.
- Mọi thay đổi schema phải nằm trong migration mới (số tiếp theo), không sửa migration cũ.

### Bản nháp Guided và migration 00032

Một số DB cũ đã ghi nhận phiên bản 28 khi bổ sung `planning_jobs.content_input` nên Goose bỏ qua `00028_studio_content.sql`. Khi thiếu bảng, Studio trả `503 content_unavailable` ngay khi đọc bản nháp.

Chạy `goose up` theo hướng dẫn trên. Migration 00032 tạo `public.studio_content` nếu thiếu, bật RLS và thu hồi quyền truy cập trực tiếp của các vai trò web. Bản nháp đã lưu và lịch sử migration cũ được giữ nguyên. Xác minh bằng `SELECT to_regclass('public.studio_content');` và mở **Duyệt nội dung trước** trên thiết kế mới. API `GET .../content` phải trả HTTP 200 với `version = 0`.

### Triển khai migration 00018 cho Studio

- Kiểm tra cả lịch sử Goose và schema: 00015–00017 thuộc luồng Google OAuth. Migration 00018 cài schema layout nếu chưa có; nếu nhánh cũ đã tạo đúng schema layout thì giữ nguyên dữ liệu. Dừng và đối chiếu nếu schema chỉ có một phần hoặc sai kiểu/ràng buộc; không tự sửa lịch sử đánh số. Down chỉ gỡ schema do 00018 tạo và từ chối nếu có lựa chọn layout hoặc prompt quá 2.000 ký tự. Chạy `goose -dir db/migrations validate`, `sqlc generate` và `sqlc vet`, rồi kiểm tra trên PostgreSQL riêng.
- Chạy migration trước khi triển khai API và worker, sau đó cập nhật frontend. Backend mới đọc `last_layout_id` và `last_variant_id` khi tải artifact. Lệnh ALTER TABLE có thể khóa bảng `documents` trong lúc PostgreSQL kiểm tra dữ liệu hiện có. Chọn thời điểm ít ghi nếu bảng lớn.
- Kiểm tra lưu, tải lại và tạo ảnh với 10.000 ký tự cùng một biến thể. Hai trường tùy chọn `layoutId` và `variantId` đi cùng `prompt` khi lưu bản nháp, tạo hoặc chỉnh ảnh. PATCH chỉ đổi tên giữ nguyên lựa chọn. PATCH gửi prompt mà bỏ cả hai ID sẽ chọn bố cục tự do.
- Nếu phải quay lại ứng dụng cũ, giữ schema mới và kiểm tra các bản nháp vượt giới hạn cũ trước khi cho phép chỉnh sửa. Đợi các job có lựa chọn bố cục xử lý xong trước khi hạ phiên bản worker. Worker cũ không hiểu hai ID mới.

Truy vấn chỉ đọc sau migration để đánh giá tác động khi rollback ứng dụng hoặc thử `down` trên DB test:

```sql
SELECT count(*) FILTER (WHERE char_length(last_prompt) > 2000) AS long_drafts,
       count(*) FILTER (WHERE last_layout_id <> '' OR last_variant_id <> '') AS selected_layouts
FROM public.documents;
```

Phần `down` sẽ dừng nếu một trong hai số đếm khác 0 để bảo vệ nội dung và lựa chọn đã lưu.

## Seed fixture

Sau migration, nạp fixture dùng chung:

```powershell
psql "$env:MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f db/seed.sql
```

Seed tạo một user `disabled`, một project, một document và snapshot revision 1.
File seed chạy lại an toàn và **không ghi đè document đã chỉnh sửa**. Tài khoản
fixture không thể đăng nhập; TV1 tạo tài khoản dev thật qua luồng auth của ứng dụng.

## Sinh lại lớp truy vấn (sqlc)

Sau khi sửa SQL query hoặc migration:

```powershell
sqlc generate
```

Code sinh nằm trong `internal/platform/dbgen` và được commit cùng query nguồn.
Kiểm tra drift (dùng trong CI):

```powershell
sqlc vet
```

## Kiểm thử Go

Unit tests (không cần DB):

```powershell
go test ./...
go vet ./...
```

Integration tests cần `TEST_DATABASE_URL` trỏ đến **DB test riêng** (không phải DB dev):

```powershell
$env:TEST_DATABASE_URL = '<PostgreSQL test DB connection string>'
go test -p=1 ./... -v
```

Nếu `TEST_DATABASE_URL` không set, các test tích hợp tự động bỏ qua với `t.Skip`.
Đây **không** được tính là đã kiểm tra DB — cần evidence thật khi nghiệm thu.

## Chạy MCP khi phát triển local

Nếu Antigravity đã có token MCP, chạy `powershell -File .\scripts\configure-mcp-local.ps1` một lần từ thư mục gốc. Nhập UUID của tài khoản InfoCraft và token đang dùng trong Antigravity. Script chỉ lưu mã băm vào `backend/.env` với hạn dùng 24 giờ. Nếu backend trỏ đến Supabase và chưa có cấu hình TLS, script đặt `PGSSLMODE=require`.

Từ thư mục `backend`, chạy `go run ./cmd/api`. API tự đọc `.env` và mở `/api/mcp`. Dùng nguyên token đó trong Antigravity. Khi hết hạn, xóa dòng `INFOCRAFT_MCP_TOKENS` cũ và chạy lại script. Dùng terminal mới nếu terminal cũ vẫn còn biến môi trường từ lần cấu hình bằng lệnh PowerShell.

## Thử MCP trên staging

1. Áp dụng các migration hiện tại bằng Goose và dùng tài khoản InfoCraft đang hoạt động. Đặt `INFOCRAFT_MCP_WEB_ORIGIN` bằng origin web có trong `CORS_ALLOWED_ORIGINS`. Khi bỏ trống, link Layers dùng origin đầu tiên trong danh sách. Xem [kế hoạch chung, hợp đồng tool và ca demo](../docs/implementation/mcp-infographic/README.md).
2. Tạo token ngẫu nhiên bằng `openssl rand -hex 32`, lấy SHA-256 của chuỗi token nguyên văn và đặt `INFOCRAFT_MCP_TOKENS` trong cấu hình bí mật của API trước khi khởi động. Mỗi token dành cho một tài khoản thử và có thời hạn. Ví dụ cấu trúc (thay cả ba giá trị):

   ```json
   [{"userId":"<UUID tài khoản>","sha256":"<64 ký tự hex>","expiresAt":"<RFC 3339>"}]
   ```

   Token gốc chỉ dùng ở client. Để thu hồi token thử, xóa binding và khởi động lại API. Endpoint dùng bearer staging. OAuth từ xa cần phần tích hợp riêng.

3. Dùng [cấu hình VS Code local](../docs/implementation/mcp-infographic/mcp.json) hoặc cấu hình HTTPS của staging với một input bí mật.

   ```json
   {
     "inputs": [{"type":"promptString","id":"infocraft-token","description":"InfoCraft MCP token","password":true}],
     "servers": {"infocraft":{"type":"http","url":"https://staging.example.com/api/mcp","headers":{"Authorization":"Bearer ${input:infocraft-token}"}}}
   }
   ```

4. Bật GPTi2 bằng khóa thử của hệ thống để demo ảnh thật. Với `USE_MOCK_IMAGE_ADAPTER=true`, luồng dùng ảnh fixture. Gọi `create_infographic` với `title`, `content` (mảng các ý), `layout` và `idempotencyKey` để nhận `editorUrl` của dự án mới. Tool dùng phí `platform`. Khi cần sinh ảnh trong dự án đã có, dùng `generate_infographic` với `prompt`, `projectId`, `idempotencyKey` và tùy chọn `artifactId` có đúng một khung ảnh mở khóa.
5. Dùng `get_infographic_job` với `jobId` đã nhận. Khi hoàn tất, ảnh nhỏ có thể hiển thị ngay trong MCP client. Để tải ảnh gốc, nối `assetPath` với origin của endpoint và gửi cùng bearer qua HTTP GET. Đường tải yêu cầu token của chủ ảnh.

### Chỉ dẫn mẫu cho agent MCP

> Với thiết kế mới, giữ nguyên dữ kiện, chọn stacked hoặc columns, gọi create_infographic và gửi editorUrl cho người dùng kèm trạng thái ảnh. Dùng cùng idempotencyKey nếu phản hồi bị gián đoạn. Nếu người dùng muốn theo dõi ảnh, tra trạng thái bằng jobId với khoảng nghỉ giữa các lần gọi. Khi lỗi hoặc provider_outcome_unknown, báo trạng thái và mã lỗi của job đó.

Kiểm thử tích hợp MCP nằm trong bộ PostgreSQL của repo. Ca này dùng client Go qua Streamable HTTP, dữ liệu thử và ảnh fixture.

### Ghép OAuth, BYOK và lịch sử ảnh

`get_infographic_job` trả `versionId` do lịch sử ảnh tạo khi job thành công. `TestMCPPostgreSQLIntegration` xác nhận cùng phiên bản xuất hiện đúng một lần trong API lịch sử của artifact. Hai đầu nối còn lại ở `httpserver.Adapters.MCPIntegrations` và được kiểm tra bằng bản giả trong `TestMCPPostgreSQLIntegration/pending_handoffs`.

| Đầu nối | Phần cần bàn giao |
| --- | --- |
| `VerifyBearer` | Xác minh token OAuth dành cho MCP rồi trả UUID tài khoản InfoCraft. Trả UUID rỗng khi token không hợp lệ. Khi nối thật, bổ sung metadata discovery và OAuth challenge cho client. Middleware hiện kiểm tra thêm tài khoản còn hoạt động. |
| `GeneratePersonal` | Truyền `BillingSelection` vào dịch vụ tạo ảnh dùng chung của TV2, giữ nguyên khóa chống trùng và ID trong `GenerateImageParams`. Dịch vụ chung kiểm tra quyền trên khóa cá nhân và thực hiện dispatch. |

