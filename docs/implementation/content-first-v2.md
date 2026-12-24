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

## Chạy lại và khoanh vùng

Chạy trên bản tích hợp `feat/content-analysis-v2` hoặc `cf-v2/06-e2e`. Ví dụ xem riêng thay đổi worker bằng `git diff cf-v2/03-snapshot..cf-v2/04-dispatch`. Các nhánh là mốc nối tiếp, không cần merge từng nhánh. Mốc 06 chuyển truy vấn sang sqlc và bổ sung kiểm tra tích hợp.

- Chạy migration Goose đến `00028_studio_content.sql` trên database thử nghiệm riêng. Không dùng database làm việc cho bộ test. Cách cài đặt trong [backend README](../../backend/README.md).
- Dùng API với `APP_ENV=test`, `USE_MOCK_IMAGE_ADAPTER=true`, `DEV_MODE=true`, `ALLOW_DB_FALLBACK=false`, `DATABASE_URL` trỏ đến database thử nghiệm. Đặt `API_ADDR=127.0.0.1:18642` và `CORS_ALLOWED_ORIGINS=http://localhost:3642`. Không nạp khóa thật. Chạy worker cùng API. Dùng bản build chạy trong thư mục thử riêng với `go.mod` và `testdata/placeholder.png` để tránh đọc .env của backend.
- Trong frontend đặt `API_INTERNAL_URL=http://127.0.0.1:18642` trước khi chạy `npm run dev -- -p 3642 --hostname localhost`. Trong terminal khác ở frontend chạy lệnh sau với Chrome đã cài.

```powershell
$env:CONTENT_V2_E2E = '1'
$env:GENERATION_BASE_URL = 'http://localhost:3642'
node node_modules/@playwright/test/cli.js test --config tests/generation/playwright.config.mts content-v2-live.spec.ts --trace off
```

Playwright tạo tài khoản, project và artifact qua API. Test chỉ chạy trên localhost, kiểm tra provider là mock trước khi tạo ảnh. Không chặn request của trình duyệt. Nếu thiếu biến bật test, file này sẽ được bỏ qua. Các ca dùng chung bộ dịch vụ, tạo dữ liệu mới mỗi lần.

| Ca | Kỳ vọng |
|---|---|
| API | Giữ bản sửa khi đầu vào không đổi. Chặn nguồn sai, tab cũ và tài khoản khác. Ghi nháp sau duyệt làm mất hiệu lực phê duyệt. |
| Guided | Nhập Software engineer, sửa, bỏ ý, reload, duyệt, sửa phụ đề và duyệt lại. Đổi sang 16:9 và bento-grid. Tạo và tải file. Kiểm tra đúng chữ, chỉ một POST phân tích và một POST sinh ảnh. |
| Quick | Giữ mô tả gốc, không tự gọi AI văn bản. Nút gợi ý thiết kế cũ chỉ chạy khi người dùng chủ động yêu cầu. |
| Nguồn trên mobile | Thử tiêu đề ngoài nguồn, sửa lại, bỏ cả nhóm và tạo ảnh chỉ có tiêu đề ở viewport 390 × 844. |

## Điểm cần xem khi kết quả chưa tốt

1. Kiểm tra `POST …/content/analyze` và [system prompt](../../backend/internal/images/content_editor.md). Trong mock, chữ được tách từ đầu vào để thử sửa và chọn. Khi dùng Gemini, kiểm tra đúng chủ thể, tiếng Việt, tính cụ thể và bằng chứng. Ví dụ Software engineer cần phân biệt công việc của kỹ sư với chương trình học CNTT. Thử thêm quy trình triển khai, so sánh hai phương án và nguồn chỉ có một câu. Không đặt chỉ tiêu số ý cho nguồn ngắn.
2. Kiểm tra `PUT …/content` và `POST …/content/approve`. Trích nguồn đối chiếu chuỗi, không xác minh tính đúng đắn của tài liệu. Mỗi artifact giữ một nháp mới nhất. Nguồn và nháp lưu trong PostgreSQL. Bản xem trước chỉ mô phỏng chữ.
3. Mở **Xem prompt gửi model** của ảnh vừa tạo. Đối chiếu TEXT LABELS với bản duyệt, kiểm tra Canvas, Layout, Variant, Style. Job lưu prompt tại thời điểm gửi. Không lấy nội dung từ nháp hiện tại để dựng lại prompt cũ.
4. Khi có ảnh thật, chấm riêng số ý thiếu/thừa, sai chính tả và dấu, độ dễ đọc, bố cục và hình minh họa. Test mock không xác định chất lượng Gemini hay model ảnh.
