# Database schema — Week 1

Supabase chỉ được dùng để host PostgreSQL. Tài khoản được lưu trong `public.users`; đăng ký, đăng nhập, password hashing và token/session do Go backend xử lý. Frontend không truy cập database trực tiếp.

## Quan hệ

```mermaid
erDiagram
    USERS ||--o{ PROJECTS : owns
    PROJECTS ||--o| DOCUMENTS : contains
    DOCUMENTS ||--o{ DOCUMENT_VERSIONS : snapshots
    PROJECTS ||--o{ ASSETS : stores
    DOCUMENTS ||--o{ JOBS : requests
    ASSETS o|--o{ JOBS : produces
```

MVP có sáu bảng:

| Bảng | Trách nhiệm | Ràng buộc chính |
|---|---|---|
| `users` | Tài khoản ứng dụng | Email lowercase duy nhất; chỉ lưu `password_hash`; trạng thái `active`/`disabled` |
| `projects` | Project của người dùng | `owner_id → users.id`; tên dài 1–120 ký tự |
| `documents` | Document hiện tại | Một document cho mỗi project; revision bắt đầu từ 1; `spec` là JSON object |
| `document_versions` | Snapshot bất biến | Khóa chính `(document_id, revision)` |
| `assets` | Metadata ảnh | Thuộc một project; object path duy nhất; hash SHA-256 |
| `jobs` | Yêu cầu tạo/sửa ảnh | Idempotency key duy nhất trong project; gắn document, target và base revision |

Tất cả ID nghiệp vụ dùng UUID. Thời gian dùng `TIMESTAMPTZ`. File ảnh không nằm trong JSONB hoặc PostgreSQL; `assets` chỉ giữ metadata và đường dẫn tới kho file do TV3 chọn.

## Quy tắc quyền sở hữu

TV1 xác thực request và đặt `users.id` vào request context. Mọi truy vấn project phải lọc đồng thời `project_id` và `owner_id`. Backend không tin `owner_id` do frontend gửi.

Xóa tài khoản bị chặn khi vẫn còn project (`ON DELETE RESTRICT`). Xóa project sẽ cascade document, snapshot, asset metadata và job. Việc xóa bytes trong kho file là quy trình riêng, không được thực hiện bởi foreign key.

## Quy tắc document và revision

Tạo project phải tạo project, document revision 1 và snapshot revision 1 trong cùng transaction.

Khi lưu document:

1. Client gửi `baseRevision` và DocumentSpec mới.
2. Backend kiểm tra quyền, schema, asset ownership và khóa phần tử.
3. Backend chỉ update khi revision hiện tại bằng `baseRevision`, sau đó tăng đúng 1.
4. Backend insert snapshot mới và cập nhật `projects.updated_at` trong cùng transaction.
5. Nếu revision đã thay đổi, API trả `409 Conflict`; không tự ghi đè bản mới bằng draft cũ.

`spec.elements[].assetId` là tham chiếu logic vì giá trị nằm trong JSONB. Go service phải xác nhận asset tồn tại và thuộc cùng project trước khi lưu.

## Quy tắc job

Job dùng các trạng thái `queued`, `running`, `succeeded`, `failed`, `cancelled`. Retry giữ nguyên `(project_id, idempotency_key)`. Job thành công bắt buộc có `result_asset_id`. Kết quả đến muộn chỉ được áp dụng nếu document vẫn ở `base_revision` phù hợp và target còn tồn tại.

## Phạm vi Week 1

Schema tuần đầu chưa có session table, dataset, operation log, billing, export job hoặc bảng layer riêng. Các phần này phải được thêm bằng migration mới sau khi contract tương ứng được chốt.

DDL thực thi được quản lý riêng trong `backend/db/migrations`; tài liệu này mô tả contract dữ liệu để các thành viên review trước khi chạy migration.
