# Handover kiểm thử InfoCraft: Studio, Batch và BYOK

[PR #85](https://github.com/hoanghaitapcode/AI-Agent-for-infographic-generation/pull/85) · Nhánh `feat/styles` · Khoảng 20–30 phút. Mục tiêu: kiểm tra đúng hành vi, không yêu cầu ảnh mock có chữ hoặc phong cách giống ảnh AI thật.

## Chuẩn bị

1. Checkout commit head của PR #85 và ghi SHA vào kết quả test. Làm trên project và tài khoản test, dùng **PostgreSQL riêng**, không dùng database chung hay production.
2. Làm theo [phần chuẩn bị của hướng dẫn E2E](../../manual-tests/web-e2e-main.md#chuẩn-bị-môi-trường), nhưng dùng `feat/styles`, migrate đến `00023`, bật `USE_MOCK_IMAGE_ADAPTER=true`, `DEV_MODE=true`, `ENABLE_ARTICLE_PLANNING=true` và `INFOCRAFT_PLANNING_TEXT_PROVIDER=mock`. Chỉ bắt đầu khi `/api/readyz` báo DB đã kết nối.
3. Mở DevTools → Network, bật **Preserve log** để đối chiếu request và job ID khi reload. Không chia sẻ cookie, header Authorization, API key hoặc URL kết nối DB.

**Dữ liệu thử:** “Năm 2025, khu phố có 120 hộ tham gia phân loại rác tại nhà. Có 3 điểm thu gom. Hãy trình bày bằng tiếng Việt.” Với Batch, chuẩn bị outline 2 trang “Tổng quan” và “Số liệu”, giữ nguyên 120 hộ, 3 điểm và mốc năm 2025.

## Kịch bản nghiệm thu

| ID | Thao tác | Kết quả phải thấy |
|---|---|---|
| S1 · Studio | Nhập dữ liệu mẫu và bấm **Gợi ý thiết kế**. Chọn một tổ hợp rồi đổi style bằng tay. | Có 3 gợi ý dùng được, mỗi gợi ý có lý do. Chọn cập nhật layout/variant/style tương ứng; vẫn chỉnh tay được. Bấm gợi ý **không** gửi request tạo ảnh. |
| S2 · Tạo & lưu | Bấm **Tạo ảnh**, đợi ảnh mock; tải lại trang rồi bấm **Áp dụng**. Thử lại với prompt đã sửa từ 120 thành 150. | Trước Apply, thiết kế chưa đổi. Reload không tạo thêm job; sau Apply ảnh mới được lưu. Sau khi sửa prompt, không tái dùng phân tích của dữ liệu cũ. |
| S3 · Lỗi | Làm lại với prompt rỗng hoặc trong fixture giả lập lỗi phân tích. Ở nhánh lỗi, giữ nguyên phần đã nhập rồi sửa/thử lại. | Prompt rỗng không tạo job. Khi phân tích lỗi không có request đến provider ảnh, bản nháp không mất; có thể sửa và thử lại. |
| B1 · Duyệt outline | Thử tạo Batch khi outline còn nháp. Sau đó phê duyệt đúng 2 trang và tạo lại. | Nháp bị từ chối (API 422), không phát sinh Batch/job. Bản đã duyệt tạo một Batch, hai job; dữ kiện và nội dung trang lấy từ outline, không gọi AI Text để viết lại. |
| B2 · Apply riêng | Reload khi Batch đang chạy, rồi chỉ Apply trang 1. Sau đó Apply trang 2. | Cùng Batch/job ID khi reload. Trang 1 đổi sau Apply; trang 2 và ảnh nguồn không đổi cho tới thao tác của chính chúng. |
| K1 · BYOK & retry | Dùng **fixture** BYOK: chọn key giả OpenAI hoặc Gemini, mô phỏng backend đã nhận nhưng trình duyệt mất phản hồi; reload và thử lại. | Giữ cùng idempotency key và credential ID; không tạo job trùng, không rơi sang key hệ thống. Nếu không có fixture, ghi **Blocked**, không thay bằng key thật. |
| U1 · Giao diện | Chạy S1 ở khoảng 390 px, tiếng Việt/nền tối và trên desktop, tiếng Anh/nền sáng. | Không tràn ngang; có thể chọn bằng bàn phím; tên và trạng thái lựa chọn đọc được. |

**Kiểm chứng dễ nhầm:** Mock cache phân tích mặc định không hiện chi tiết trên UI. Nếu phải kiểm chứng cache hoặc việc Batch không gọi AI Text lại, dùng số lần gọi text provider trong fixture/log test thay vì đoán qua tốc độ. Không chấm độ đúng của chữ, số hay phong cách từ ảnh mock. Vòng thử ảnh thật cần team chốt chi phí trước.

### Chạy tự động (nếu cần)

- Backend Fast: từ gốc repo, `node scripts/verification/fast.mjs backend` (Go, Node, SQLC 1.31.1; không đặt `TEST_DATABASE_URL`).
- PostgreSQL: chỉ khi có Docker đang chạy và DB test là disposable, dùng `node scripts/verification/database.mjs --provision --required` (cài Goose 3.27.3). Hai test Batch style phải **chạy và pass** ở lane DB; không được bỏ qua ở đây.
- Ưu tiên nếu ít thời gian: **S1 → S2 → B1 → B2**. Đánh dấu K1 Blocked nếu thiếu fixture BYOK, không tính là Pass.

## Trả kết quả cho Hải

```text
Commit / trình duyệt / viewport:
Môi trường: mock / fixture BYOK
Kết quả: S1 [ ] S2 [ ] S3 [ ] B1 [ ] B2 [ ] K1 [ ] U1 [ ]
Fail/Blocked: ID, bước tái hiện, kỳ vọng → thực tế
Bằng chứng: ảnh chụp hoặc Batch/job ID đã che thông tin nhạy cảm
```
