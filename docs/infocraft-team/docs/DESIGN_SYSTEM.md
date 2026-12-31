# InfoCraft · Nguyên tắc và nguồn tham chiếu

## Quyết định đã duyệt

Mỗi Artifact tạo một infographic. Tạo lại thêm phiên bản. Không đưa hàng đợi, storyboard hoặc lựa chọn sinh nhiều ảnh vào luồng. Giữ nguyên nội dung giới hạn quyền viết lại của AI. Người dùng vẫn có quyền sửa bản thảo. Cách tạo ảnh là lựa chọn độc lập ở màn 02.

| Màn | Quy tắc | Tệp đối chiếu trong prototype |
|---|---|---|
| 01 | Một ô nhập, switch mặc định tắt, CTA Xem đề xuất. Ẩn tìm web khi bật. Nguồn cần xác nhận đoạn. | index.html, app.js · mode, update, sourceForm |
| 01 | Nền trơn. Header 56 px. Composer 60vw, giới hạn 720–900 px và co theo viewport. Gallery 4 cột, 2 cột khi ≤680 px. | style.css · .composer, #gallery, #posters, #exact |
| 02 | Nội dung trái, preview giữa, Thiết kế phải. Click preview chuyển focus sang trái. Không gõ trực tiếp vào preview. | proposal.js · go, previewPaper, controls |
| 02 | Desktop 26/52/22 theo giới hạn cột. Từ 761–1023 px giữ nội dung và thiết kế. ≤760 px xếp dọc. Xem trước mở theo yêu cầu trên màn hẹp. | proposal.css · main, .expanded, #mobilePreview |
| Đang tạo | Tạm khóa thao tác sửa. Hủy giữ bản nháp. Chỉ chuyển trang sau khi hoàn thành. | proposal.js · setGenerating, bridge.js · finishGeneration |
| 03 | Cùng một Workspace. Không có nút chuyển đổi phương thức của ảnh đã tạo. Tính năng phụ thuộc lớp hiện tại. | workspace.js · syncSheet, panel, assistantPanel |
| 03 | Hai bên hỗ trợ canvas. Khi ≤760 px, thuộc tính và phiên bản nằm phía dưới. | workspace.css · #desk, #viewport, aside |

## Chọn chuẩn cho màn hình mới

1. Xác định một việc chính người dùng cần hoàn thành. Nếu là nhập liệu, dùng bề rộng đọc tương tự màn 01. Nếu là soát nội dung, tách phần chỉnh và phần đối chiếu như màn 02. Nếu là chỉnh tác phẩm, ưu tiên canvas của màn 03.
2. Ưu tiên nền sáng, phân cấp bằng khoảng cách và cỡ chữ trước khi thêm viền. Màu poster có thể phong phú. Điều hướng giữ màu trung tính. Không dùng hình nền trang trí, nhiều card lồng nhau hoặc gradient làm dấu hiệu AI.
3. Font UI là Be Vietnam Pro. Dùng 400 cho đoạn đọc, 600 cho tiêu đề và nhãn cần nhấn. Newsreader nghiêng chỉ tạo điểm nhấn. Font trên infographic do người dùng chọn, không dùng làm font điều hướng.
4. Dùng token ngữ nghĩa trước. Ví dụ, primary cho thao tác và editorial cho chữ nhấn. Không hardcode cùng một mã xanh cho mọi trường hợp. Khoảng cách 4/8/12/16/20/24/32/40/48 px là thang đề xuất, không ép mọi kích thước của ba màn cũ về bội số 4.
5. Khi thiếu component, mô tả tác vụ, các trạng thái, cách dùng bằng bàn phím và ví dụ ở màn nhỏ. Bổ sung ví dụ vào guide.js, đối chiếu ảnh trước/sau và xin review trước khi áp dụng rộng.

## Ranh giới phiên bản

Logo, màu và font là giá trị tham chiếu, chưa khóa thương hiệu. Component dùng chung có một số cải tiến như vòng focus, nhãn lỗi và nút bận. CSS đóng gói không tự động thay thế các linh kiện trong frontend. Trang đăng nhập, quản lý dự án và dashboard chưa được duyệt bố cục. Không suy diễn rằng các màn mới phải có ba cột.
