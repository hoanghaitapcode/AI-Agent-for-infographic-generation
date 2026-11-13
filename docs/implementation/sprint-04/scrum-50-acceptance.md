# S4-08 · Nghiệm thu tích hợp (SCRUM-50)

Tài liệu này mô tả bộ công cụ nghiệm thu của Sprint 4 và cách cập nhật nó. Kết quả hiện tại nằm trong [s4-08-acceptance-report.md](s4-08-acceptance-report.md).

## Trạng thái

S4-08 chưa xong. Ba ticket S4-01b, S4-05 và S4-06 chưa được triển khai và chưa có lần chạy nào với provider thật, nên phần lớn tiêu chí đang ở trạng thái `blocked` hoặc `not_run`. Phần đã làm là dữ liệu, bảng kiểm kê, test và báo cáo cho những gì chạy được hôm nay.

## Các thành phần

| Thành phần | Vị trí | Dùng để |
| --- | --- | --- |
| Bộ dữ liệu dev | `contracts/fixtures/s4-dev-corpus/corpus.json` | Ba bài viết có nhãn ý chính, dữ kiện, trích dẫn và hướng trình bày; dàn ý mẫu 1/2/5 trang; bảy mẫu output lỗi của model |
| Test trên bộ dữ liệu | `backend/internal/planning/corpus_test.go` | Kiểm tra nhãn bằng chính validator của sản phẩm, kiểm tra các mẫu lỗi bị từ chối, chấm điểm thô provider mô phỏng |
| Test tích hợp | `backend/internal/planning/acceptance_integration_test.go` | Luồng dán bài → brief → phân tích → hướng trình bày → tạo ảnh → lưu ảnh trên PostgreSQL; hợp đồng API của nguồn và brief; xóa tham chiếu phía sau khi đổi input |
| Bảng kiểm kê | `scripts/verification/s4-acceptance.json` | 45 tiêu chí và 84 ca test của chín ticket, mỗi ca gắn với các test làm bằng chứng |
| Script báo cáo | `scripts/verification/s4-acceptance.mjs` | Đọc kết quả test đã ghi và sinh báo cáo |

## Cách tính trạng thái

Trạng thái của một ca không được ghi tay. Script suy ra từ kết quả chạy:

- `pass`: ca được khai `coverage: "full"` và mọi test bằng chứng đã chạy và đạt.
- `fail`: có test bằng chứng thất bại, kể cả khi ca đang `blocked`.
- `skip`: bằng chứng bị bỏ qua trong lần chạy, ví dụ không có database.
- `blocked`: ca chưa chạy được. Bảng kiểm kê ghi lý do trong trường `blocked`.
- `not_run`: chưa có bằng chứng nào chạy, hoặc bằng chứng mới phủ một phần ca (`coverage: "partial"`). Trường `note` ghi phần còn thiếu.

Một tiêu chí lấy trạng thái yếu nhất trong các ca của nó. Test có tên trong bảng kiểm kê mà không có trong kết quả của một lane đã chạy làm script báo lỗi, để việc đổi tên hay xóa test không lặng lẽ biến thành `not_run`.

## Chạy lại

Từ thư mục gốc của repo:

```bash
node scripts/verification/database.mjs --provision --required
node scripts/verification/fast.mjs frontend
node scripts/verification/production-server.mjs node scripts/verification/browser.mjs
node scripts/verification/s4-acceptance.mjs
```

Đặt `S4_RUBRIC_REPORT=test-results/verification/s4-rubric.json` (đường dẫn tuyệt đối) trước lệnh đầu để ghi điểm rubric vào báo cáo. Trên máy không cài Chrome, đặt `CI=1` cho lệnh thứ ba để dùng Chromium của Playwright.

Báo cáo ghi commit và có nói rõ khi working tree còn thay đổi chưa commit. Hãy sinh lại báo cáo sau khi commit để nó trỏ đúng một commit.

## Khi một ticket được triển khai

1. Viết test cho các ca của ticket đó.
2. Trong `s4-acceptance.json`, bỏ trường `blocked` của ca, thêm test vào `evidence`, và đặt `coverage` là `full` hoặc `partial` kèm `note`.
3. Thêm test PostgreSQL mới vào `scripts/verification/required-db-tests.json`.
4. Chạy lại các lane và sinh lại báo cáo.

Riêng S4-05/S4-06: thay bước `approveOutline` trong test toàn luồng bằng các lệnh gọi `outline-jobs`, `outline-drafts` và `approve` thật. Khi đó S4-08-T01 mới có thể chuyển sang `pass`.

## Việc còn lại của S4-08

- Chạy T01–T03 trên luồng thật khi S4-01b, S4-05 và S4-06 có mặt.
- Live smoke (T08) trên staging khi có credential và quota: một lần phân tích, một dàn ý, một lần tạo ảnh.
- Kiểm thử thủ công: nội dung, VI/EN, light/dark, mobile/desktop, bàn phím.
- Lane tích hợp trình duyệt với backend thật, không chặn request.
- Đối chiếu ngưỡng rubric và mẫu báo cáo với kế hoạch nghiệm thu trên Confluence. Tài khoản thực hiện chưa đọc được trang đó.
- Owner của S4-01a, S4-02, S4-03 và S4-04 xác nhận phần gán bằng chứng cho ticket của mình.
