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
go test ./... -v
```

Nếu `TEST_DATABASE_URL` không set, các test tích hợp tự động bỏ qua với `t.Skip`.
Đây **không** được tính là đã kiểm tra DB — cần evidence thật khi nghiệm thu.

