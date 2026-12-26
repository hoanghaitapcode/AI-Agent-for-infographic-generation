# P5 · Độ sâu nội dung và khả năng đọc

Đối chiếu trên nhánh `feat/content-depth-p5` với P4 ở `8e927d6f`. Bộ đề nằm trong `scripts/quality/cases.json`. Mỗi đề dùng tiếng Việt cho đầu ra, mức standard, 16∶9, Planner chọn bố cục và phong cách. Dùng ảnh P4 đã lưu của N/C01 và L/C02–C07. Chấm thủ công theo chín tiêu chí và trọng số trong `rubric.json`, giữ điểm P4 của lần đánh giá trước.

## Các mốc kiểm tra

| Task | Thay đổi | Cách phát hiện hồi quy |
| --- | --- | --- |
| P5.01 | Khoá đầu vào P4 và trần chi phí ảnh | So sánh toàn bộ input. Giữ chỗ trước khi gửi, tối đa 33 ảnh kể cả giao dịch chưa xác định |
| P5.02 | Cho phép diễn giải có ích. Bỏ số ý mặc định cứng | Kiểm tra số nhóm và số ý do người dùng chỉ định, nội dung chỉ lấy từ nguồn |
| P5.03 | Khoảng chữ tham khảo theo khổ và độ chi tiết | Standard 16∶9 gợi ý 520–780, detailed 680–1.020. Không cắt bản đã duyệt |
| P5.04 | Planner dành thêm chỗ cho nội dung dài, đặt nhãn gần diễn giải | Đổi layout, style và khổ ảnh, kiểm tra nguyên văn danh sách chữ |
| P5.05 | Gợi ý độ dài theo ý và ví dụ cụ thể | So sánh JSON với bản thử quá dài, theo dõi số chữ và chất lượng ví dụ |
| P5.06 | Studio đếm ý có diễn giải và cảnh báo chữ nhỏ | Chỉnh, ẩn và hiện ý trong bản xem trước |
| P5.07 | Nối hành động với đầu ra, thành phần với giao dịch | Xem thuật ngữ và quan hệ ở C04–C07 |
| P5.08 | Tách các lượt dịch vụ lỗi | Đảm bảo mỗi đề chỉ có một bản chính trong ma trận |
| P5.09 | Đồng bộ chỉ dẫn khi yêu cầu viết ngắn | C04 giảm từ 881 xuống 409 ký tự ở lượt đo riêng, vẫn 5 nhóm × 2 ý |
| P5.10 | Xác định bên gửi, bên nhận và dữ liệu trả về | C03 có ví dụ chung, vẫn cần kiểm tra hướng truy vấn và tiêu chí dữ liệu |
| P5.11 | Đối chiếu ảnh và đóng gói kết quả | Kiểm tra giá, số lần gọi, nội dung, ảnh, liên kết và kích thước màn hình |

## Kết quả quan sát

| Đề | Ký tự P4 → P5 | Điểm P4 → P5 | Nhận xét |
| --- | --- | --- | --- |
| C01 · Software Engineer | 360 → 1.089 | 85,5 → 84 | Tăng từ 10 lên 16 ý. Có công dụng từng công cụ. Chữ ở hàng cuối nhỏ |
| C02 · Ngành CNTT | 396 → 989 | 88 → 86 | Giải thích môn học và dự án. Câu về Docker khẳng định quá mức |
| C03 · Frontend và Backend | 454 → 522 | 87 → 84,5 | Cùng tình huống đăng nhập. Thiếu đối chiếu dữ liệu song song, cần biên tập |
| C04 · Quy trình | 369 → 409 | 86,5 → 89,5 | Hành động và sản phẩm cụ thể hơn, giữ chữ gọn |
| C05 · Tuần hoàn nước | 376 → 445 | 88 → 85,5 | Nêu rõ năng lượng Mặt trời. Nên dùng “tích tụ” thay “thu thập” |
| C06 · Thương mại điện tử | 707 → 979 | 84 → 83,5 | Có dịch vụ điều phối và lưu đơn, sơ đồ nhiều chữ |
| C07 · Học AI | 669 → 715 | 87,5 → 87,5 | Đủ sản phẩm từng tháng. Ảnh thêm công thức ngoài danh sách chữ dù gợi ý minh họa có đề cập công thức |

Trung bình nội dung tăng từ 8,4 lên 8,6/10. Điểm tổng giảm từ 86,6 xuống 85,8/100. Tổng cộng 56 → 65 ý, 24 → 55 ý có diễn giải. Trung bình chiều cao khung từ trung vị do OCR ước lượng khi quy đổi về 390 px giảm từ 6,8 xuống 5,9 px. OCR chỉ hỗ trợ tìm vùng cần xem lại. Kiểm tra 162 trường chữ P5 đến prompt gửi model, không bảo đảm ảnh in chính xác mọi chữ.

Ưu tiên tiếp theo là giữ ví dụ ở ý quan trọng, giảm lời giải thích lặp ở tên riêng và cấp bậc, kiểm tra quan hệ dữ liệu trên một bộ đề mới. Các đề C01, C02, C06 đều bị Planner đánh dấu chật. Một ảnh chính mỗi phiên bản mỗi đề, có điều chỉnh dựa trên chính bộ đề này và có thay đổi lựa chọn thiết kế. Chưa đủ cơ sở kết luận mức tăng chất lượng tổng quát.

## Phạm vi và chi phí

Mỗi phân tích gọi Gemini 3.1 Flash Lite đúng một lần. Có 25 lượt đo văn bản độc lập qua các phiên bản, gồm 21 lượt của ba vòng, hai lượt riêng sau lỗi dịch vụ và hai lượt kiểm tra thay đổi. Tổng 5 lượt lỗi HTTP 503 hoặc timeout. Dùng bản thành công của từng phiên bản, không sửa chữ thủ công. Ảnh chính P5 lấy từ Final/C01,C05,C06,C07, Availability/C02, Direction/C03 và Brief/C04. Hai bản trung gian là Availability/C03 và Final/C04.

Đã gọi API ảnh GPT Image 2 low, 2560 × 1440, nền đục. Chi phí 9 × 50đ = 450đ, còn 1.200đ trong ngân sách ảnh. Benchmark chạy qua hàm phân tích, Planner, compiler và bước chuẩn bị prompt của worker. Trình chạy gửi prompt thật đến nhà cung cấp. Không đo toàn bộ quy trình đăng nhập, hàng đợi, PostgreSQL và thanh toán của Studio.

## Kiểm tra ngoại tuyến

Chạy từ thư mục gốc với dữ liệu benchmark cục bộ. Báo cáo dùng ảnh, bản nháp, biên nhận và kết quả OCR đã lưu. Các lệnh dưới đây không gửi yêu cầu sinh ảnh.

```powershell
node --test scripts/quality/bench.test.cjs scripts/quality/inspect.test.cjs
$env:QUALITY_P5='1'
$env:QUALITY_MATRIX='1'
go -C backend test -tags quality_eval ./internal/images ./internal/layouts ./internal/designplanner ./internal/promptpipeline -count=1
node scripts/quality/p5-report.cjs
```

Ma trận 7 đề × 3 khổ × 462 cặp bố cục và phong cách = 9.702 lần biên dịch. Báo cáo nằm ở `output/quality/p5/index.html`. Mở phần mở rộng của C03 và C04 để xem lượt đầu. Xem `cost.json` để đối chiếu lịch sử và `results.json` để kiểm tra từng điểm.
