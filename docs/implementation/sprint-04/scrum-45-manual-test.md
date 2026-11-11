# Kịch bản kiểm thử SCRUM-45

Nhánh `feat/analysis`. Kịch bản dùng dữ liệu giả, PostgreSQL test riêng và text provider mock. Các tài khoản và project tạo trong bài test sẽ còn trong DB test để mở lại trên trình duyệt.

## 1. Khởi động

Mở PowerShell tại thư mục của nhánh `feat/analysis`. Tạo một database PostgreSQL trống dành riêng cho lần test. Điền URL của database đó và chạy migration bằng Goose theo [backend README](../../../backend/README.md).

Nếu dùng PostgreSQL cục bộ mới tinh, migration nền cần hai role `anon` và `authenticated`. Chỉ tạo role nào còn thiếu trên cluster test bằng tài khoản quản trị, với `CREATE ROLE anon NOLOGIN;` và `CREATE ROLE authenticated NOLOGIN;`. Supabase có sẵn hai role này.

```powershell
Set-Location backend
$env:DATABASE_URL = '<URL PostgreSQL của DB test>'
$env:MIGRATION_DATABASE_URL = $env:DATABASE_URL
goose -dir db/migrations postgres "$env:MIGRATION_DATABASE_URL" up
$env:ENABLE_ARTICLE_PLANNING = 'true'
$env:INFOCRAFT_PLANNING_TEXT_PROVIDER = 'mock'
$env:DEV_MODE = 'true'
$env:API_ADDR = '127.0.0.1:18080'
go run ./cmd/api
```

Mở PowerShell thứ hai tại thư mục nhánh.

```powershell
Set-Location frontend
npm ci
$env:API_INTERNAL_URL = 'http://127.0.0.1:18080'
npm run dev
```

Mở [InfoCraft local](http://localhost:3000). Dùng cổng `3000` cho bài test giao diện vì cấu hình CSRF local của backend cho phép origin này. Đăng ký tài khoản thử, tạo project và mở một artifact.

## 2. Luồng chính trên giao diện

| Bước | Thao tác | Kết quả mong đợi |
| --- | --- | --- |
| 1 | Mở tab **Phân tích bài viết**. Lưu đoạn mẫu bên dưới và lưu Brief. Chọn tóm tắt cho người đọc phổ thông. Thêm hai yêu cầu cần giữ, mỗi yêu cầu một dòng, `120` và `999999`. | Nguồn và Brief đã lưu, nút phân tích khả dụng. |
| 2 | Bấm **Phân tích nội dung**. | Giao diện báo đang xử lý. Khi xong, thấy thông điệp chính, danh sách ý, nhãn mock và cảnh báo cho yêu cầu `999999`. |
| 3 | Mở **Xem đoạn nguồn** trên một ý chứa `120`. Thử mở lại bằng Tab rồi Enter hoặc Space. | Đoạn trích khớp nguyên văn và tô đúng phần được dẫn. Dữ kiện `120` xuất hiện trong kết quả mock. Emoji và dấu tổ hợp ở dòng trước không làm lệch vùng tô. |
| 4 | Bấm **Dùng bản phân tích** rồi tải lại trang. | Workspace ghi nhận bản đã chọn. Kết quả cùng dẫn chứng vẫn mở được sau reload. |
| 5 | Đổi nguồn hoặc Brief, lưu lại rồi phân tích tiếp. | Kết quả đang dùng được gỡ khi đầu vào thay đổi. Bản mới sử dụng nội dung đã lưu mới nhất. |
| 6 | Đổi giao diện sang English và dark mode, thu viewport còn khoảng 390 px. | Nhãn UI theo ngôn ngữ đã chọn, văn bản nguồn giữ nguyên, thao tác và đoạn trích đọc được, trang không tràn ngang. |

Đoạn nguồn mẫu. Chữ `á` đầu tiên dùng `a` và dấu sắc tổ hợp.

```text
📌 Các hộ phân loại rác.
Năm 2025, có 120 hộ tham gia. Phường mở ba điểm thu gom.
```

## 3. Hai tab cùng cập nhật

1. Mở cùng artifact ở hai tab sau khi lưu nguồn và Brief.
2. Ở tab A, sửa Brief rồi lưu. Ở tab B, sửa Brief khác và lưu mà chưa tải lại.
3. Tab B cần báo xung đột hoặc dữ liệu đã thay đổi, giữ phần nhập của người dùng và cho đọc lại workspace. Tải lại để kiểm tra thay đổi đã lưu ở tab A.

## 4. Smoke test API

Chạy ở thư mục nhánh khi backend đang bật mock. Script tạo hai tài khoản thử và một project, kiểm bằng chứng theo Unicode code points, job lookup theo key, bind tường minh, replay sau khi version đổi, xung đột và quyền truy cập.

```powershell
powershell -ExecutionPolicy Bypass -File .\test-planning.ps1
```

Kết quả mong đợi là dòng `[PASS]`. Script in URL artifact và thông tin đăng nhập của tài khoản test để mở lại. Có thể truyền `-ApiBaseUrl` và `-WebBaseUrl` nếu chạy trên cổng khác.

Để kiểm tra khi tắt tính năng, dừng backend, đổi `ENABLE_ARTICLE_PLANNING` thành `false` rồi chạy lại. Dùng một artifact mới để xác nhận đường phân tích không mở cho lần chạy mới, còn màn hình tạo ảnh bằng prompt trực tiếp vẫn mở được.
