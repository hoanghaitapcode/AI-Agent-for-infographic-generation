# TV1 — Auth, canvas nền và luồng tạo mới

Owner TV1; reviewer chính TV2, auth review bởi TV4. Tuân thủ [spec chung](SHARED_SPEC.md).
Auth/canvas là phần còn thiếu do người dùng xác nhận; các ticket generation phía
sau là mở rộng có điều kiện, không thay thế việc hoàn tất nền.

| Ticket | Ước lượng | Thứ tự |
|---|---|---|
| [W2-TV1-01](tickets/W2-TV1-01.md) Auth ứng dụng | 6h | Trước nghiệm thu mọi UI nghiệp vụ |
| [W2-TV1-02](tickets/W2-TV1-02.md) Canvas host/adapter | 5h | Song song auth bằng fixture |
| [W2-TV1-03](tickets/W2-TV1-03.md) Project UI | 2h | Sau auth và canvas |
| [W2-TV1-04](tickets/W2-TV1-04.md) Text provider/outline | 5h | Stretch; cung cấp interface sớm cho TV2 |
| [W2-TV1-05](tickets/W2-TV1-05.md) Approved outline → template | 3h | Stretch; sau flow lưu thật |

## Auth đề xuất

`POST /api/v1/auth/register {email,password,displayName}` tạo public.users;
`POST /auth/login {email,password}`, `GET /auth/me`, `POST /auth/logout`.
Response user chỉ có id/email/displayName; không trả password hash.
Đề xuất opaque session cookie và bảng sessions mới (user_id, token_hash,
expires_at, created_at); token ngẫu nhiên lưu phía client, chỉ hash ở DB.
TV1/TV4 chốt chính sách TTL, cookie và CSRF trong ticket trước triển khai.
Session phải hết hiệu lực sau logout hoặc khi user disabled. Không có bảng
auth.users/Supabase Auth; seed disabled không được dùng như account login.

Middleware xác thực account, gắn context qua `identity.WithUserID`, rồi truyền
vào `httpserver.New(pool, authenticate)`. Frontend cung cấp fetch dùng chung,
để TV2 inject vào `createDocumentAPI`; không tạo cách truyền owner thủ công.

## Canvas handoff

Input `spec: DocumentSpec`, `readOnly: boolean`; callbacks `onChange(nextSpec)`
và `onSelectionChange(elementId|null)`. Có load/reset từ response server và
export từ spec/revision xác định. Chọn cơ chế React props/ref cụ thể cùng TV2.
Adapter chỉ chuyển representation, không gọi API lưu độc lập. Bảo toàn ID,
frame/rotation/opacity, style, locks và thứ tự elements. Canvas scale để xem
không được làm thay đổi tọa độ document. Font tiếng Việt phải được load trước
đo text/export. Chưa thêm chart vào schema v1.

## ContentSpec/Generation đề xuất

```json
{"schemaVersion":1,"title":"Quy trình đồ án","steps":[{"id":"step-1","heading":"Chọn đề tài","body":"Xác định vấn đề cần giải quyết."}]}
```

Trên đây chỉ minh họa một step; template tuần 2 yêu cầu đúng 4 steps. Chốt giới
hạn title/heading/body theo template; nguồn/brief giữ riêng trong request/state,
không nhét field chưa có vào DocumentSpec. Nếu cần lưu nguồn phải có migration mới.

POST `/projects/{id}/outline` nhận brief, trả ContentSpec để duyệt, không ghi
document. POST `/projects/{id}/generate` nhận approved ContentSpec và baseRevision,
render template deterministic rồi gọi Save chung. Project đã có r1 rỗng thì
generation thành r2; không thêm document thứ hai hoặc ghi đè snapshot r1.

Text provider là interface backend dùng chung, có cancellation/timeout và
structured output validation. Đề xuất AI không được thực thi trước xác nhận.
Chỉ ghi hoàn tất tích hợp provider thật khi có evidence riêng; fixture phục vụ
phát triển độc lập không tính là kết quả LLM thật.
