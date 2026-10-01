# Thiết lập Supabase cho InfoCraft VI

Supabase là môi trường dữ liệu dùng chung của nhóm. Project Supabase cung cấp PostgreSQL và Storage; frontend không truy cập trực tiếp database. Go backend giữ toàn bộ logic quyền, validation, migration và truy cập Storage.

## 1. Tạo project

1. Tạo một project Supabase cho môi trường `dev`.
2. Mở **Connect** trong Supabase Dashboard và sao chép connection string PostgreSQL dạng **Session pooler**. Không commit connection string vì nó chứa mật khẩu.
3. Trong **Storage**, tạo bucket `assets` ở chế độ private.
4. Trong **Authentication**, bật Email/Password nếu nhóm dùng Supabase Auth.

Không tạo bucket public cho asset infographic. Backend sẽ kiểm tra owner rồi tạo URL có thời hạn hoặc stream file qua API của ứng dụng.

## 2. Biến môi trường

Tạo `backend/.env` từ `backend/.env.example` và điền các giá trị thật:

```dotenv
API_ADDR=127.0.0.1:18080
DATABASE_URL=postgresql://...                 # lấy từ Connect, sslmode=require
SUPABASE_URL=https://<project-ref>.supabase.co
SUPABASE_SERVICE_ROLE_KEY=<server-only-secret>
SUPABASE_STORAGE_BUCKET=assets
```

`SUPABASE_SERVICE_ROLE_KEY` chỉ được đọc bởi Go backend. Không đặt key này trong `NEXT_PUBLIC_*`, source code frontend, log, issue hoặc commit. Nếu frontend cần Supabase Auth, chỉ dùng publishable/anon key ở frontend và vẫn để backend kiểm tra token/quyền.

Starter hiện không tự đọc file `.env`; khi chạy local hãy nạp biến vào process hoặc dùng thư viện env loader sau khi nhóm thống nhất.

## 3. Migration và seed

Goose vẫn được dùng để quản lý schema PostgreSQL của Supabase. Chạy lệnh từ thư mục `backend`:

```powershell
$env:DATABASE_URL = 'postgresql://...'
goose -dir db/migrations postgres "$env:DATABASE_URL" status
goose -dir db/migrations postgres "$env:DATABASE_URL" up
psql "$env:DATABASE_URL" -v ON_ERROR_STOP=1 -f db/seed.sql
```

Migration phải an toàn khi chạy trên project dev dùng chung. Không chạy `down` trên dữ liệu nhóm; thử rollback trên project hoặc database test riêng. Mỗi thay đổi schema sau migration đầu tiên phải tạo file migration mới.

CI dùng một Supabase project test riêng hoặc PostgreSQL tạm do CI cung cấp; không chạy migration test trên project `dev`. URL và key được lưu trong GitHub Actions Secrets.

## 4. Kết nối Go

Backend dùng `pgxpool` với `DATABASE_URL`. Pool phải có timeout, đóng đúng lúc và giới hạn số kết nối để không vượt quota Supabase. Các transaction lưu document và snapshot vẫn chạy ở PostgreSQL như thiết kế ban đầu; Supabase không thay đổi quy tắc `baseRevision`/`409`.

Flow dữ liệu:

```text
Next.js → Go API → pgx/Goose → Supabase Postgres
                   └──────────→ Supabase Storage (asset bytes)
```

Không dùng Supabase client để bypass Go service cho nghiệp vụ document. `owner_id`, revision, asset ownership và schema JSONB phải được kiểm tra ở Go. RLS của Supabase có thể bổ sung như lớp phòng vệ, nhưng không thay thế authorization trong backend.

## 5. Auth và Storage

Đề xuất dùng Supabase Auth cho tài khoản trong giai đoạn tích hợp Supabase: frontend nhận access token, Go kiểm tra chữ ký/issuer/audience rồi lấy user ID làm `owner_id`. Nếu nhóm đã hoàn thành custom cookie session của TV1, giữ một cơ chế duy nhất trong tuần đó; không chạy đồng thời cookie session và Supabase Auth cho cùng endpoint.

Upload ảnh đi qua Go API:

```text
FE multipart → Go kiểm tra session + project owner
             → Supabase Storage bucket assets
             → lưu metadata assets trong PostgreSQL
```

Metadata `assets` lưu `storage_path`, `mime_type`, `size_bytes`, `content_hash` và `project_id`; không lưu bytes ảnh trong JSONB document. URL tải ảnh phải được kiểm tra quyền và có thời hạn phù hợp.

## 6. Checklist nghiệm thu

- [ ] Thành viên có quyền truy cập project Supabase dev nhưng không chia sẻ service role key qua chat.
- [ ] `goose status` kết nối được bằng connection pooler và `goose up` chạy sạch.
- [ ] Seed tạo user/project/document revision 1; chạy seed lần hai không nhân bản dữ liệu.
- [ ] Go API đọc/ghi document qua Supabase; restart API không mất dữ liệu.
- [ ] Hai request cùng `baseRevision` cho đúng một thành công và một `409`.
- [ ] Upload asset qua Go, file nằm trong bucket private, metadata nằm trong PostgreSQL.
- [ ] CI dùng secret/project test riêng; không chứa URL hoặc key thật trong Git.

Docker/Compose, PostgreSQL local và volume local không còn là bước setup của dự án này.

Tài liệu tham khảo: [kết nối PostgreSQL của Supabase](https://supabase.com/docs/guides/database/connecting-to-postgres), [pooling và giới hạn kết nối](https://supabase.com/docs/guides/database/connecting-to-postgres/pooling-and-limits), [Storage buckets](https://supabase.com/docs/guides/storage/buckets/fundamentals).
