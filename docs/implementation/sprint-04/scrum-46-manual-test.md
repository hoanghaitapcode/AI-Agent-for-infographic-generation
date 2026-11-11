# Kiểm thử S4-04 · Gợi ý cách trình bày

Nhánh `feat/directions` kế thừa S4-03. Khởi động mock theo [hướng dẫn planning](scrum-45-manual-test.md), chạy Goose tới migration mới nhất rồi mở artifact ở tab **Phân tích bài viết**. Dùng PostgreSQL test riêng.

## Luồng trên giao diện

Dán bài mẫu sau và lưu bài viết. Lưu yêu cầu nội dung với mục đích **Tóm tắt**.

```text
📌 Các hộ phân loại rác tại nhà.
Năm 2025, có 120 hộ tham gia.
Phường mở 3 điểm thu gom.
```

| Thao tác | Kết quả mong đợi |
| --- | --- |
| Bấm **Phân tích nội dung**, rồi **Dùng bản phân tích**. | Bản phân tích được lưu. Mở được phần **Chọn cách trình bày**. |
| Bấm **Xem gợi ý**. | Có hướng Thống kê và Danh sách. Mỗi hướng có lý do, phong cách và bảng màu. Ban đầu các radio đều chưa chọn. |
| Mở các ý làm căn cứ. | Đọc được ý từ bản phân tích, đối chiếu các dữ kiện 120 hộ và 3 điểm thu gom. |
| Chọn một hướng rồi lưu. | Hiển thị trạng thái đã lưu. Tải lại trang vẫn giữ đúng lựa chọn. |
| Đổi sang hướng còn lại và lưu. | Chỉ lưu hướng mới sau hành động xác nhận. Khi có dàn ý đang dùng, giao diện giải thích ảnh hưởng và yêu cầu xác nhận trước khi lưu. |
| Mở **Các định dạng khác**. | Đọc được lý do những định dạng còn lại chưa phù hợp với bài. |

Thử một bài duy nhất một ý, chẳng hạn “Hãy phân loại rác tại nhà.”. Mock S4-03 tạo một ý giải thích, nên gợi ý có một thẻ Danh sách. Người dùng vẫn cần chọn thẻ đó trước khi lưu.

## Bàn phím, giao diện và hai tab

- Dùng Tab tới nhóm lựa chọn, dùng phím mũi tên để chuyển radio và Space để chọn. Focus dễ thấy. Mở phần căn cứ bằng bàn phím rồi tiếp tục lưu.
- Thử VI/EN, light/dark, desktop 1440×900 và mobile 390×844. Nội dung, lý do và nút đều đọc được, trang không tràn ngang. Bật reduced motion vẫn nhận biết được lựa chọn và trạng thái lưu.
- Mở hai tab cùng artifact sau khi đã có gợi ý. Tab A đổi hướng và lưu. Tab B đổi hướng với version cũ rồi lưu. Tab B cần báo workspace đã thay đổi, giữ lựa chọn cục bộ và cho tải lại bản đã lưu.
- Đổi bài viết hoặc yêu cầu nội dung rồi lưu. Phần hướng đang dùng phải được gỡ khỏi workspace. Sau phân tích mới, gợi ý lấy căn cứ từ bản phân tích mới.

## Smoke test

Chạy tại root của worktree khi backend đang bật planning và provider mock.

```powershell
powershell -ExecutionPolicy Bypass -File .\test-planning.ps1
```

Nếu backend chạy cổng khác, thêm `-ApiBaseUrl http://127.0.0.1:<port>`. Script tạo tài khoản và project test, kiểm Analysis, thứ tự Thống kê → Danh sách, lưu hướng, replay, ID sai và quyền đọc của tài khoản khác. Kết quả mong đợi là `[PASS]`. Script in đường dẫn artifact và thông tin tài khoản test để mở lại.

Các ca Quy trình, Dòng thời gian và So sánh dùng Analysis fixture trong test tự động, vì mock S4-03 hiện trả unit kiểu explanation/fact. Catalog dùng thứ tự `process → list → timeline → comparison → statistics` cho mục đích hướng dẫn. Bản gợi ý lưu theo `s4-r1`; đọc lại snapshot giữ đúng nội dung đã lưu.

Fixture dùng chung cho S4-05/06/07 nằm trong [planning-directions.json](../../../contracts/fixtures/planning-directions.json), gồm Source, Brief, Analysis, DirectionSet và workspace đã chọn Quy trình. Test Go kiểm tra căn cứ và nội dung catalog của fixture này.
