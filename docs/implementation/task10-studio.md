# Task 10 · Studio với Vitest

**Kết quả cuối tại `fc8ebf2` · 497/497 lượt qua trong 66 tệp** với `npm test -- --maxWorkers=2 --testTimeout=30000 --reporter=verbose`. So với bản sửa WF-04, đã mở rộng một test FG-01, thêm sáu lượt cho FG-04, FG-06 và QG-02 và hai lượt ReviewEvidence cho RM-01 và RM-06. Đây là số lượt Vitest của toàn frontend, tách riêng khỏi 22 case nghiệm thu.

Chạy trong `frontend` trên Windows với Node 24.18.0, npm 11.16.0, Vitest 5.0.1 và jsdom. Bản gốc `20c7cd1` qua 488/488 lượt trong 65 tệp với `npm test -- --maxWorkers=2`. Bản sửa `0822ec0` bổ sung một lượt WF-04.

Sau sửa, `npm test -- --maxWorkers=2 --testTimeout=30000 --reporter=verbose` qua **489/489 lượt trong 65 tệp**. Một lần chạy trước đó với 3 worker có 3 timeout ở 5 giây và 2 lỗi tiếp theo trong GenerationPage.lifecycle. Cả 5 đều qua khi chạy lại. Không sửa cấu hình timeout của dự án.

Tại `fc8ebf2`, `npm run typecheck` (next typegen và tsc --noEmit) qua trực tiếp trong worktree. ESLint qua trên cả bốn tệp thay đổi trong `frontend/src`.

## WF-04 · Mất phản hồi khi hoàn tác

Trong [GenerationPage.lifecycle.test.tsx](../../frontend/src/features/generation/GenerationPage.lifecycle.test.tsx), chạy `npm test -- GenerationPage.lifecycle -t "retries an undo"`. Test **studio: retries an undo before Generate if the previous PATCH committed but lost its ACK** dùng Quick, đồng hồ giả và HTTP fixture.

1. Nhập A, chờ 2 giây để lưu. Nhập B, chờ 2 giây để fixture ghi B nhưng giữ phản hồi.
2. Đổi về A, rời ô nhập và bấm tạo. Giả lập mất phản hồi B. Ô nhập vẫn hiện A, hết bận và chưa gửi Generate.
3. Bấm tạo lần nữa. Studio phải lưu lại A và chờ ACK trước khi gửi ảnh.

| Bản | Thứ tự quan sát | Kết quả |
|---|---|---|
| Trước sửa | PATCH A → ACK A → PATCH B → mất ACK → Generate A | FAIL · Studio dùng ACK A cũ, fixture còn B. |
| Sau sửa | PATCH A → ACK A → PATCH B → mất ACK → PATCH A → ACK A → Generate A | PASS · Xóa trạng thái đã xác nhận khi ghi lỗi. Fixture và UI cùng là A. |

Trong trace này, mỗi bước trước Generate có 0 POST phân tích văn bản và 0 POST tạo ảnh. Bước cuối có 0 POST văn bản và 1 POST tạo ảnh. Quick không có Decision hay Snapshot và test không mở SVG. Fixture không đo lượt gọi provider.

## Bằng chứng bổ sung

Các tên dưới đây chỉ xác nhận từng hành vi trong [mã kiểm thử Studio](../../frontend/src/features/generation). Trạng thái toàn bộ từng case nằm trong [ma trận](content-first-regression-matrix.md).

| Case | Tệp và tên test | Kỳ vọng đã quan sát |
|---|---|---|
| WF-04 | useStudioSave · `debounces edits, follows a delayed ACK with the latest undo and deduplicates flush`, `releases the queue after a network error and retries the newest edit` | ACK chậm chỉ ghi B rồi A. Sau lỗi khi ghi B, retry lưu C nếu đã sửa thành C. |
| WF-02 | DesignPreview · `compares nine local water-cycle samples at every preview ratio without changing the design` | 9 SVG khác nhau ở mỗi tỉ lệ 1:1, 4:5, 9:16 và 16:9, đúng viewBox, không chứa prompt. 36 phép kiểm trên component dùng chung. |
| QG-03 | GenerationPage.lifecycle · `studio: generates the visible prompt after Enhance (undo=true)` và `(undo=false)` | Mỗi nhánh có 1 POST Enhance rồi 1 POST Generate. Undo gửi “Bóng đá”, giữ bản mới gửi “Bóng đá trên sân cỏ”. |
| RM-01 | [ReviewEvidence](../../frontend/src/features/generation/planning/ReviewEvidence.test.tsx) · `RM-01 removes an AI suggestion while preserving the source label and its evidence on save` | Mở Draft Enrich, xóa dòng “Sân nhà tại Madrid” có nhãn AI bổ sung. Payload lưu chỉ giữ nhãn “Câu lạc bộ Real Madrid” và Evidence nguồn. |
| RM-06 | ReviewEvidence · `RM-06 previews the AI replacement and saves only the selected stadium with evidence` | UI báo trùng “Câu lạc bộ Real Madrid”, bỏ chọn “Áo trắng”, chỉ gửi ID `stadium` để thay ý AI. Sau Áp dụng, payload lưu có đúng hai nhãn, tên CLB và Santiago Bernabéu kèm Evidence. |
| RM-01, RM-06 | PreviewChanges · `compares proposed pages, reports repeated source text and never applies a cancelled proposal` | Preview báo thay ý AI “Sân cũ”, bỏ trùng “Hà Nội”. Chọn “Sân mới” chỉ gửi ID `stadium` để xem trước. Hủy không áp dụng. |
| RM-06 | GuidedPanel · `restores deleted required and supplementary lines and shows covered note locations` | Khôi phục Madrid và Santiago Bernabéu từ nguồn, thấy tên sân trong trích dẫn và dòng chữ. |
| FG-01 | GuidedPanel · `keeps audience, goal and edited text when an older prompt's analysis returns late` | Từ “Bóng đá cho học sinh”, request ghi đúng hai override “chuyên gia” và `summarize`. Sau khi đổi prompt, phản hồi cũ không sinh Outline hay bind. Hai trường và “Hiệp hai” vẫn còn. |
| FG-04, FG-06 | GenerationPage.lifecycle · `studio: Quick preserves a legacy Guided draft (Planning=true)` và `(Planning=false)` | Outline cũ đọc được ở cả hai chế độ. Khi bật, Analyse trả 503, giữ prompt, nguồn và tiêu đề sửa tay, chưa POST ảnh. Khi tắt, không POST Analyse. Sau khi chuyển sang Quick, mỗi nhánh POST Generate một lần, không POST Approve hoặc Batch. Quay lại Guided vẫn thấy tiêu đề tương ứng. Polling Batch kiểm tra riêng. |
| QG-02 | GenerationPage.lifecycle · `studio: Quick freezes manual layout and style despite Suggest (%s)` với `late`, `timeout`, `invalid`, `reopen` | Mỗi nhánh POST Suggest một lần với “Bóng đá”. Generate giữ prompt và cặp chọn tay hub-spoke + technical-schematic, không có analysisId hoặc reason. Nhánh muộn gửi Generate trước khi trả Suggest. Nhánh timeout còn chờ ở 29.999 ms, hủy request và hết chờ ở 30.000 ms trước Generate. Sau 15 giây không có ACK ảnh, retry gửi cùng payload và key. Mở lại dùng kết quả UI, chưa suy ra cache máy chủ. |

Hai test ReviewEvidence dùng GuidedPanel với API Planning giả lập. Mỗi test gọi lưu đúng một lần và không gọi lại Analyse. Kết quả dừng ở payload lưu Draft. Chưa đối chiếu Auto với Source-only, persistence sau reload hoặc request Generate bằng hai test này.
| FG-05 | GenerationBatchPanel · `replays an unconfirmed page retry with the original control payload`, `keeps a newer batch result if a retry finishes with an older snapshot` | Gửi lại đúng dữ liệu điều khiển trang. Snapshot cũ trả muộn không thay thế Batch mới. |

Các lượt Vitest không chứng minh dữ liệu PostgreSQL, phí, số lần gửi tới nhà cung cấp, hay chất lượng chữ trên ảnh thật.
