# Task 10 · RM-03 · Đánh giá hai ảnh thật

**Đạt về chữ và vị trí chữ trên cả hai ảnh.** Đọc trực tiếp ở kích thước gốc, mỗi ảnh có đủ một tiêu đề, bốn đề mục và bốn nhãn. Bản Paper Cut giữ nguyên nội dung nhưng thay đổi kích thước và vị trí các ô. Một cặp ảnh không cho biết tỷ lệ lỗi chung.

## Dữ liệu đối chứng

Mốc compiler `20c7cd1`. Task 10 không thay đổi compiler. Hai lượt Guided Single dùng `CompileGuidedPrompts` với cùng [nguồn](task10-output/source.txt) và [Snapshot giả lập đã duyệt](task10-output/snapshot.json) `rm03-snapshot-v1`, trang duy nhất `_page-1`, tiếng Việt, `standard`. Page ID thuộc Snapshot, không xuất hiện trong payload gửi model.

Cấu hình chung gồm `gpt-image-2`, `bento-grid`, không chọn Variant, 1:1, 1024 × 1024 px, `low`, nền `opaque`, một ảnh mỗi request. Sau khi bỏ dòng `Style: craft-handmade` ở bản Paper Cut và nội dung khối `STYLE GUIDELINES` ở hai bản, hai JSON request bằng nhau, kể cả Text Placement và thứ tự section.

| Style | ID job và trạng thái | Request đã làm sạch | Ảnh gốc |
|---|---|---|---|
| Không chọn Style | [job_mxw1qn9i7a093da5767e](task10-output/plain.status.json) · succeeded | [plain](task10-output/plain.request.json) | [PNG](task10-output/plain.png) |
| Paper Cut (`craft-handmade`) | [job_mxw1qnxmf7bba5018707](task10-output/paper.status.json) · succeeded | [paper](task10-output/paper.request.json) | [PNG](task10-output/paper.png) |

Mỗi trạng thái báo `price_vnd = 50`. Chưa kiểm chứng giao dịch thanh toán. Hai lượt này đánh giá ảnh riêng, ngoài 22 case hồi quy. Không dùng chúng để kết luận về Studio, lưu trữ API hay Gemini.

## Đối chiếu từng chuỗi

Cột Draft lấy từ trang đã duyệt trong Snapshot. Không có phản hồi Analysis thật, chỉ có ID giả lập. Bốn trích dẫn trong `sourceItems` khớp vị trí trong nguồn và nhãn đã duyệt. Không có ý AI bị bỏ có chủ đích trong fixture.

| Nguồn | Analysis | Draft chuẩn | TEXT LABELS cả hai | Không Style | Paper Cut | Sai lệch đầu tiên |
|---|---|---|---|---|---|---|
| Không có tiêu đề | Chưa chạy | Real Madrid | Real Madrid | Real Madrid | Real Madrid | Tiêu đề do fixture đặt, giữ nguyên |
| Trụ sở | Chưa chạy | Trụ sở | Trụ sở | Trụ sở | Trụ sở | Không thấy |
| Madrid, Tây Ban Nha | Chưa chạy | Madrid, Tây Ban Nha | Madrid, Tây Ban Nha | Madrid, Tây Ban Nha | Madrid, Tây Ban Nha | Không thấy |
| Sân nhà | Chưa chạy | Sân nhà | Sân nhà | Sân nhà | Sân nhà | Không thấy |
| Santiago Bernabéu | Chưa chạy | Santiago Bernabéu | Santiago Bernabéu | Santiago Bernabéu | Santiago Bernabéu | Không thấy |
| Thành lập | Chưa chạy | Thành lập | Thành lập | Thành lập | Thành lập | Không thấy |
| Năm 1902 | Chưa chạy | Năm 1902 | Năm 1902 | Năm 1902 | Năm 1902 | Không thấy |
| Màu áo | Chưa chạy | Màu áo | Màu áo | Màu áo | Màu áo | Không thấy |
| Trắng | Chưa chạy | Trắng | Trắng | Trắng | Trắng | Không thấy |

Với từng dòng ở cả hai ảnh, chữ rõ, xuất hiện một lần, đúng dấu, viết hoa và dấu câu. Cả hai giữ đúng “Năm” và số 1902. Các dòng khác không có số hoặc đơn vị cần đối chiếu.

## Bố cục và minh họa

Cả hai đặt tiêu đề ở trên cùng, đề mục và nhãn trong đúng ô. Thứ tự đọc các ô có chữ là Trụ sở → Sân nhà → Thành lập → Màu áo.

- **Không Style** dùng lưới Bento bất đối xứng, hai ô bên phải xếp dọc và hai ô dưới cùng. Ô lớn bên trái thêm cảnh nâng cúp ngoài nguồn, có thể gợi một sự kiện chưa được xác nhận. Không có chữ bổ sung.
- **Paper Cut** dùng bốn ô theo hai hàng, đọc trái sang phải. Ô sân nhà rộng hơn nhưng không có ô chính vượt trội như hướng dẫn Layout. Nhãn đậm trên nền giấy sáng, hình cắt lớp có bóng, mép xé và tông rêu, vàng, tím phù hợp Style. Cúp ở chân ảnh là phần trang trí ngoài nguồn.

Các khác biệt minh họa xuất hiện ở ảnh đầu ra. Không thể quy nguyên nhân cho Style chỉ từ hai lượt này.

## SHA-256 của PNG gốc

| Tệp | SHA-256 |
|---|---|
| plain.png | `80b8dc93499a2966f6da37cde51e11612d33388432b476830c34acc48ab10abb` |
| paper.png | `eed8c2ee28d9e73d7038bb25f3beb5f5dd5fb8dd76c8d62708a16e326487f045` |
