# InfoCraft · Prototype liên thông

Giải nén toàn bộ và mở Terminal trong thư mục chứa `run.py`. Nếu đang dùng bộ Team, đây là thư mục cha của `prototype`.

- Windows chạy `py -3 run.py`. Nếu máy dùng lệnh python, chạy `python run.py`.
- macOS hoặc Linux chạy `python3 run.py`.
- Dùng Python 3.9+ và Chrome hoặc Edge mới. Trình duyệt tự mở. Nếu cần, dùng đường dẫn Terminal in ra. Giữ Terminal mở và nhấn Ctrl+C khi muốn dừng.
- Nếu đã có Node.js nhưng không có Python, có thể dùng một máy chủ tệp tĩnh như Live Server hoặc `npx serve .` (lần đầu có thể cần tải gói). Mở bằng localhost hoặc 127.0.0.1. Tránh mở HTML trực tiếp vì các trang cần dùng chung sessionStorage.

## Thử trong 2 phút

1. Chọn **Quá trình quang hợp → Dùng prompt mẫu → Xem đề xuất**.
2. Sửa tiêu đề, chọn bố cục và **Nền + chữ**. Bấm **Tạo infographic** rồi **Hủy tạo**. Kiểm tra bản thảo còn nguyên.
3. Bấm tạo lần nữa. Sau khoảng 5 giây, nhấp đúp tiêu đề trong Workspace và sửa. Bấm **Tải xuống** để lấy PNG.
4. Quay lại đề xuất, chọn **Sinh nguyên tấm**, tạo V2. Vào Các lớp để đối chiếu với V1. Thử khoanh vùng tiêu đề, chọn Thay chữ, điền phần chữ mới sau dấu hai chấm rồi bấm ↑.
5. Mở tab mới để thử nội dung tự nhập và **Giữ nguyên nội dung**. Khi có nguồn, chọn đoạn và xác nhận trước khi tiếp tục.

## Bản đồ mã nguồn

| Màn | Tệp | Vai trò |
|---|---|---|
| 01 | index.html, style.css, app.js | Nhập liệu, nguồn, mẫu, lưu nháp. style.css dùng chung cả ba màn. |
| 02 | proposal.html, proposal.css, proposal.js | Biên tập, xem trước và chọn thiết kế. |
| 02 → 03 | bridge.js | Đo vị trí từng phần trên preview và chuyển sang hệ tọa độ canvas, tạo phiên bản. |
| 03 | workspace.html, workspace.css, workspace.js | Chọn lớp, vẽ, lịch sử, chế độ ảnh phẳng và xuất PNG. |
| Tài nguyên | assets/ | Font, giấy phép, ảnh cây, ảnh mẫu V3, 22 SVG phong cách. |

Có thể mở riêng proposal.html, workspace.html hoặc workspace.html?mode=flat để xem mẫu. Khi test luồng, luôn bắt đầu ở index.html.

## Giới hạn

- Prototype dùng HTML, CSS, JavaScript thuần. Không cần backend, khóa API hay tài khoản. Chỉ dùng dữ liệu mẫu để test.
- Đề xuất, tìm web, đọc file/URL, tạo ảnh và lệnh AI đều mô phỏng. File chỉ lưu thông tin mô tả, URL chỉ lưu đường dẫn. Nội dung mới không có minh họa riêng theo chủ đề. Tùy chọn chất lượng chưa điều khiển bộ sinh ảnh.
- Xóa vùng phủ màu nền, thay chữ tạo lớp phủ. Không có OCR hoặc khôi phục nền thật. Tạo lại trong Workspace đổi bảng màu.
- Bản nháp, ảnh nhập và phiên bản được lưu trong phiên của tab. Đóng tab có thể mất dữ liệu. URL kết quả không dùng để chia sẻ sang máy khác. Nhiều ảnh lớn có thể vượt dung lượng lưu trữ. Xuất PNG trước khi đóng.
- Kích thước xuất rộng 1600 px. Nội dung dài có thể làm chiều cao vượt khổ đã chọn. Kiểm tra lại các dòng sau khi sửa.
- Dùng cho việc rà soát nội bộ. Font nằm kèm giấy phép OFL. Ảnh và mẫu đi kèm là tài nguyên của prototype, cần xác minh riêng trước khi phân phối công khai.
