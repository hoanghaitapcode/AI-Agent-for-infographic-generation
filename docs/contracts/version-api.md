# Version API

Read-only trong tuần 1. Mọi route yêu cầu identity do middleware auth TV1 cung cấp;
project không tồn tại hoặc thuộc người khác đều trả 404.

| Request | Response |
|---|---|
| GET `/api/v1/projects/{id}/versions?limit=20&offset=0` | `{"items":[{"revision":2,"createdAt":"2026-09-19T14:00:00Z"}],"limit":20,"offset":0}` |
| GET `/api/v1/projects/{id}/versions/{revision}` | DocumentSpec của revision đó |

List sắp theo revision giảm dần, không chứa spec; limit 1–100, offset không âm.
Trang hết dữ liệu trả `items: []`; revision không tồn tại trả 404. Revision trong
URL phải là số nguyên dương tối đa 2147483647, sai định dạng trả 400.
Lỗi dùng envelope chung trong [Project API](project-api.md).

Snapshot r1 sinh khi tạo project. Mỗi lần PUT document thành công sinh đúng một
snapshot mới, trong cùng transaction với document. Endpoint version không ghi
dữ liệu; snapshot cũ không bị cập nhật. Cơ chế restore/GC sau này thuộc TV4/TV3:
restore phải đi qua đường ghi của editing service để tạo revision mới và giữ
kiểm tra owner, baseRevision, asset và locks; không ghi đè snapshot.

Xóa project sẽ cascade toàn bộ snapshots theo migration. Chưa có endpoint xóa
riêng snapshot hoặc restore trong tuần 1.

Test: từ `backend`, đặt `TEST_DATABASE_URL` tới DB đã migrate rồi chạy
`go test ./internal/versions -run Integration -count=1 -v`. Test tạo dữ liệu riêng,
kiểm tra r1/r2, owner, phân trang, lỗi input, snapshot bất biến và cascade.

Đã chạy 2026-09-19: integration test trên Supabase, `go test ./...`,
`go vet ./...` và `sqlc vet` đều pass.
