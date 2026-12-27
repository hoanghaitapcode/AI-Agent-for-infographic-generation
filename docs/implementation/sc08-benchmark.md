# SC08 · Đánh giá Design Planner

Mốc trước là `3717592`. Mốc sinh prompt mới là `d158c35`. [Dữ liệu ban đầu](sc01-baseline.md).

## Cách kiểm tra từng thay đổi

| Mốc | Commit | Điều cần kiểm tra |
|---|---|---|
| SC01 | f093a2e | 21 bố cục, 22 phong cách, 9 tổ hợp, điểm và cảnh báo cũ |
| SC02 | 42d805c | Kiểm tra từ vựng, hình dạng và giới hạn trong phần đầu Markdown |
| SC03 | 1f06308 | Nạp thứ tự, nhãn, biến thể, nhận diện từ Markdown. Cả 9 prompt giữ nguyên |
| SC04 | 19a8c0b | Bỏ hai bảng quy tắc trùng trong Go. Cả 9 prompt vẫn giữ nguyên |
| SC05 | 677063d, 7df9de8 | Gemini đọc mô tả và Best For trong một lần gọi. Xóa gợi ý khi sửa bản nháp. Kiểm tra số nhóm yêu cầu |
| SC06 | c531764 | Kiểm tra tham chiếu style, áp dụng trọng số theo phần đã khóa và loại chữ số trong phiên bản phần mềm |
| SC07 | d158c35 | Độ dễ đọc theo vùng, hướng dẫn chỉnh sửa và ghép nhãn với mô tả |
| SC08 | Bộ kiểm thử đi kèm | Phát lại 9 prompt từ dữ liệu cố định, đối chiếu chi phí và ảnh thật |

## Quy tắc

Để chỉnh một thiết kế, sửa file trong `backend/internal/layouts/references` hoặc `styles` rồi biên dịch lại. Phần JSON đầu file dùng để kiểm tra và chấm điểm. Phần giới thiệu cùng Best For phục vụ lựa chọn. Phần mô tả tạo hình hướng dẫn model vẽ. Danh sách ID gợi ý chỉ tác động nhẹ tới điểm nội dung và không đưa vào ảnh.

| Lựa chọn đã khóa | Nội dung và layout | Dễ đọc | Layout và style | Nội dung và style |
|---|---:|---:|---:|---:|
| Chưa khóa | 45 | 25 | 20 | 10 |
| Style | 55 | 30 | 15 | 0 |
| Layout | 0 | 30 | 45 | 25 |

Khóa cả hai sẽ giữ đúng lựa chọn. Điểm chẩn đoán mặc định vẫn có trong JSON. Các mức tương thích excellent, good, neutral, weak và conflict lần lượt là 100, 80, 60, 35 và 0. Ưu tiên quy tắc cụ thể rồi Recommended Pairings, layout mặc định của style, hình dạng tương thích và cuối cùng là neutral. Nếu thiếu dữ liệu, hệ thống không báo xung đột. Phương án quá tải đứng sau phương án còn chỗ.

## Mẫu và kết quả

Đề bài yêu cầu sinh viên đọc quy trình từ yêu cầu đến vận hành. Bản đã duyệt có 5 nhóm, mỗi nhóm 2 ý, tổng 696 ký tự tiếng Việt. Khi thử Gemini 3.1 Flash Lite riêng, lần đầu model gộp 5 bước vào 1 nhóm. Sau khi thêm ràng buộc số nhóm theo yêu cầu rõ ràng, lần thử lại có 5 nhóm và 10 ý. Không ép số nhóm cho nguồn trích nguyên văn.

Cả 18 prompt dùng cùng khối TEXT LABELS. Ảnh cũ dùng lại, 9 ảnh mới chạy GPT Image 2 Low, 2560 × 1440, mỗi ảnh 50đ. Tổng tiền ảnh mới 450đ. Không tính chi phí API văn bản. Mỗi tổ hợp được khóa khi sinh ảnh nên khác biệt đến từ chỉ dẫn dàn chữ và biến thiên ngẫu nhiên của model. Không cố định seed. Một mẫu mỗi ô chưa đủ để kết luận về tỷ lệ thành công.

Khi để tự động trên bản đã duyệt cũ, gợi ý đầu chuyển từ Bento Grid × Corporate Memphis sang Linear Progression × Subway Map. Subway Map nằm ngoài ma trận ảnh. Cảnh báo dày chữ giảm từ 7 xuống 1 (Hub & Spoke × Claymation), xung đột giảm từ 2 xuống 0. Các số này đo hành vi planner. Việc nới ngân sách ký tự cho Linear Progression và Hub & Spoke cũng góp phần làm giảm cảnh báo.

Mình ưu tiên 6 bản mới và 1 bản cũ. Hai cặp còn lại tương đương. Linear Progression × Corporate Memphis giúp đối chiếu hành động và đầu ra nhanh nhất. Với Bento Grid × Hand Drawn Edu, bản cũ dành nhiều chỗ hơn cho bước cuối.

| Layout | Style | Tương thích | Đánh giá bằng mắt | Quan sát |
|---|---|---:|---|---|
| Bento Grid | Corporate Memphis | 100 | Bản sau tốt hơn | Từ lưới 2+3 chuyển sang 3+2. Bớt biểu tượng phụ bên cạnh từng ý, hai bước cuối rộng hơn. Bước 3 vẫn sát mép phải. |
| Bento Grid | Hand Drawn Edu | 80 | Ưu tiên bản trước | Bản mới có hai ô đầu thoáng hơn, nhưng dồn ba bước cuối xuống hàng dưới. Nhãn dài ở bước 5 gần chạm viền, còn bản cũ dành nửa chiều ngang cho bước này. |
| Bento Grid | Claymation | 100 | Tương đương | Bản mới có cảnh ba sinh viên quanh laptop, tiêu đề gọn hơn. Bản cũ dành nhiều chỗ hơn cho bước 4 và 5. Cả hai giữ đúng chất đất sét. |
| Hub & Spoke | Corporate Memphis | 80 | Bản sau tốt hơn | Bỏ hàng biểu tượng nhỏ cạnh từng ý, làm nổi nhãn và tăng khoảng cách với mép ảnh. Đường nối phân nhánh rõ, nhưng vẫn phải đọc số để theo thứ tự. |
| Hub & Spoke | Hand Drawn Edu | 80 | Bản sau tốt hơn | Nhãn “Rà soát lỗi” ở bước 4 hiển thị đúng ở lần chạy mới. Cùng một nhân vật xuất hiện ở cả năm nhánh. Chữ mô tả vẫn nhỏ. |
| Hub & Spoke | Claymation | 80 | Bản sau tốt hơn | Dải biểu tượng giữa ảnh đi từ trái sang phải, tránh gợi quy trình lặp như vòng mũi tên cũ. Nhãn chính nổi hơn, phần chữ ở hai nhánh bên vẫn khá chật. |
| Linear Progression | Corporate Memphis | 100 | Bản sau tốt hơn | Tiêu đề năm bước cùng nằm trên một hàng. Đọc ngang theo mũi tên, đọc dọc để ghép hành động với đầu ra. Nhân vật và biểu tượng có phần trùng ý. |
| Linear Progression | Hand Drawn Edu | 100 | Tương đương | Bản cũ tô nền để quét nhanh từng nhãn. Bản mới dùng dấu tích và căn trái rõ ràng hơn nhưng câu mô tả xuống dòng nhiều. Cả hai giữ tốt thứ tự. |
| Linear Progression | Claymation | 100 | Bản sau tốt hơn | Mũi tên nối thẳng năm biểu tượng. Hai ý trong mỗi cột được tách bằng đường kẻ, dễ đối chiếu và chữ mô tả rõ hơn. Bản cũ có nhãn xanh nổi hơn. |

## Phát lại ngoại tuyến

Từ thư mục gốc chạy `go -C backend test ./internal/images -run TestExportPlannerMatrix -count=1`. Test dùng `backend/internal/images/testdata/planner`. Đặt biến môi trường `SC_EXPORT` thành đường dẫn tuyệt đối tới thư mục trống để lưu 9 prompt và scores.json. Lệnh không gọi nhà cung cấp. Bộ ảnh thực và trang so sánh nằm tại `output/sc08/index.html` trên máy chạy benchmark, ngoài Git.
