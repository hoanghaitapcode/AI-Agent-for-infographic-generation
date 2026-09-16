# Cách làm việc chung cho nhóm 4 người

## Ngày đầu

1. Cả nhóm đọc README, chạy được FE/BE và nhìn thấy kết nối API thành công.
2. Mỗi người đọc `src/lib/api/health.ts` và Go router để hiểu luồng request.
3. Chốt tên thành viên tương ứng TV1–TV4 và quyền truy cập repository.
4. Cùng thống nhất schema tài liệu và hợp đồng của tính năng đầu tiên. Chưa tạo database khi schema chưa được duyệt.
5. Tạo ticket nhỏ có kết quả nhìn thấy được, người phụ trách và người review.

## Phân công theo tính năng

TV1: tạo dự án và bản nháp; TV2: editor/chỉnh sửa; TV3: minh họa; TV4: dữ liệu/phiên bản/export. Mỗi ticket đi qua FE và BE khi cần. Không cố định một người chỉ viết UI hoặc chỉ xử lý AI.

Phần nền dùng chung: router/middleware, API client, schema và layout. Đổi các phần này phải thông báo người dùng chúng. Một người điều phối thay đổi, một người review, các thành viên khác vẫn được đóng góp.

## Nhánh và PR

Sau khi repository chung có commit đầu và remote:

```sh
git switch main
git pull --ff-only
git switch -c feat/tv1-generation-form
```

Tên nhánh theo `feat/tvN-ten-tinh-nang`, `fix/...`, `docs/...`. Mỗi PR tập trung vào một thay đổi có thể kiểm tra; tránh gom nhiều tính năng chưa tích hợp.

PR ghi: mục đích; phần FE/BE bị ảnh hưởng; cách chạy thử; kiểm tra đã chạy; hạn chế còn lại; ảnh UI nếu có. Chỉ ghi đã chạy khi thực sự chạy. Không thêm secret hoặc file build vào Git.

Kiểm tra trước PR: trong `frontend` chạy `npm run lint`, `npm run typecheck`, `npm run build`; trong `backend` chạy `go test ./...` và `go vet ./...`; mở giao diện và thử API liên quan. Nếu có dependency mới, cập nhật `frontend/package-lock.json` hoặc `backend/go.mod` và `backend/go.sum`.

## Review và ghép cặp

- Vòng đầu: TV1 ↔ TV2, TV3 ↔ TV4.
- Vòng hai: TV1 ↔ TV3, TV2 ↔ TV4.
- Vòng ba: TV1 ↔ TV4, TV2 ↔ TV3.

Trong mỗi vòng, làm thêm một ticket nhỏ ở tính năng của bạn cặp. Giữ một người chịu trách nhiệm cuối cho module, đồng thời ít nhất hai người hiểu luồng của module đó.

## Thêm một tính năng mẫu

1. Ghi request/response, cách báo lỗi và tiêu chí hoàn thành vào ticket.
2. Tạo component/hook/hàm API trong `frontend/src/features/<feature>`.
3. Viết handler/service trong `backend/internal/<module>`; đăng ký route tại router chung.
4. Chỉ thêm repository/SQL khi bước setup database được cả nhóm chốt. Nếu dùng dữ liệu tạm, phải ghi rõ không lưu bền vững.
5. Kiểm tra trạng thái thành công, đang chờ và lỗi trên UI; không để backend lỗi nhưng UI vẫn báo thành công.
6. Cập nhật README module và chạy các kiểm tra liên quan.

## Định nghĩa hoàn thành

Code được tích hợp; có kết quả FE/BE theo ticket; xử lý lỗi; kiểm tra phù hợp đã chạy; tài liệu chính xác; có một người review. Không dùng số dòng code hoặc số commit làm tiêu chí đóng góp duy nhất.

Họp ngắn đầu tuần để chọn việc, giữa tuần ghép luồng, cuối tuần demo bản chạy chung. Vướng interface quá một ngày cần báo cả nhóm. Chốt thêm database/AI/worker theo tài liệu setup sau, không tự mở rộng stack riêng cho từng người.

