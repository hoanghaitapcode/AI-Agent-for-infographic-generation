# Task 10 · Kết quả hồi quy Content-first Generation

Đối chiếu 22 ca trong [đặc tả v2](../specs/content-first-generation.md) từ bản nền `20c7cd1`. Phát hiện một lỗi lưu prompt khi mất ACK, đã sửa ở `0822ec0` và kiểm tra lại bằng fixture. **Chưa có một lượt chạy xuyên suốt từ Chrome đến PostgreSQL và provider cho từng ca.**

| Lớp và bằng chứng | Kết quả | Phạm vi |
|---|---|---|
| [Studio · Playwright](task10-browser.md) | 9 PASS · 13 PARTIAL · 0 NOT RUN · 0 FAIL | Chrome với HTTP fixture. 75/75 test riêng biệt qua sau các lượt chạy lại, gồm test ngoài bảng. Vẫn còn timeout điều hướng chưa rõ nguyên nhân. |
| [Studio · Vitest](task10-studio.md) | 497/497 lượt trong 66 tệp tại `fc8ebf2`. Typecheck và ESLint trên các tệp đã kiểm tra đều qua. | jsdom kiểm tra thêm hành vi sửa Draft, response muộn, retry và thứ tự ACK. Không cộng vào kết quả Chrome. |
| [API · Go và PostgreSQL](task10-api.md) | 19 PASS · 3 PARTIAL · 0 NOT RUN · 0 FAIL | DB riêng, mock text và image provider. Xác nhận payer và dispatch trong test, không xác nhận giao dịch thật. |

## A. Đối chiếu theo ca

Mỗi ID tra được trong hai báo cáo Playwright và API ở trên cùng tên test, fixture và cấu hình. PASS chỉ xét yêu cầu của lớp tương ứng. PARTIAL còn thiếu bước, NOT RUN chưa có phép thử trực tiếp. Cột cuối ghép các quan sát độc lập và ghi rõ khi dùng Vitest. Ảnh thật chỉ áp dụng cho RM-03 theo bảng B.

| Ca | Kỳ vọng | Chrome | API | Thực tế và giới hạn |
|---|---|---|---|---|
| RM-01 | Guided Auto cho bỏ ý AI, Source-only chỉ giữ nguồn | PASS | PASS | Chrome thử cả hai mode nguồn, cho xóa AI và chỉ gửi Analysis, Outline. API trả 1 ý nguồn + 1 AI không số, Source-only còn 1 ý, mỗi Analyse 1 text và 0 ảnh. Vitest xóa AI, lưu nguyên Evidence nguồn. |
| RM-02 | Sửa, reload, duyệt đủ 4 ý và 2 Must-Keep | PARTIAL | PASS | API giữ 4 ý standard, 2 trích dẫn bắt buộc và câu màu áo đã sửa. Chrome chỉ sửa và duyệt 1 nhãn. |
| RM-03 | Đổi riêng Style, giữ chữ và Page ID | PARTIAL | PASS | API giữ Snapshot v3, `_page-1`, thứ tự và Text Placement với 1 nhãn. Chrome chỉ gửi Chalkboard. Cặp 4 ý riêng ở bảng B. |
| RM-04 | Auto giải thích cách chia, chuyển Section và lưu 2 trang | PARTIAL | PASS | API có lý do, chuyển 2 ý cuối và đọc lại đúng ID, thứ tự. Chrome reload đúng thứ tự, thiếu bước chuyển Section kèm lý do. |
| RM-05 | Phân biệt thiếu nguồn và mất coverage, chặn duyệt | PARTIAL | PASS | Chrome hiển thị hai loại lỗi trên fixture khác. API giữ cả hai blocker với “99 danh hiệu” và trả 422 khi duyệt. |
| RM-06 | Gộp trùng, giữ Evidence sân và loại ý bỏ qua | PARTIAL | PASS | Chrome thử 2 preview và lưu Draft, chưa Generate. Chrome và Vitest lưu đúng Santiago Bernabéu và nguồn, bỏ “Áo trắng”. API riêng gửi tên sân 1 lần, loại “Ý khác”. |
| FG-01 | Override Audience, Goal và giữ chữ khi response cũ đến | PARTIAL | PARTIAL | API lưu override, Chrome giữ câu sửa qua reload. Chỉ Vitest thử phản hồi muộn và giữ “chuyên gia”, summarize, “Hiệp hai”. |
| FG-02 | Style giữ Snapshot, sửa Title buộc duyệt lại | PARTIAL | PASS | API xóa liên kết duyệt và trả 409 cho version cũ. Chrome bỏ Suggest cũ, chưa sửa Title từ tab thứ hai. |
| FG-03 | Suggest có lý do, lọc kết quả thiếu, Manual khi lỗi | PASS | PASS | Chrome thấy 3 lý do, giữ chọn tay khi timeout hoặc sai ID. API kiểm tra xếp hạng 0–3, không tạo job ảnh. |
| FG-04 | Quick giữ Guided Draft kể cả khi tắt Planning | PARTIAL | PASS | API 1 job, 0 Batch, giữ Draft. Chrome thử chuyển mode và tạo riêng. Vitest tạo Quick rồi trở lại Draft với Planning bật và tắt. |
| FG-05 | Single và Batch đúng payer, settings, không submit trùng | PARTIAL | PASS | API kiểm tra BYOK và on-demand, settings sai trả 400, chưa rõ kết quả trả 409 khi retry. Chrome xác nhận 202 và replay, thiếu đủ tổ hợp payer và settings lỗi. |
| FG-06 | Đọc Outline cũ, nối polling, giữ input khi Analyse lỗi | PARTIAL | PASS | Chrome reload Batch và nhận 2 ảnh. Vitest giữ input sau 503. API đọc bản cũ và giữ Draft sau lỗi, 0 job mới trên fixture riêng. |
| 82.1 | Chặn Batch từ Draft | PASS | PASS | Chrome không có nút tạo và 0 POST. API 422, 0 Batch, 0 job. |
| 82.2 | Reload giữ Batch và 2 job, Apply riêng | PASS | PASS | Chrome lưu lần lượt 2 trang. API giữ ID, chưa gắn ảnh trước Apply, chỉ đổi trang đích và giữ thiết kế nguồn. |
| 82.3 | Giữ Page ID, cô lập chủ sở hữu | PASS | PASS | Cả hai lớp Apply đúng `_page-1`, `-page-2`. API trả 404 cho tài khoản khác. |
| WF-01 | Guided chọn Proceed, Enrich, Clarify | PARTIAL | PASS | API giữ 3 bước, thêm AI không Evidence với Topic, giữ “Bóng đá” khi Clarify. Mỗi Analyse 1 text, 0 ảnh. Chrome chỉ thử Clarify. |
| WF-02 | Xem SVG cả hai mode, chỉ tạo ảnh khi xác nhận | PASS | PARTIAL | Chrome kiểm tra 9 mẫu × 4 tỉ lệ × 2 mode, không lộ prompt. Quick 1 POST Suggest, 0 tạo trước và 1 sau xác nhận. API thấy 1 dispatch, không quan sát được SVG cục bộ. |
| WF-03 | Xóa AI, duyệt, đổi Style, tạo đúng Snapshot | PARTIAL | PASS | API Analyse 1 text, 0 ảnh. Mỗi Generate thêm 0 text, 1 ảnh, giữ nhãn v3 và không phục hồi AI. Chrome tạo theo v3, thiếu bước xóa trước duyệt. |
| WF-04 | Undo A → B → A và chờ ACK trước Generate | PASS | PARTIAL | Chrome chờ ACK B rồi ACK A, chỉ gửi 1 Generate A. Vitest tái hiện mất ACK. API chỉ kiểm tra PATCH 200 riêng, chưa thử lỗi mạng cùng phiên. |
| QG-01 | Quick thủ công khi tắt Planning và text | PASS | PASS | “Bóng đá” giữ nguyên với Design đã chọn. BYOK Gemini Image 0 text, 1 ảnh, 1 job, 0 Outline và Batch. Guided cùng input trả Clarify. |
| QG-02 | Cache và Suggest muộn không đổi attempt | PARTIAL | PASS | Chrome giữ prompt, thiếu cache và timeout. Vitest giữ Design khi Suggest muộn. API 3 miss gọi text 3 lần, hit và Generate/retry 0, tổng 1 ảnh. |
| QG-03 | Enhance, Undo hoặc giữ, retry và giới hạn | PASS | PASS | Chrome mỗi nhánh 1 Enhance, replay cùng key và payload. API nhận từng bản giả lập, Generate và retry tổng 0 text, 1 ảnh mỗi nhánh. Nhận 10.000, chặn 10.001 ký tự. |

[ReviewEvidence tại `971f6d6`](../../frontend/src/features/generation/planning/ReviewEvidence.test.tsx) bổ sung RM-01 và RM-06 đến bước lưu Draft. [Tái hiện WF-04](task10-studio.md) bằng cách lưu A, để server giả lập ghi B, hoàn tác về A rồi làm mất ACK B. Trước sửa, retry Generate dùng ACK A cũ trong khi server còn B. Sau sửa, Studio ghi lại A và chờ ACK mới. Quick không có Decision hay Snapshot. Các ca WF không có chung một trace gồm Decision, SVG, Snapshot và PATCH/ACK.

### Compiler

[Go compiler matrix](task10-api.md#dispatch-và-compiler) PASS 770 cấu hình × 3 độ dài = 2.310 prompt. Guided catalog kiểm tra riêng chữ đã duyệt. Text Placement được kiểm tra ở RM-03 và Batch qua restart. Các lượt biên dịch không tính vào số ca hay số ảnh.

## B. Ảnh thật RM-03

[Đối chiếu từng chuỗi, Snapshot, request đã làm sạch, ID và PNG](task10-output.md). Cùng Guided Single, `gpt-image-2`, Bento Grid, Variant mặc định, 1:1, 1024 × 1024, low. Không Style và Paper Cut đều đọc đúng **9/9 chuỗi**, đúng dấu, số và vị trí. Cả hai thêm hình cúp ngoài nguồn. Paper Cut thiếu ô chính nổi bật. Snapshot giả lập đã duyệt, chưa chạy Analysis thật nên chưa thể đánh giá bước đó hay suy ra tỷ lệ lỗi chung.

Hai trạng thái job báo tổng **100 VND** (2 × 50 VND), chưa xác minh khoản trừ thực tế. Báo cáo không chứa khóa API, cookie hay thông tin đăng nhập.
