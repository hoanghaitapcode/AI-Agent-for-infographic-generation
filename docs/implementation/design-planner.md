# Design Planner trong Guided

## Phase 1–5 · Kiểm soát tính nhất quán

Phần này mô tả phiên bản sau DP10. Các mốc DP bên dưới ghi lại bản trước thay đổi.

### 1. Bộ ảnh đối chứng

Mốc fbd252c1 dùng GPT Image 2 Low, 2560×1440, Bento Grid, Corporate Memphis và tiếng Việt. Dùng lại bản duyệt Software Engineer của DP10, tạo thêm 4 bản bằng Gemini 3.1 Flash Lite. Đưa từng bản qua planInput, Compose và CompilePrompt. Gửi từng prompt trực tiếp tới GPTi2, mỗi yêu cầu một ảnh. Kiểm tra giá 50đ và ngưỡng 1.500 token miễn phụ phí trước mỗi lượt. Cả 7 ảnh có giá 350đ tổng cộng. Báo cáo cục bộ ở `output/consistency/index.html`. Ảnh và dữ liệu thử nghiệm nằm ngoài Git.

Ba lần sinh Software Engineer cùng prompt giữ vị trí tiêu đề, hình bên phải, bốn nhóm, chữ xanh đậm và hai màu nền. Biểu tượng, cách tô nền và minh họa lộ trình thay đổi. Lượt đầu có thêm số thứ tự 1–3 theo chỉ dẫn cũ về các bước. Giữa các nghề, độ đậm của tiêu đề và bảng màu tương đối nhất quán. Sáu ảnh có lưới 2×2 với nhiều chữ nhỏ. Kế toán có ba nhóm, tiêu đề giữa và hình lớn ở ô trái. Bảy ảnh chỉ khảo sát một cặp layout và style, chưa đối chiếu từng ký tự trên ảnh.

### 2. Mật độ trước khi duyệt

Đầu vào phân tích có thể thêm aspect và detail. Với khung 16:9, mục tiêu brief, standard, detailed lần lượt là 420, 650 và 850 ký tự. Khung 2.35:1 dùng 70%, 2:3 và 9:16 dùng 90%. Đây là ước lượng cho lần biên tập, độc lập với sức chứa từng layout ở bước thiết kế. API trả targetCharacters để giao diện cảnh báo theo phần đang chọn. Người dùng có thể duyệt nguyên văn. Đổi thiết kế sau khi duyệt chỉ tính lại bố cục.

| Chủ đề | Ký tự trước → sau | Số ý trước → sau |
|---|---:|---:|
| Software Engineer | 1.052 → 789 | 12 → 9 |
| Data Analyst | 1.078 → 664 | 11 → 7 |
| Graphic Designer | 954 → 546 | 12 → 9 |
| Digital Marketing | 1.174 → 634 | 11 → 8 |
| Accountant | 809 → 405 | 9 → 6 |

Mỗi nghề có một mẫu mỗi phiên bản. Nội dung sau được tạo lại bằng Gemini ở mức standard, 16:9. Một lượt Accountant gặp HTTP 503 và được chạy lại thủ công. Hai bản vượt mục tiêu 650. Số ý giảm nên cần xem cả mức bao phủ thông tin khi so sánh độ dài.

### 3–5. Quy tắc thiết kế và compiler

- Bento Grid, Hub Spoke và Linear Progression có hai phần Guided Structure và Guided Adaptation trong Markdown. Ba tệp trong backend/internal/layouts/guided bổ sung bảng màu theo vai trò, kiểu chữ, hình khối và ánh sáng cho Corporate Memphis, Hand Drawn Edu và Claymation. Tách các tệp này để job cũ đọc toàn văn style không bị thay đổi.
- Không chọn gì thì Planner đề xuất tối đa ba cặp. Chọn một thành phần thì chỉ ghép phần còn thiếu. Đủ hai thành phần thì trả lại cặp đã chọn. Người dùng có thể xóa lựa chọn để xem lại gợi ý. Bản chỉ có tiêu đề dùng thiết kế thủ công.
- Khi gửi job, backend lập Contract từ nội dung duyệt và lựa chọn. Bố cục đặt vùng, style đặt nhận diện, ưu tiên nội dung quyết định mức nhấn. Khi nhiều chữ, tăng không gian cho chữ và giảm trang trí. Hình chính lớn của Bento vẫn giữ vai trò cả khi dense. Khi bố cục hàm ý dữ liệu không có trong nội dung, chỉ giữ đặc trưng hình thức.
- Guided kiểm tra selection và ID nhóm, giữ riêng TEXT LABELS và đóng băng prompt trước khi worker chạy. So sánh lại cùng 10 bản nội dung cho thấy khối chữ giống hệt giữa hai compiler. Bộ test còn kiểm tra 9 cặp thiết kế và các thao tác duyệt, bỏ ý, mở lại tỷ lệ và đổi thiết kế trong Chrome. Sau sửa mới kiểm chứng đến prompt và ảnh mock. Cần benchmark ảnh thật lần hai để xác nhận tác động lên hình vẽ.

## DP01–04 · Catalog và phân tích

Đã đối chiếu 21 layout và 22 style dưới backend/internal/layouts. Layout thể hiện quan hệ giữa các ý. Style mô tả cách vẽ. Best For và Recommended Pairings là gợi ý chọn, không phải chữ in. Metadata bổ sung ở backend/internal/designplanner/catalog.go, cùng ID với thư viện. TestCatalogCoverage phát hiện ID thiếu hoặc lệch. Không thay đổi recipe dùng chung với Quick, Poster, MCP.

Gemini trả designIntent và priority trong cùng JSON của lượt phân tích. Nháp cũ vẫn mở được khi thiếu các trường này. Không tự phân tích lại. Các nhãn đối tượng, mục đích và chủ đề là gợi ý ban đầu. Nếu thay đổi hẳn chủ đề, nên phân tích lại mô tả.

## DP05–09 · Từ bản duyệt đến ảnh

POST /api/v1/projects/{id}/artifacts/{artifactId}/content/plans nhận version và options gồm size, layoutId, variantId, styleId. Chỉ dùng bản đã duyệt đúng tài khoản, artifact và phiên bản. Trả profile, plans và selected. Không đọc khóa, không gọi model. Bản chỉ có tiêu đề vẫn chọn được thiết kế thủ công.

Phần chữ được lọc một lần ở planInput. Tính lại số ký tự, số ý, loại nhóm và mật độ. Đánh giá layout, style và tương thích theo trọng số 45/35/20, trừ điểm khi quá tải, loại cấu trúc không phù hợp khỏi đề xuất. Ưu tiên đa dạng trước khi lặp layout. Điểm và ngưỡng là heuristic, chưa được hiệu chuẩn. Kiểm tra số chỉ là tín hiệu sơ bộ, không xác minh số liệu. Khi tắt style có thể có dưới ba gợi ý.

Ba thẻ dùng HTML/CSS với tên nhóm và ảnh mẫu có sẵn. Đây là phác thảo, không dự đoán chính xác ảnh model. Lựa chọn thủ công có ưu tiên. Worker nhận prompt đã đóng băng. Khi tạo job, server tính lại composition từ nội dung đã duyệt và lựa chọn, không nhận chỉ dẫn compiler từ client. Biến thể tuần tự dùng process hoặc timeline. Những layout còn lại dùng lựa chọn variant thủ công của Studio khi có.

## DP10 · Kiểm thử

Chạy Go test và vet theo backend/README.md. Chạy Chrome với dịch vụ mock theo content-first-v2.md. Bộ test kiểm tra phiên bản, ba thẻ, lựa chọn, đổi tỉ lệ và kiểm tra chỉ dẫn trong prompt. Không tự động chạy API tính phí trong CI.

A/B thủ công với Software engineer dùng một bản duyệt của Gemini 3.1 Flash Lite. Cả hai dùng GPT Image 2, 16:9, 2K High. B chạy trước với Bento Grid và Corporate Memphis. A dùng API cũ, Bento Grid và style tự do. TEXT LABELS giống hệt. A có hình chính lớn hơn, B phân vùng đồng đều và đánh số lộ trình. Chỉ một cặp, thay đổi cả style và composition. Sau thử nghiệm đã sửa cách đếm khoảng trắng, thu hẹp bộ lọc CTA để giữ từ rectangular và bổ sung cảnh báo style. Bản cuối kiểm tra lại bằng mock.
