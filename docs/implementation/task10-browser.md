# Task 10 · Studio trên Chrome

Bản nền `20c7cd1`, Next.js 16.3.5 dev webpack, Playwright 1.63.0, Chrome 159.0.8154.110, Windows. Trình duyệt chỉ dùng [HTTP fixture có chặn API ngoài danh sách](../../frontend/tests/fixtures.ts). Các con số bên dưới đếm HTTP do UI gửi. Không có kết nối provider thật. Không suy ra số job ở DB, lượt gọi text/image của backend, billing thật hoặc chất lượng ảnh.

Bộ test bổ sung tại `6dac383`, `ff67f94`, `689ecaf`, `fc8ebf2` và `a9ce439`. **9 PASS, 13 PARTIAL, 0 NOT RUN, 0 FAIL** trong 22 ca trình duyệt. **75/75 test Playwright** thuộc 10 tệp đã qua khi tính kết quả cuối từng test, gồm cả kiểm tra ngoài ma trận. Không có lượt đơn lẻ chạy xanh toàn bộ.

Các lần chạy đầu chưa hoàn tất. Lần đầu Next biên dịch trang trong 31,1 giây, quá hạn 30 giây của Playwright. Chạy hai worker cũng gặp timeout ở điều hướng và reload. Kết quả dưới đây dùng một worker với giới hạn 90 giây mỗi test. Hai ca Auto Save trước đây chờ thông báo bận khi PATCH nền đang chạy. [Đặc tả Auto Save](../specs/content-first-generation.md#auto-save-và-chuyển-mode) yêu cầu xử lý đúng thứ tự, giữ thay đổi và cảnh báo khi rời trang sau lỗi. Đã sửa phép thử để quan sát PATCH chờ, phản hồi, nội dung đã lưu, khả năng nhập và vị trí ô nhập. Kiểm tra cảnh báo khi chuyển thiết kế vẫn chạy riêng. Không sửa runtime.

## Đối chiếu với [ma trận](content-first-regression-matrix.md)

**PASS** áp dụng cho hành vi trình duyệt trong ma trận. **PARTIAL** ghi rõ phần đã kiểm tra và phần thiếu. **NOT RUN** là chưa có bằng chứng liên quan trực tiếp. Không cộng các cấu hình lặp vào 22 ca.

| Ca | Cần thấy | Quan sát tại Studio và bằng chứng | Trạng thái |
|---|---|---|---|
| RM-01 | Auto và Source-only cho Real Madrid | [E] hai tab cùng “Câu lạc bộ Real Madrid”, sourceOnly lần lượt false và true. Mỗi tab 1 POST Analyse, 1 Outline, 0 ảnh. Auto có nhãn AI “Sân nhà tại Madrid” xóa được, Source-only chỉ giữ tên CLB. | PASS |
| RM-02 | Sửa, lưu, reload, duyệt 4 ý và 2 Must-Keep | [E] “Studio shares input” giữ Edited line qua reload và duyệt saved-hash phiên bản 2, chỉ có một nhãn. | PARTIAL |
| RM-03 | Cùng Snapshot, chỉ đổi Paper Cut | [E] Guided Single chỉ gửi Chalkboard. | PARTIAL |
| RM-04 | Lý do Auto, chuyển Section, lưu 2 trang | [E] “Cancel a split” gửi 2 preview và 1 lưu, p2/s2 rồi p1/s1, reload History trước Sport. Chưa xác nhận lý do và chuyển Section trong cùng lượt. | PARTIAL |
| RM-05 | Thiếu Evidence khác thiếu coverage, chặn duyệt | [E] “A missing fact” phân biệt Stadium thiếu nguồn với Opening event thiếu coverage. [D] chặn duyệt khi thiếu Sort paper. Chưa thử số ngoài bài. | PARTIAL |
| RM-06 | Gộp sân trùng, loại ý khi tạo | [E] 1 POST Source, 2 preview, 1 lưu. Báo trùng tên CLB, Santiago Bernabéu thay nhãn AI. Bản lưu có đúng hai nhãn CLB và sân kèm Evidence, loại Áo trắng. Chưa duyệt và tạo từ bản lưu này. | PARTIAL |
| FG-01 | Giữ Audience, Goal và câu sửa khi phản hồi cũ đến | [E] đổi thành Coaches, summarize, giữ Edited line sau bỏ đề xuất và reload. Thiếu phản hồi Analysis đảo thứ tự. | PARTIAL |
| FG-02 | Đổi Style giữ Snapshot, tab khác sửa Title | [E] bỏ kết quả Suggest của lần duyệt cũ. Chưa đổi Title từ tab thứ hai. | PARTIAL |
| FG-03 | Ba gợi ý có lý do, lọc thiếu, giữ chọn tay khi lỗi | [E] “Guided designs” hiện 3 lý do. Lượt khác nhận timeout, rỗng, sai ID, một mục hợp lệ. Giữ bento-grid/kawaii, chỉ có 4 POST Suggest trong lượt này, 0 tạo ảnh. | PASS |
| FG-04 | Tạo Quick khi có Draft, Planning bật/tắt | [E] chuyển mode giữ Draft. [W] tạo khi Planning tắt. Chưa tạo trong lúc có Draft. | PARTIAL |
| FG-05 | Single/Batch × hai payer, retry và settings lỗi | [E] Single và Batch hai trang mỗi lượt gửi đúng một POST saved-hash v3, platform mock, process/chalkboard. Single 3:2, 1k, high. Batch khóa 2:3, 1k, low. UI nhận 202 hiện đúng tên trang và settings. Single riêng hiện lỗi 422 vượt ngân sách chữ. [B] Batch cũ với OpenAI cá nhân gửi lại cùng payload sau mất ACK. Thiếu ma trận payer và settings sai. | PARTIAL |
| FG-06 | Outline cũ, tiếp tục Batch, giữ input khi Analyse lỗi | [B] Outline có Direction đọc được, reload khi đang tạo rồi cập nhật đủ 2 ảnh. Thiếu lỗi Analyse. | PARTIAL |
| 82.1 | Draft không cho tạo Batch | [B] “mobile outline review” chưa duyệt, không có nút Generate 2 images và 0 POST. [D] cũng kiểm tra Draft chưa duyệt. | PASS |
| 82.2 | Batch 2 trang, reload lúc chạy, Apply riêng | [B] “an approved outline” bắt đầu từ Outline đã duyệt. 1 POST tạo, reload đang tạo, đọc đủ 2 ảnh rồi reload lại. Lưu trang đầu còn 1 nút, sau trang hai có 2 trạng thái Saved. Fixture không chứng minh job ID hay Document. | PASS |
| 82.3 | Giữ Page ID khi Apply | [B] cùng lượt 82.2, hai POST Apply theo thứ tự `_page-1`, `-page-2` trên cùng Batch. Quyền đọc thuộc API. | PASS |
| WF-01 | Proceed, Enrich, Clarify | [E] Football → “Which team?” sau 1 POST Analysis, 0 tạo ảnh. Chưa đủ ba Decision, chưa đến Snapshot hay SVG ở bước Clarify. | PARTIAL |
| WF-02 | Đổi mode, xem SVG, chọn tay và chỉ tạo khi bấm nút | [E] giữ nội dung qua đổi mode. [P] và [E] kiểm tra 72 tổ hợp, xem dưới. [W] Quick Suggest 1 POST, 0 tạo trước xác nhận, 1 sau, đúng timeline/origami. | PASS |
| WF-03 | Bỏ ý AI, duyệt, đổi Style, tạo theo Snapshot | [E] Single từ Snapshot saved-hash v3 có 1 POST tạo, chưa thử chuỗi xóa ý AI trước khi duyệt. Không có trace so chữ. | PARTIAL |
| WF-04 | A → B → A khi PATCH chậm, lỗi và thử lại | [A] PATCH Gardens → Undo và bấm Generate khi đang chờ → ACK 200 → PATCH Garden → ACK 200 → 1 Generate Garden. Hai màn hình 390 và 1440 px giữ vị trí prompt trong lúc chờ. Lượt lỗi 503 giữ nội dung chưa lưu khi chọn Stay here. Lượt khác ngắt mạng ở lần lưu đầu, Generate thử lưu lại Garden thành công rồi mới gửi 1 yêu cầu ảnh. Quick không cần Decision/Snapshot. | PASS |
| QG-01 | Quick thủ công không Planning, không cần text | [W] “Style gallery” với Planning tắt, mock không cung cấp Gemini text. Sau reload giữ chalkboard, trước Generate 0 ảnh, sau đó đúng 1 POST API gửi “Bóng đá” và styleId chalkboard, 0 POST text/Draft/Batch. | PASS |
| QG-02 | Suggest lạnh, cache, timeout, không sửa attempt | [W] “design suggestions stay editable” tiếng Việt 390 px và Anh 1440 px. Mỗi lượt 1 Suggest, 1 Generate giữ nguyên prompt tái chế giấy, không analysisId. Chưa có cache, timeout và response muộn trên Quick. | PARTIAL |
| QG-03 | Enhance, Undo hoặc giữ, retry cùng key, giới hạn | [G] “an uncertain request” mỗi nhánh gửi đúng 1 Enhance, 1 Generate nhận 503, reload rồi 1 Generate cùng payload và key, 0 POST text thêm. Undo dùng “An illustrated garden”, giữ dùng “A vibrant illustrated garden with soft light”. “refinement is explicit” chặn 10.001 ký tự, gửi nguyên 10.000. | PASS |

## Chi tiết WF-02

[Hàm kiểm tra SVG](../../frontend/tests/generation/sample-grid.ts) giải mã 9 ảnh cục bộ có nguồn khác nhau tại mỗi tỉ lệ 1:1, 4:5, 9:16 và 16:9, kiểm tra kích thước hiển thị, tỉ lệ tự nhiên và không tràn ngang. Quick ở 390 và 1440 px, Guided ở 1280 px. Tổng 108 lượt kiểm tra cho 72 tổ hợp mode × mẫu × tỉ lệ. Không chấm chất lượng mỹ thuật.

- Quick [P] không có ghi HTTP khi so mẫu, SVG không chứa “Football clubs”. Chọn Process giữ prompt và tỉ lệ preview 16:9.
- Guided [E] dùng nội dung đã duyệt, chỉ có 1 POST Suggest, không gọi Analysis hay Generate. SVG không chứa “Kick-off”. Chọn Hub & Spoke giữ nhãn và tỉ lệ preview 9:16.
- Đổi mode, Suggest và Generate được thử trong các lượt riêng. Không có trace duy nhất đi qua toàn bộ ba lượt, không đo thứ tự ACK ở ca SVG. WF-01, WF-03 và WF-04 không thao tác lưới SVG.

## Chạy lại

Từ `frontend`, chạy `node node_modules/next/dist/bin/next dev --webpack -H 127.0.0.1 -p 3290` với `API_INTERNAL_URL=http://127.0.0.1:1`. Trong PowerShell khác, đặt `$env:GENERATION_BASE_URL='http://127.0.0.1:3290'` rồi chạy `node node_modules/@playwright/test/cli.js test -c tests/generation/playwright.config.mts --timeout=90000 --trace off`. Ba bộ lọc dưới đây chia các test thành nhóm không trùng nhau. Khi chạy lại trên bản cuối, nhóm đầu có thêm 2 ca Guided và 2 ca Real Madrid và nhóm cuối thêm 2 ca Auto Save.

| Lượt tuần tự | Qua | Lỗi và xử lý |
|---|---:|---|
| Trọng tâm | 18/18 | Không lỗi. |
| Planning và Quick | 13/13 | Không lỗi. |
| Phần còn lại | 34/38 | [A] hai màn hình Auto Save như trên. [W] bố cục tiếng Việt nền tối gặp trang báo lỗi khi mở lại Studio. [Text layers](../../frontend/tests/generation/text-layers.spec.ts) 390 px nền sáng chờ URL mode=layers quá 5 giây. |
| Mở rộng và chạy lại | 6/9 | Hai ca Auto Save và bố cục tiếng Việt đã qua. Ba lỗi gồm Undo chỉ hoàn tác một ký tự, chuyển thiết kế chậm quá 5 giây và test cố chọn tỉ lệ Batch đã khóa. |
| Chạy lại [A] và Text layers | 3/3 | Dùng Garden → Gardens để một lần Ctrl+Z hoàn tác đúng một ký tự. Chuyển thiết kế và URL mode=layers qua khi chạy lại nguyên phép thử. |
| Chạy lại [E] | 3/3 | Kiểm tra hai lựa chọn tỉ lệ và chất lượng bị khóa theo đặc tả Batch, Single vẫn chỉnh được. Hai ca 202 và ca 422 đều qua. |
| Bổ sung RM-01 và RM-06 | 2/2 | Hai lần thiết lập fixture đầu gặp lỗi bắt nhầm URL trang và prompt mặc định Football. Giới hạn route ở API và dùng cùng prompt Real Madrid. Chạy riêng [E] với bộ lọc `-g "RM-01\|RM-06"`. |

Các lỗi tải trang và thời gian điều hướng chưa xác định nguyên nhân. Không xem việc chạy lại thành công là bằng chứng đã sửa lỗi sản phẩm.

```powershell
batch.spec.ts design-preview.spec.ts studio-entry.spec.ts studio-workflow.spec.ts -g "outline|batch|Quick compares|Guided|RM-01|RM-06|Style gallery|split|missing fact|design suggestions stay|failed page"
generation.spec.ts content-draft.spec.ts directions.spec.ts planning.spec.ts
artifacts.spec.ts text-layers.spec.ts studio-workflow.spec.ts --grep-invert "Style gallery|design suggestions stay"
```

[A]: ../../frontend/tests/generation/artifacts.spec.ts
[E]: ../../frontend/tests/generation/studio-entry.spec.ts
[D]: ../../frontend/tests/generation/content-draft.spec.ts
[B]: ../../frontend/tests/generation/batch.spec.ts
[P]: ../../frontend/tests/generation/design-preview.spec.ts
[W]: ../../frontend/tests/generation/studio-workflow.spec.ts
[G]: ../../frontend/tests/generation/generation.spec.ts
