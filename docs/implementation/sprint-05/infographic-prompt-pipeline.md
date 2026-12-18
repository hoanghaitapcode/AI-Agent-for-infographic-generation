# InfoCraft: pipeline prompt cho Studio và Batch

## Các phần chính

| File / thư mục | Vai trò |
| --- | --- |
| `backend/internal/layouts/` | Catalog 21 layout, 12 variant và 22 style. Chỉ nạp hướng dẫn cho lựa chọn hiện tại; giữ ID đã lưu. Catalog layout hiện có tham chiếu Baoyu Infographic. |
| `backend/internal/promptpipeline/analysis.go`, `structured_content.go`, `validation.go`, `recommendation.go` | Một lượt AI text tạo phân tích, nội dung và ba gợi ý. Tách dữ kiện, nhãn chữ, mô tả hình và yêu cầu thiết kế; không dùng ID ngoài catalog. |
| `backend/internal/promptpipeline/references/` và `compiler.go` | Hướng dẫn về nội dung và khung prompt dùng chung. Ghép dữ kiện với layout, variant, style, tỷ lệ và ngôn ngữ; không tự cắt nhãn. |
| `backend/internal/promptpipeline/design_cache.go`, migration `00022` | Tái dùng phân tích trong 24 giờ theo tài khoản, project và nội dung/ngôn ngữ; không phụ thuộc layout, style hoặc nguồn phí. |
| `backend/internal/images/design*.go`, `worker.go` và các adapter | Suggest chỉ trả đề xuất. Image worker dựng prompt trước khi gọi provider; giữ nguyên nguồn phí đã chốt và không gửi yêu cầu ảnh nếu chuẩn bị thất bại. |
| `backend/internal/planning/batch_*.go`, migration `00023` | Lưu snapshot từng trang từ outline đã duyệt và đưa vào cùng compiler, không phân tích hoặc viết lại bằng AI text. |
| `frontend/src/features/generation/` | Ba gợi ý có ảnh mẫu cục bộ, cho phép chọn và chỉnh thủ công. Retry giữ tham số đã gửi cùng lựa chọn billing, không mất bản nháp khi phân tích lỗi. |

## Luồng sử dụng

- **Studio:** nhập nguồn (tối đa 10.000 ký tự) → Enhance hoặc Gợi ý thiết kế nếu cần → chọn/chỉnh layout, variant và style → Tạo ảnh → worker lấy bản phân tích còn hợp lệ hoặc chuẩn bị bản mới → xem kết quả → Apply riêng. Gợi ý không tạo ảnh. Đổi style không buộc gọi lại AI text nếu bản nội dung còn hiệu lực.
- **Batch:** duyệt outline → tạo Batch → tạo prompt cho từng trang từ nội dung đã duyệt → sinh và xem từng ảnh → Apply từng trang. Batch cũ chưa có snapshot tiếp tục dùng luồng cũ.

Trong môi trường mock, dùng bộ phân tích giả lập; ngoài mock, Studio dùng Gemini Text của hệ thống, độc lập với key sinh ảnh của người dùng. Nếu Gemini Text lỗi, Studio không chuyển sang gọi ảnh trả phí. Các job không dùng pipeline mới và thao tác Edit giữ hành vi cũ.

**Kiểm chứng:** bộ kiểm thử compiler gồm 2.310 trường hợp, kiểm tra thêm HTTP/worker với dữ liệu giả, cách ly cache trong PostgreSQL, retry BYOK và đường chạy Batch. Không bao gồm chấm chất lượng chữ hoặc hình qua API sinh ảnh thật; vòng đó cần thống nhất chi phí trước.

Bản thử nghiệm dùng PostgreSQL 17 qua TLS: 36/36 ca bắt buộc, 1.198 kiểm tra Go đạt và 1 ca trình duyệt Go tùy chọn không chạy. Vitest bản cuối đạt 401/401. Trước bản chỉnh thời gian chờ 30 giây, build Next.js và 43/43 ca Chromium Generation đạt với HTTP fixture, gồm 390 px (VI, nền tối) và 1.440 px (EN, nền sáng). Race test phạm vi catalog/compiler đạt; toàn bộ nhóm race Image R04 không được dùng làm tiêu chí xanh vì đã tái hiện lỗi cạnh tranh ở bản gốc.
