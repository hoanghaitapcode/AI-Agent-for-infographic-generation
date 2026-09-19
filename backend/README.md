# Backend — InfoCraft VI

Go + chi. Entrypoint: `cmd/api/main.go`. Router và health endpoint: `internal/platform/httpserver`.

Chạy trong thư mục `backend`:

```sh
go mod download
go run ./cmd/api
```

Kiểm tra: `GET http://127.0.0.1:18080/api/healthz`.

`API_ADDR` mặc định `127.0.0.1:18080`. Có thể đặt biến này trong terminal trước khi chạy; backend không phụ thuộc vào npm hay frontend.

Backend tự đọc `backend/.env` khi chạy từ thư mục `backend`. `DATABASE_URL` là bắt buộc từ task kết nối database; dùng Session pooler cho local nếu Direct connection không truy cập được.

Các module `projects`, `generation`, `editing`, `images`, `datasets`, `versions` chưa có nghiệp vụ hoàn chỉnh. Migration khởi tạo đã có; kết nối database, repository, worker và AI integration được triển khai ở các task tiếp theo.

Sinh lại lớp truy vấn sau khi sửa SQL hoặc migration:

```powershell
sqlc generate
```

Project dùng sqlc `v1.31.1`; code sinh nằm trong `internal/platform/dbgen` và được commit cùng query nguồn.

## Chạy migration

Migration Goose nằm trong `db/migrations`. Cài đúng phiên bản dùng chung:

```powershell
go install github.com/pressly/goose/v3/cmd/goose@v3.27.3
```

Nạp connection string từ môi trường rồi kiểm tra và chạy migration:

```powershell
$env:MIGRATION_DATABASE_URL = '<PostgreSQL connection string>'
goose -dir db/migrations postgres "$env:MIGRATION_DATABASE_URL" status
goose -dir db/migrations postgres "$env:MIGRATION_DATABASE_URL" up
```

Direct connection được ưu tiên cho migration. Nếu máy local không có IPv6, có thể dùng Session pooler cổng `5432`. Luôn dùng `sslmode=require`; không commit connection string thật.

Chỉ chạy `down`, `redo` hoặc `reset` trên database test có thể xóa. Sau khi migration đã chạy ở môi trường dùng chung, mọi thay đổi schema phải nằm trong migration mới.
