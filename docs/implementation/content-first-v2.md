# Content-first V2 · kiểm tra theo nhánh

Gốc là feat/content-analysis-v2 tại 35c4e69c. Các nhánh cf-v2 nối tiếp nhau. So sánh với nhánh ngay trước để khoanh vùng lỗi. Không thay thế Article Planning, Poster, MCP hay job cũ.

| Mốc | Thay đổi | Cách kiểm tra |
|---|---|---|
| 01-contract | Hợp đồng một trang và kịch bản trình duyệt | Trên main chưa có chế độ Duyệt nội dung trước |
| 02-analysis | Một lần Gemini, xác thực nội dung, nguồn và bộ đánh giá | So sánh chủ đề ngắn với văn bản nguồn, lỗi không được gọi lại |
| 03-snapshot | Lưu nháp và duyệt theo tài khoản, artifact và phiên bản | Tải lại trang, sửa từ hai tab, từ chối bản cũ |
| 04-dispatch | Quick và Guided đi vào worker hiện tại | Không phân tích lại, giữ nguyên chữ, style và tỉ lệ |
| 05-studio | Mô tả → Nội dung → Thiết kế → Kết quả | Sửa một ý, bỏ một ý, xem trước, tạo ảnh và tải xuống |
| 06-e2e | Kiểm chứng tích hợp | Chrome → Next → Go → PostgreSQL riêng → worker → ảnh mock |

**Hợp đồng.** Người dùng nhập prompt hoặc nguồn, chọn ngôn ngữ và giới hạn nguồn. Một lượt tạo tiêu đề, phụ đề, đối tượng, mục tiêu, hình chính và các nhóm. Mỗi nhóm có tiêu đề, hình thức, mô tả hình và các ý riêng. Thông tin cần bằng chứng nằm ngoài chữ in. Không áp đặt cùng số ý cho mọi chủ đề. Cho phép duyệt chỉ tiêu đề.

**Vòng đời.** Mở lại cùng đầu vào giữ bản sửa. Lưu nháp không duyệt. Duyệt ghi lại đúng phiên bản. Chỉ nội dung được chọn vào prompt. Đổi thiết kế không gọi AI nội dung. Chỉnh nội dung cần duyệt lại. Khi provider lỗi, giữ đầu vào và cho người dùng chủ động thử lại.

**Đánh giá.** Tách số lượt gọi AI, tính hợp lệ JSON, nguồn, ý bị mất và khả năng đọc ảnh. E2E với ảnh giả lập kiểm tra việc chuyển dữ liệu và thao tác. Chất lượng biên tập và chất lượng ảnh phải chấm riêng bằng đầu ra thật.
