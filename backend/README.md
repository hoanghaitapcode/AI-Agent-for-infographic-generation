# Backend — InfoCraft VI

Go + chi. Entrypoint: `cmd/api/main.go`. Router và health endpoint: `internal/platform/httpserver`.

Chạy trong thư mục `backend`:

```sh
go mod download
go run ./cmd/api
```

Kiểm tra: `GET http://127.0.0.1:18080/api/healthz`.

`API_ADDR` mặc định `127.0.0.1:18080`. Có thể đặt biến này trong terminal trước khi chạy; backend không phụ thuộc vào npm hay frontend.

Các module `projects`, `generation`, `editing`, `images`, `datasets`, `versions` chỉ chứa hướng dẫn phân việc. Chưa có database, repository, migration, worker hoặc AI integration. Xem README chung và `docs/SETUP_LATER.md`.

