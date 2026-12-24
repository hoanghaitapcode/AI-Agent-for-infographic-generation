# Design Planner trong Guided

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
