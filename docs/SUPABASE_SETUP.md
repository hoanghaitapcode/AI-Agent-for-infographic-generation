# Thiết lập Supabase cho InfoCraft VI

> **Quyết định tuần 2:** Supabase chỉ cung cấp **PostgreSQL**. Auth của ứng dụng
> dùng `public.users` trong Go backend (TV1 thực hiện). Bytes ảnh nằm ở kho file
> riêng do TV3 cấu hình. **Không dùng Supabase Auth hoặc Supabase Storage.**

## 1. Tạo project

1. Tạo một project Supabase cho môi trường `dev` (PostgreSQL).
2. Tạo thêm một project **riêng** cho môi trường `test` (dùng bởi CI và migration down/up).
3. Mở **Connect** trong Supabase Dashboard và sao chép connection string PostgreSQL dạng
   **Session pooler** (cổng `5432`, `sslmode=require`). Không commit connection string.

Không dùng Supabase Authentication hoặc Supabase Storage — các tính năng đó không
phù hợp với kiến trúc đã chốt. Không bật RLS policy cho phép client truy cập
trực tiếp các bảng nghiệp vụ; migration đã `REVOKE` quyền anon/authenticated.

## 2. Biến môi trường

Tạo `backend/.env` từ `backend/.env.example` và điền các giá trị thật:

```dotenv
API_ADDR=127.0.0.1:18080

# Session pooler cho Go backend local/persistent (Supabase chỉ là PostgreSQL)
DATABASE_URL=postgresql://postgres.<project-ref>:<password>@<pooler-host>:5432/postgres?sslmode=require

# Direct connection cho Goose migration (nếu máy không có IPv6 dùng Session pooler trên)
MIGRATION_DATABASE_URL=postgresql://postgres:<password>@db.<project-ref>.supabase.co:5432/postgres?sslmode=require
```

Không đặt credentials vào source code, log, issue, commit hay chat.
File `.env` bị ignore trong `.gitignore` — chỉ commit `.env.example`.

## 3. Migration và seed

Cài đúng phiên bản dùng chung (chạy một lần mỗi máy):

```powershell
go install github.com/pressly/goose/v3/cmd/goose@v3.27.3
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
```

Chạy từ thư mục `backend`:

```powershell
# Kiểm tra trạng thái migration
$env:MIGRATION_DATABASE_URL = 'postgresql://...'
goose -dir db/migrations postgres "$env:MIGRATION_DATABASE_URL" status

# Áp dụng tất cả migration
goose -dir db/migrations postgres "$env:MIGRATION_DATABASE_URL" up

# Nạp fixture (seed) — an toàn khi chạy nhiều lần
psql "$env:MIGRATION_DATABASE_URL" -v ON_ERROR_STOP=1 -f db/seed.sql
```

**Quy tắc quan trọng:**
- Không chạy `down`/`redo`/`reset` trên DB dev dùng chung — chỉ trên DB test riêng.
- Mọi thay đổi schema sau migration đầu phải tạo file migration mới (số tiếp theo).
- Không sửa migration đã commit.
- Sau khi sửa SQL query hoặc migration: `sqlc generate` rồi commit cả file sinh ra.

## 4. Kết nối Go backend

Backend dùng `pgxpool` với `DATABASE_URL`. Flow dữ liệu:

```text
Next.js → Go API (cookie session, public.users) → pgxpool → Supabase PostgreSQL
                                                → FileStore (bytes ảnh, TV3)
```

Auth được thực hiện hoàn toàn trong Go: `public.users` lưu `id`, `email`,
`password_hash`, `display_name`, `status`. Không có `auth.users` hay JWT Supabase.

`owner_id`, revision, asset ownership và schema JSONB phải được kiểm tra ở Go.

## 5. CI và secrets

CI dùng **project Supabase test riêng** — không bao giờ chạy migration test
trên project `dev`. Connection string test được lưu trong GitHub Actions Secrets:

| Secret name | Mô tả |
|---|---|
| `TEST_DATABASE_URL` | PostgreSQL test DB (Session pooler hoặc direct, `sslmode=require`) |

Nếu secret không có (fork PR, contributor bên ngoài), các step DB tự động skip
với thông báo rõ. Job CI vẫn pass; đây **không** được tính là đã kiểm tra DB.
Maintainer review DB evidence riêng trong checklist nghiệm thu.

## 6. Checklist nghiệm thu

- [ ] `goose status` kết nối DB và `goose up` chạy sạch.
- [ ] `goose up` → `goose down` → `goose up` trên DB test pass (schema trống ban đầu).
- [ ] Seed chạy hai lần liên tiếp không nhân bản dữ liệu.
- [ ] Sửa một document rồi seed lại: revision/spec/snapshot cũ không bị ghi đè.
- [ ] Go API đọc/ghi document; restart API không mất dữ liệu.
- [ ] CI pass từ checkout sạch; DB step skip rõ nếu thiếu secret.
- [ ] Không có `auth.users`, Supabase Auth token hay Supabase Storage bucket trong code.
- [ ] Không có URL/key thật trong Git.

Docker/Compose và PostgreSQL local không dùng trong dự án này.
