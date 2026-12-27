# Content-first S01–S07

Nhánh `feat/content-first-simplified` tách từ `94bba593`. Luồng Studio gồm nhập đề, duyệt nội dung cùng thiết kế, và xem kết quả. Mỗi lượt phân tích gửi một yêu cầu Gemini. Sửa bản nháp và xem lại gợi ý dùng dữ liệu đã lưu. Sinh ảnh là yêu cầu riêng sau duyệt.

| Mốc | Commit | Cách kiểm tra |
| --- | --- | --- |
| S01.1 | ac8ec167 | Khóa SHA-256 của 7 đối chứng P5, thêm 3 đề và giới hạn 24 ảnh cho toàn đợt. |
| S01.2 | 7b40f03d | Thêm dấu chấm vào tiêu đề hoặc tên nhóm trên 7 đề. Gợi ý cấu trúc phía server còn nguyên, chữ sửa xuất hiện trong prompt. |
| S02 | 80ea54de | Xem chính sách nội dung tại `backend/internal/images/content_editor.md`. Một lần phân tích tạo bản nháp, quan hệ và gợi ý. |
| S03 | 403fc977 | Bỏ nhận dạng chủ đề bằng regex và số nhóm mặc định theo nghề. Giữ yêu cầu đếm tường minh và yêu cầu viết ngắn. |
| S04.1 | 93158199 | Có thể xem thiết kế trên bản nháp đã lưu. Từ chối phiên bản cũ. Ưu tiên phương án dễ đọc. |
| S04.2 | 61753fee | Dùng chung trọng số 45% nội dung – bố cục, 25% dễ đọc, 20% bố cục – phong cách, 10% nội dung – phong cách. Lựa chọn của người dùng giới hạn danh sách. |
| S05 | 9b9d29c1 | Gộp sửa nội dung và chọn thiết kế. Một nút duyệt rồi tạo ảnh. Gửi đúng phiên bản đã duyệt. |
| S06 | 3a927e3f | Compiler ghép sáu phần, dùng vị trí cặp nhãn có cấu trúc, bảo toàn TEXT LABELS đến worker. |
| S07.1 | 462292fd | Cho phép bỏ description. Trước đó 80/80 ý đều có diễn giải trên 10 bản thử, kể cả khi được yêu cầu ngắn. |
| S07.2 | 03f23245 | Chạy E2E trên Chrome, sửa tiêu đề, chọn thiết kế, xem mobile, duyệt, kiểm tra worker. |
| S07.3 | 428bcbd9 | Phát lại 10 bản ở 3 tỷ lệ và khóa thiết kế cũ cho C04, C05, H03. |
| S07.4 | Báo cáo | Kiểm tra đầu vào, chữ, giá và liên kết. Ghi nhận cả trường hợp giảm chất lượng. |

## Kết quả

| Mẫu | P5 | S07 | Điểm nội dung P5 → S07 |
| --- | ---: | ---: | ---: |
| 7 đề cũ | 85,8 | 83,1 | 8,6 → 6,9 |
| 3 đề bổ sung | 78,7 | 82,8 | 7,0 → 7,3 |
| Cả 10 đề | 83,7 | 83,0 | 8,1 → 7,0 |

Đánh giá thủ công theo `scripts/quality/rubric.json`. Một ảnh chính mỗi đề mỗi phiên bản. Dùng lại điểm và ảnh đã lưu của 7 đề P5. Ba đề bổ sung đã được xem trong lúc tinh chỉnh. Tách riêng ảnh thử và ảnh khóa thiết kế. Số điểm thể hiện chất lượng mẫu quan sát được. Chưa có đủ lượt lặp để kết luận nguyên nhân thay đổi.

Trên bảy đề cũ, 65 → 62 ý, 55 → 41 diễn giải, 5.148 → 4.451 ký tự. Chiều cao trung bình của trung vị khung từ OCR ở chiều rộng 390 px chỉ tăng từ 5,9 lên 6,0 px. C01 thiếu kỹ năng và nơi làm việc trong JSON. C02 thiếu môn học và nghề cụ thể. C07 gộp tháng và thiếu đầu ra thực hành. C04 và C06 có mạch đọc tốt hơn. Kiểm tra kỹ nội dung C03, C05, H02, H03 trước khi dùng để dạy.

Chưa khuyến nghị thay P5 trên diện rộng. Ưu tiên đo số yêu cầu nội dung được đáp ứng ở JSON trước khi chấm hình thức. Giữ một lần gọi phân tích, cho người dùng bổ sung nội dung ở màn duyệt. Tránh tự thêm kiến thức bằng luật theo tên chủ đề.

## Kiểm tra và tái hiện tại máy có dữ liệu đã lưu

- Bộ Go và go vet đã qua với PostgreSQL kiểm thử riêng. Frontend qua 138 test cùng kiểm tra TypeScript và ESLint trong phạm vi đã sửa.
- `scripts/quality/s-studio.cjs` cần Studio chạy local với provider mock và biến STUDIO_TEST_URL. Kịch bản tạo tài khoản kiểm thử trong cơ sở dữ liệu riêng. Phiên đã đo có một analyze, một approve và một generate. Benchmark thật chạy tách khỏi UI.
- Đợt này có 26 yêu cầu Gemini 3.1 Flash Lite, bao gồm ba đề đối chứng và ba lượt lỗi dịch vụ. Mỗi lần đo lại dùng một lượt độc lập cho đề chưa có đầu ra. Bốn ảnh thử, ba ảnh đối chứng, mười ảnh cuối và ba ảnh khóa thiết kế dùng GPT Image 2 low 2560 × 1440 với nền đục. Tổng 20 × 50đ = 1.000đ, còn 200đ.
- Dữ liệu tại `output/quality/simplified` và `output/quality/p5` nằm ngoài Git. `index.html` là báo cáo, `cost.json` là sổ chi phí, `results.json` là điểm và `matrix.json` là kết quả 13.860 tổ hợp. Gói ZIP dành cho xem kết quả không chứa biên nhận riêng của dịch vụ.
- Kiểm tra khớp chữ trong prompt chỉ đảm bảo đến lúc gửi model. OCR và xem ảnh là bước đánh giá riêng.

Chạy từ gốc repo để kiểm tra ngoại tuyến các bản đã lưu, không gửi yêu cầu sinh ảnh.

```powershell
$env:QUALITY_SIMPLE='1'
$env:QUALITY_MATRIX='1'
$env:QUALITY_SIMPLIFIED='1'
go -C backend test -tags quality_eval ./internal/images -run '^(TestQualityCatalogMatrix|TestSimplifiedReviewReplay)$' -count=1
node --test scripts/quality/bench.test.cjs scripts/quality/inspect.test.cjs
node scripts/quality/s-report.cjs
node scripts/quality/s-check.cjs
```
