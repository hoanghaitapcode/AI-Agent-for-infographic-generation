# P4 · Nội dung và tương thích trong Guided Studio

**Kết quả**. Trên sáu cặp có ảnh ở cùng vòng L, điểm nội dung tăng từ 7,83 lên 8,50. Điểm ảnh tăng từ 8,19 lên 8,68. C01 không nằm trong hai trung bình này. Ở vòng N, đúng đề “Software Engineer” có điểm nội dung 6 → 8 và điểm ảnh 7,55 → 8,55 so với P3.

Mở `output/quality/p4/index.html` để xem kết quả từng đề, ảnh gốc, prompt, dữ liệu Gemini, planner, OCR và chi phí. Thư mục ảnh lớn được giữ ngoài Git. Khi dùng gói chia sẻ, giải nén rồi mở `index.html`. [Phiếu chấm P4](../../scripts/quality/p4-review.json) dùng [9 tiêu chí P3](../../scripts/quality/rubric.json). Codex chấm trực quan, mỗi cấu hình có một mẫu và seed không cố định. Khác biệt nhỏ không chứng minh ưu thế thống kê.

## Phạm vi thay đổi

- P4.01–05 điều chỉnh prompt và JSON Schema theo ngữ cảnh. Ưu tiên đề yêu cầu số nhóm cụ thể, giữ nguyên nguồn, chế độ ngắn và câu hỏi hẹp. Với tên nghề nhận diện rõ, yêu cầu 5 nhóm, gồm việc làm, kỹ năng, công cụ, môi trường và hướng phát triển. Chỉ áp dụng ràng buộc cứng cho danh sách tên nghề phổ biến bằng tiếng Anh và tiếng Việt. Với đề khác, Gemini quyết định theo hướng dẫn chung. Các ngành học có thể có môn học, kỹ năng, dự án và nghề đầu ra.
- P4.06–08 thêm hướng dẫn riêng cho 14 layout và 16 style còn thiếu. Tổng cộng 21/21 và 22/22. Giữ Best For và Recommended Pairings. Trong 462 cặp, bộ quy tắc xếp 84 rất phù hợp, 163 tốt, 204 trung tính, 10 yếu và 1 xung đột. Đây là phân loại cấu hình. Chỉ kiểm tra trực quan một phần danh mục. Cặp yếu và xung đột được bỏ qua khi tự chọn. Khi người dùng khóa cả hai, giữ nguyên lựa chọn và giảm hướng dẫn trái nhau. Ví dụ Isometric Map dùng góc xiên, Knolling giữ bảng màu và khoảng cách vật thể.
- P4.09–13 điều chỉnh cách viết nhãn trước phần mô tả, thuật ngữ tiếng Việt, từng mốc có kết quả, phân biệt nhóm chứa cả chu trình với từng bước riêng. Kiểm tra hàng so sánh, nhắc duyệt vòng lặp và lịch trình trong Studio. Thời gian chờ mặc định riêng cho phân tích từ 30 lên 40 giây, phía Studio là 45 giây. Giữ cấu hình riêng của HTTP client do bên gọi truyền vào. Không tự gửi lại, tự sửa chữ đã duyệt hoặc tự mua lại ảnh.
- P4.14 tổng hợp biên lai, số lượt gọi, phiếu chấm, ảnh và giới hạn thử nghiệm.

## Bằng chứng và giới hạn

| Vòng | Phân tích hợp lệ | Ảnh mua | Ý nghĩa |
|---|---:|---:|---|
| E, H, I | 15/21 | 0 | Thử cấu trúc, thuật ngữ và rút gọn. Giữ cả lượt lỗi. |
| J | 7/7 | 4 | Bản thử trên bộ cũ, đo ảnh hưởng của mật độ chữ. |
| K | 0 lượt gọi | 7 | Giữ nguyên TEXT LABELS của P3 và khóa thủ công 7 cặp khác nhau. |
| L | 6/7 | 6 | C02–C07 dùng Top 1, so với P3 cùng đề. C01 timeout 30 giây. |
| F | 4/6 | 2 | Git và thư viện. Hai lượt HTTP 503. Hai bản nháp còn lỗi ngữ nghĩa dừng trước khi mua ảnh. |
| M | 4/4 | 4 | Bốn cách nêu nghề, cùng đủ năm góc nhìn. Cả bốn dùng Bento Grid và Corporate Memphis. |
| N | 5/5 | 4 | Kiểm tra riêng sau điều chỉnh thời gian chờ và hướng dẫn chu trình, lịch học. N/T03 vẫn sai lịch rau mầm. |
| **Tổng** | **41/50** | **27** | **1.350đ cho ảnh, còn 1.650đ trên trần 3.000đ.** |

Mỗi lượt phân tích chỉ gửi một yêu cầu Gemini 3.1 Flash Lite. Các vòng là các lần đánh giá riêng, không ghép nhiều phản hồi thành một bản nháp. Trong 9 lượt lỗi có 4 HTTP 503, 3 timeout, 2 lượt E không ghi chi tiết nguyên nhân. Không suy ra độ sẵn sàng production từ 5 lượt cuối. Mức 50đ là chi phí từng ảnh GPT Image 2 Low 2560 × 1440. Chi phí Gemini nằm ngoài ngân sách ảnh. Ảnh P3 được dùng lại.

Các ca cần theo dõi tiếp gồm bước nhảy nghề tập sự → cao cấp ở C01, ví dụ chưa đồng nhất ở C03, thiếu chú thích riêng cho máy chủ ở C06, lịch trồng rau mầm ở T03. Hai vòng F và N đều mô tả một lứa theo lịch học 4 tuần. Lời nhắc trong Studio giúp người dùng kiểm tra, không bảo đảm phát hiện sai sự thật. K/C03 vẫn xuất hiện đường nối dù đã yêu cầu tránh. Trung bình chiều cao trung vị hộp từ OCR quy về chiều rộng 390px tăng từ 6,28 lên 6,72px ở sáu cặp. Một số ảnh vẫn phải phóng to. OCR không xác nhận độ chính xác nội dung.

## Kiểm tra và tái tạo báo cáo tại máy

Đã chạy bốn gói Go, TypeScript, ESLint trên các file thay đổi, 136 test Vitest, 4 test Node và kiểm tra gallery Chrome ở hai chiều rộng. Ma trận dùng 26 bản nháp lưu ở J, L, F, M, N × 3 tỷ lệ × 462 cặp. 36.036 lần biên dịch giữ chữ và lựa chọn. Có cả nháp không đạt nội dung để thử tính toàn vẹn. Bản chụp approved.json trong benchmark là dữ liệu thử. Test PostgreSQL tùy chọn và E2E Studio đầy đủ không nằm trong vòng xác minh này.

Các lệnh dưới đây dùng dữ liệu đóng băng trên máy phát triển. Báo cáo cần cả biên lai và khóa gốc, hai loại này không đưa vào gói chia sẻ. Không có lệnh mua ảnh hay phân tích mới.

```powershell
node --test scripts/quality/bench.test.cjs scripts/quality/inspect.test.cjs
$env:QUALITY_P4='1'
$env:QUALITY_MATRIX='1'
go -C backend test -tags quality_eval ./internal/images ./internal/layouts ./internal/designplanner ./internal/promptpipeline -count=1
Remove-Item Env:QUALITY_P4, Env:QUALITY_MATRIX
node scripts/quality/p4-report.cjs
```
