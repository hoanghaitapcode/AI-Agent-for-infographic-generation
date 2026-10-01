# Project API

Base URL: `/api/v1`. Supabase chỉ lưu PostgreSQL. Auth ứng dụng do TV1 xử lý
với `public.users`; không dùng Supabase Auth.

## Tích hợp auth

`httpserver.New(pool, authenticate)` nhận middleware của TV1. Sau khi xác thực
token/session và kiểm tra account đang active, middleware gọi
`identity.WithUserID(r.Context(), user.ID)` rồi chuyển request có context mới
đến handler. Middleware auth chịu trách nhiệm chống CSRF/kiểm tra Origin nếu
dùng cookie. API không đọc owner từ body, query hoặc `X-User-ID`.

Entrypoint hiện truyền `nil` vì auth chưa được TV1 triển khai: mọi route nghiệp
vụ trả 401 cho đến khi nối middleware. Identity giả chỉ xuất hiện trong test.

## Endpoints

| Method + path | Request | Response |
|---|---|---|
| POST `/projects` | `{"name":"Dự án mới"}` | 201 `{"project":Project,"document":DocumentSpec}` |
| GET `/projects` | `?limit=20&offset=0` | 200 `{"items":[Project],"limit":20,"offset":0}` |
| GET `/projects/{id}` | UUID | 200 `{"project":Project}` |
| DELETE `/projects/{id}` | UUID | 204 không body |
| GET `/projects/{id}/document` | UUID | 200 `DocumentSpec` |

Project: `id`, `name`, `createdAt`, `updatedAt`; timestamp RFC3339 UTC.
Tên trim khoảng trắng, dài 1–120 ký tự. List chỉ trả project của owner, sắp xếp
`updatedAt DESC, id`; limit 1–100, offset không âm. List rỗng là `[]`.
ID hợp lệ nhưng không tồn tại hoặc thuộc người khác đều trả 404.

POST tạo project, document r1 (canvas 1080×1440, elements rỗng), snapshot r1
trong một transaction; trả 201 sau commit. DELETE cascade document, snapshots,
asset metadata và jobs theo migration; dọn file asset vật lý thuộc phần storage.

Lỗi dạng `{"error":{"code":"...","message":"..."}}`: 400 `invalid_request`
hoặc `invalid_json`, 401 `unauthenticated`, 404 `not_found`, 413 `payload_too_large`,
500 `internal_error`. Body tối đa 1 MiB. Không trả SQL/connection string cho client.

## Kiểm thử

Từ `backend`: `go test ./...` và `go vet ./...`. Để chạy integration tests, đặt
`TEST_DATABASE_URL` tới PostgreSQL dev/test đã migrate rồi chạy
`go test ./internal/projects -run Integration -count=1 -v`.

Tests tạo user disabled có UUID/email ngẫu nhiên, chỉ xóa dữ liệu thuộc user test
khi kết thúc; không sửa seed hay chạy down/truncate. Bao phủ owner, phân trang,
validation, snapshot r1, rollback khi snapshot lỗi và cascade với job/asset.

Đã chạy ngày 2026-09-19: `go test ./...`, `go vet ./...`, `sqlc vet` pass;
hai integration tests ở package `projects` pass trên Supabase PostgreSQL.
