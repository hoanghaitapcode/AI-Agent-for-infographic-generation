# Task 10 · Studio với Vitest

Chạy trong `frontend` trên Windows với Node 24.18.0, npm 11.16.0, Vitest 5.0.1 và jsdom. Bản gốc `20c7cd1` qua 488/488 lượt trong 65 tệp với `npm test -- --maxWorkers=2`. Bản sửa `0822ec0` bổ sung một lượt WF-04.

Sau sửa, `npm test -- --maxWorkers=2 --testTimeout=30000 --reporter=verbose` qua **489/489 lượt trong 65 tệp**. Một lần chạy trước đó với 3 worker có 3 timeout ở 5 giây và 2 lỗi tiếp theo trong GenerationPage.lifecycle. Cả 5 đều qua khi chạy lại. Không sửa cấu hình timeout của dự án.

ESLint qua trên hai tệp sửa trong `0822ec0`. `tsc --noEmit` qua trong worktree. `npm run typecheck` qua trên bản sao tạm có mã frontend, test và fixture tài liệu, dùng cùng node_modules để tránh ghi đè kiểu Next.js khi Playwright đang chạy.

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
| FG-01 | GuidedPanel · `keeps the manual text and audience when a new suggestion is discarded`, `ignores a proposal if the prompt changes while its analysis is in flight` | Bỏ đề xuất giữ chữ và Audience. Đổi prompt khi đang phân tích khiến phản hồi cũ bị bỏ qua. Hai fixture riêng. |
| FG-05 | GenerationBatchPanel · `replays an unconfirmed page retry with the original control payload`, `keeps a newer batch result if a retry finishes with an older snapshot` | Gửi lại đúng dữ liệu điều khiển trang. Snapshot cũ trả muộn không thay thế Batch mới. |

Các lượt Vitest không chứng minh dữ liệu PostgreSQL, phí, số lần gửi tới nhà cung cấp, hay chất lượng chữ trên ảnh thật.
