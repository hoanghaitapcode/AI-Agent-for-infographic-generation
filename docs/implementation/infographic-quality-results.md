# Kết quả P0–P3 · Guided Studio

[Phạm vi và tiêu chí](infographic-quality-p0-p3.md) · [Đề bài](../../scripts/quality/cases.json) · [Trọng số](../../scripts/quality/rubric.json) · [Phiếu chấm](../../scripts/quality/review.json)

**Quyết định đề xuất**. Giữ thay đổi trên nhánh P3 để kiểm tra tiếp. Đã đạt mức tăng trung bình và khả năng chọn bố cục. Chưa đạt mục tiêu được ưu tiên ở 5/7 đề. Ưu tiên xử lý thiếu ý ở C01 và đo khả năng đọc trên điện thoại trước khi phát hành.

## Mốc kỹ thuật

| Mốc local | Thay đổi và bằng chứng | Giới hạn |
|---|---|---|
| P0 · f604fcbb | Đối chứng từ fbb29a16. Phát lại 9 prompt SC08 trùng bản cũ. Khóa lượt gửi, kiểm giá, kiểm số request phân tích, lưu bản nháp đầu tiên. | Chống yêu cầu phân tích đồng thời cho cùng artifact trong một tiến trình API. Chưa bảo đảm khóa giữa nhiều instance. |
| P1 · be58d6c6 | Một JSON mô tả quan hệ giữa các ý, giữ cặp nhãn và mô tả, loại gợi ý cũ sau khi sửa. Studio giải thích lựa chọn. | Cảnh báo thiếu ý bổ sung trên P2 sau khi thấy C01. Không tự viết bù. Bộ B chấm bản nháp gốc. |
| P2 · 6c60c7e2 | Xét quan hệ, độ dài dòng, vùng chữ và tỷ lệ khung. Giữ lựa chọn tay. Có hướng dẫn riêng cho 7/21 layout và 6/22 style, phần còn lại dùng hướng dẫn chung. | P2.03 mới hiệu chỉnh thực nghiệm. B/C02 và B/C05 báo chật nhưng chưa thấy cắt chữ. C04 và C06 vẫn khó đọc ở khổ nhỏ. Chưa đủ nhãn để ước tính tỷ lệ báo sai và bỏ sót đáng tin cậy. |
| P3 · c02a1dd3 + báo cáo | Văn bản đã duyệt gắn với job và phiên bản ảnh. Mở bằng bàn phím, sao chép được, ghi rõ chưa đối chiếu tự động. | Ảnh cũ thiếu dữ liệu có thể không có bản văn. P3.07 giữ OCR ngoại tuyến vì có báo nhầm dấu tiếng Việt. Không tự sinh lại ảnh. |

## Chi phí và phương pháp

| Bộ | Thử nghiệm | Gemini | Ảnh thật | Chi phí ảnh |
|---|---|---:|---:|---:|
| A | SC08, chọn gợi ý đầu | 7 | 6 | 300đ |
| B | Nội dung mới và planner mới, chọn gợi ý đầu | 7 | 7 | 350đ |
| C | Dùng lại chữ, layout, variant và style của A qua compiler mới | 0 | 6 | 300đ |
| D | Lặp prompt B/C01 hai lần và giữ cùng layout/style trên C03, C06 | 0 | 4 | 200đ |
| **Tổng** | **GPT Image 2 Low, 2560 × 1440, 50đ/ảnh** | **14** | **23** | **1.150đ** |

Còn **2.850đ** trong ngân sách ảnh 4.000đ. Chi phí text nằm ngoài phép tính. Gemini 3.1 Flash Lite nhận đúng một request cho mỗi đề ở từng phiên bản A, B. Không gọi lại để sửa JSON. C và D dùng lại dữ liệu để tách ảnh hưởng của compiler và độ biến thiên khi sinh ảnh. Các file approved.json là bản chụp phục vụ benchmark. A/C04 đánh đồng mã nguồn với sản phẩm thực thi nên dừng trước khi mua ảnh, loại cả đối chứng C/C04.

## Kết quả chấm ảnh

Codex chấm trực quan theo 9 tiêu chí. Mức ưu tiên là nhận định tổng thể, C05 chênh 0,10 được xem là tương đương. Không cố định seed. Mỗi ô A/B có tối đa một ảnh. Chưa thử nghiệm với người đọc thực tế.

| Đề | A | B | Nhận xét |
|---|---:|---:|---|
| C01 · Kỹ sư phần mềm | 7,95 | 7,55 | Cả hai thiếu nơi làm việc. B còn thiếu công cụ dù lộ trình rõ. |
| C02 · Ngành CNTT | 6,20 | 7,80 | B giải thích học gì trong ngành. |
| C03 · Frontend và Backend | 6,85 | 8,55 | B so sánh theo hàng. Thiếu ví dụ đăng nhập cụ thể. |
| C04 · Quy trình phần mềm | — | 8,25 | B có 5 bước kèm đầu ra. Chỉ chấm riêng. |
| C05 · Vòng tuần hoàn nước | 8,20 | 8,10 | Cả hai thể hiện vòng lặp. Cần sửa từ “thu thập” ở B. |
| C06 · Thương mại điện tử | 6,80 | 8,40 | B tách thành phần hệ thống và luồng đặt hàng. |
| C07 · Lộ trình học AI | 6,95 | 8,05 | B đủ tháng 1–6. Cần nêu sản phẩm thực hành. |
| **6 cặp** | **7,16** | **8,08** | **+0,92 điểm. B thắng 4, A thắng 1, hòa 1.** |

- Với draft B khổ 16∶9, Top 1 phù hợp quan hệ ở 7/7 đề, nên Top 3 cũng có lựa chọn phù hợp ở 7/7. Khi dùng lại draft A, planner mới sửa được C03 nhưng C05 và C06 vẫn tuyến tính. Cùng một bố cục không thể khôi phục nội dung bị thiếu.
- Ba ảnh cùng prompt B/C01 giữ vị trí tiêu đề, nhân vật và lộ trình, khác chi tiết đồ họa. Dùng chung Bento Grid và Corporate Memphis cho C03 và C06 giữ bảng màu nhưng làm yếu trục so sánh C03.
- Trung vị chiều cao hộp từ OCR theo từng ảnh B quy về rộng 390px chỉ khoảng 5,6–7,2px. Cần phóng to hoặc mở bản văn. Đây là ước lượng, không chứng nhận WCAG. OCR ngoại tuyến trên 23 ảnh và 3 mẫu cũ có cả cảnh báo đúng lẫn báo nhầm, ví dụ “Rà soát lỗi”. Phải xem ảnh gốc khi kiểm tra lỗi chữ.

## Kiểm chứng

- 14 draft × 3 tỷ lệ × 462 cặp layout/style = 19.404 lượt kiểm tra ngoại tuyến giữ chữ và lựa chọn tay. Bao gồm draft lỗi A/C04 để kiểm tra tính toàn vẹn. Chỉ 23 lượt sinh ảnh thật.
- Đã chạy thành công các gói Go images, layouts, designplanner, promptpipeline, 3 test Node, TypeScript, ESLint, 135 test Vitest và 5 E2E Chrome. E2E dùng Next.js, Go, PostgreSQL kiểm thử và provider giả lập. Các API thật được gọi riêng qua benchmark.
- Mở `output/quality/index.html` hoặc giải nén gói bàn giao và mở `index.html`. Kiểm tra chi phí tại `cost.json`, bảng tổng hợp tại `matrix.json`. Ảnh gốc, prompt, kế hoạch, JSON và OCR nằm trong từng thư mục đề. Gói không chứa mã job và biên lai nội bộ.
- Các lệnh dưới đây chạy ở thư mục gốc, dùng dữ liệu đã có tại máy. Bước cuối cần biên lai và khóa ngân sách gốc ngoài gói chia sẻ. Không gọi API trả phí.

```powershell
node --test scripts/quality/bench.test.cjs scripts/quality/inspect.test.cjs
$env:QUALITY_MATRIX='1'
go -C backend test -tags quality_eval ./internal/images -run '^TestQualityCatalogMatrix$' -count=1
Remove-Item Env:QUALITY_MATRIX
node scripts/quality/report.cjs
```
