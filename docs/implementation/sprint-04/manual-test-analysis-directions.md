# Nghiệm thu S4-03 / SCRUM-45 và S4-04 / SCRUM-46

Một luồng kiểm thử: **bài viết → phân tích có dẫn chứng → chọn và lưu cách trình bày**. Thời gian khoảng 15 phút. Đánh dấu Pass/Fail tại từng bước. Kịch bản dùng provider mock để kết quả lặp lại được; chưa nghiệm thu chất lượng Gemini thật hoặc sinh ảnh/dàn ý của các task tiếp theo.

## Chuẩn bị trên bản đã merge

Dùng checkout sạch của `main` mới nhất. Cài Go, Node theo phiên bản của repo và Goose v3.27.3. Tạo **database PostgreSQL test trống, riêng biệt** và dùng connection string TLS `sslmode=require`. Không dùng lại DB từng chạy migration planning 4/5 từ nhánh thử nghiệm cũ: trên `main`, planning dùng migration **6/7**, còn 4/5 dành cho image jobs.

Cluster PostgreSQL mới cần hai role `anon` và `authenticated` (NOLOGIN); chỉ tạo role còn thiếu bằng tài khoản quản trị. Supabase đã có sẵn.

Terminal backend, từ root repo:

```powershell
Set-Location backend
$env:DATABASE_URL = '<connection string TLS của DB test riêng>'
$env:MIGRATION_DATABASE_URL = $env:DATABASE_URL
goose -dir db/migrations postgres "$env:MIGRATION_DATABASE_URL" up
$env:APP_ENV = 'development'
$env:DEV_MODE = 'true'
$env:ENABLE_ARTICLE_PLANNING = 'true'
$env:INFOCRAFT_PLANNING_TEXT_PROVIDER = 'mock'
$env:API_ADDR = '127.0.0.1:18080'
go run ./cmd/api
```

Terminal frontend, từ root repo:

```powershell
Set-Location frontend
npm ci
Remove-Item Env:NEXT_PUBLIC_API_URL -ErrorAction SilentlyContinue
$env:API_INTERNAL_URL = 'http://127.0.0.1:18080'
npm run dev
```

Mở <http://localhost:3000/api/readyz>: phải trả `database: connected`. Sau đó mở <http://localhost:3000>, đăng ký tài khoản thử, tạo project và artifact. Mở tab **Phân tích bài viết**. Nếu không thấy tab, mở URL artifact với `?mode=analysis`.

## Dữ liệu mẫu

Tiêu đề: `Phân loại rác tại khu phố`. Dán nguyên đoạn dưới; chữ `á` đầu tiên dùng dấu tổ hợp để kiểm tra vùng dẫn chứng Unicode:

```text
📌 Các hộ phân loại rác tại nhà.
Năm 2025, có 120 hộ tham gia.
Phường mở 3 điểm thu gom.
```

Yêu cầu nội dung: mục đích **Tóm tắt**, đối tượng **Người dân khu phố**, mức chi tiết **Thông thường**, số ảnh **Tự đề xuất**. Điền **Ý cần giữ**, mỗi dòng một giá trị:

```text
120
999999
```

## Thực hiện

| # | Thao tác | Kết quả mong đợi | Pass/Fail |
| --- | --- | --- | --- |
| 1 | Dán dữ liệu mẫu, bấm **Lưu bài viết** và **Lưu yêu cầu nội dung**. | Hai phần báo **Đã lưu**, nút **Phân tích nội dung** khả dụng. | |
| 2 | Bấm **Phân tích nội dung**, chờ hoàn tất. | Có thông điệp chính, các ý, nhãn **Kết quả mô phỏng**. Yêu cầu `999999` xuất hiện trong cảnh báo chưa có căn cứ; không được biến thành dữ kiện của bài. | |
| 3 | Mở **Xem đoạn nguồn** của ý có `120`. | Đoạn trích khớp bài gốc, tô đúng phần dẫn chứng. Emoji và dấu tổ hợp không làm lệch vùng tô. | |
| 4 | Bấm **Dùng bản phân tích**, tải lại trang. | Bản phân tích báo **Đang sử dụng**, dữ liệu và dẫn chứng còn nguyên. Có phần **Chọn cách trình bày**. | |
| 5 | Bấm **Xem gợi ý**. | Có **Thống kê** và **Danh sách**, kèm lý do, phong cách, bảng màu. Chưa radio nào tự được chọn; chưa thể lưu khi chưa chọn. | |
| 6 | Mở **Xem … ý làm căn cứ** và **Các định dạng khác**. | Xem được các ý và dẫn chứng `120 hộ`, `3 điểm thu gom`; các định dạng không được đề xuất có giải thích. Năm `2025` không được tính thành một số liệu thống kê độc lập. | |
| 7 | Chọn **Thống kê**, bấm **Lưu hướng trình bày**, tải lại. | Báo **Đã lưu hướng trình bày**, đúng radio Thống kê vẫn được chọn; không tự tạo bản phân tích/gợi ý mới khi reload. | |
| 8 | Chọn **Danh sách** nhưng chưa lưu, rồi tải lại. Sau đó chọn lại Danh sách và lưu. | Lần reload đầu vẫn giữ Thống kê đã lưu. Sau khi lưu rõ ràng, reload giữ Danh sách. Nếu artifact đã có dàn ý, đổi hướng phải có hộp xác nhận ảnh hưởng; artifact mới chưa có dàn ý không cần hộp này. | |
| 9 | Mở cùng URL artifact ở tab B, để cả hai tab đọc cùng bản đã lưu. Tab A chọn hướng còn lại và lưu. Tab B đổi hướng và bấm lưu khi chưa reload. | Tab B báo bản làm việc đã thay đổi, giữ lựa chọn đang chỉnh, có **Tải bản đã lưu**. Bấm nút đó để thấy bản từ tab A. | |
| 10 | Đổi một dòng nguồn, bấm **Lưu bài viết**. | Bản phân tích/hướng đang dùng được gỡ khỏi workspace. Lưu xong phải phân tích và chọn lại; không dùng nhầm căn cứ cũ. | |
| 11 | Chạy lại bước 2–7 với nguồn mới; thử VI/EN, sáng/tối, màn hình 390 px và bàn phím Tab/mũi tên/Space. | Nhãn đổi ngôn ngữ, nguồn giữ nguyên. Không tràn ngang, focus rõ, chọn/lưu/mở dẫn chứng dùng được bằng bàn phím. | |
| 12 | Đăng xuất rồi đăng nhập tài khoản khác, mở URL artifact vừa test. | Không đọc hoặc sửa được project/artifact của tài khoản trước; không hiện lại bản nháp hay kết quả của tài khoản đó. | |

Nếu muốn kiểm tra API bổ sung, chạy ở root khi backend vẫn dùng DB test:

```powershell
powershell -ExecutionPolicy Bypass -File .\test-planning.ps1
```

Mong đợi `[PASS]`. Script tạo tài khoản/project test riêng, kiểm nguồn Unicode, analysis job, replay, quyền sở hữu, xung đột, gợi ý và lưu hướng. Có thể thêm `-ApiBaseUrl http://127.0.0.1:<port>` nếu backend chạy cổng khác.

## Ghi nhận nghiệm thu

```text
Commit main:
Trình duyệt / kích thước màn hình:
Provider: mock
Kết quả: __/12 bước Pass
Bước Fail + thao tác tái hiện + kết quả thực tế:
Ảnh chụp / mã lỗi API nếu có:
```

Đạt nghiệm thu luồng này khi 12 bước Pass. Chất lượng Gemini thật và bộ bài đánh giá T09 cần chạy riêng khi đã cấu hình provider thật; kết quả mock không thay thế hai phần đó.
