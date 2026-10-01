# TV4 — CI, lịch sử, restore và xuất PNG

Owner TV4; transaction review bởi TV2, export bởi TV1, CI/storage bởi TV3.
[Spec chung](SHARED_SPEC.md) áp dụng cho cả snapshot và bytes ảnh.

| Ticket | Giờ | Trình tự |
|---|---|---|
| [W2-TV4-01](tickets/W2-TV4-01.md) CI/migration/seed | 3 | Bắt đầu với baseline |
| [W2-TV4-02](tickets/W2-TV4-02.md) History UI | 2 | Dùng Version read API đã có |
| [W2-TV4-03](tickets/W2-TV4-03.md) Restore | 4 | History + save flow |
| [W2-TV4-04](tickets/W2-TV4-04.md) PNG | 3 | Conditional; chờ canvas/asset |
| [W2-TV4-05](tickets/W2-TV4-05.md) Nghiệm thu chéo | 2 | Cuối sprint |

## Read history

Tái sử dụng GET `/projects/{id}/versions?limit=20&offset=0` và
GET `/projects/{id}/versions/{revision}`. List chỉ metadata; preview snapshot là
read-only riêng, không thay draft của editor. Cache key phải có project và phạm
vi phiên/account; xóa cache khi logout. Không viết version writer thứ hai.

## Restore đề xuất

POST `/api/v1/projects/{id}/restore`:

```json
{"sourceRevision":2,"baseRevision":5}
```

Source phải thuộc đúng project/owner. Lấy nội dung snapshot r2, giữ documentId
của row hiện tại, đặt candidate.revision=baseRevision=5 rồi đi qua Save chung;
response là DocumentSpec r6. Không gán document.revision trở lại2; không sửa r2.
Nếu source r2 cũng là current r2, vẫn tạo r3 khi người dùng xác nhận restore,
hoặc UI có thể disable thao tác thừa; chốt rõ behavior trước nghiệm thu.

Locks của bản hiện tại được kiểm tra trước restore. Nếu nội dung cũ trái locks,
trả422; người dùng phải mở khóa và save riêng, load lại revision rồi xác nhận
restore mới. Không tự bỏ lock hiện tại vì snapshot cũ chưa có lock. Assets phải
tồn tại/thuộc cùng project. Source missing404, non-owner404, stalebase409.
Sau commit thành công mới thay state editor; request lỗi vẫn giữ draft cũ.

## PNG đề xuất

Xuất từ một saved spec/revision xác định qua canvas adapter TV1. Draft dirty
phải save trước hoặc hủy export; không tự bỏ thay đổi. Chờ font và ảnh authorized
tải đủ, tắt selection decoration, xuất1080×1440. Filename gắn revision.
Export là thao tác đọc, không phát sinh revision. Có ảnh không tải được thì
báo lỗi thay vì xuất PNG thiếu layer. Không cần server export endpoint nếu dùng
client canvas; nếu bổ sung endpoint, vẫn kiểm tra owner và dùng spec cùng revision.
PDF, chart/data editor và AI chart suggestion ngoài sprint này.

## CI và acceptance

CI dùng phiên bản toolchain của repo; Node hiện tại cần tương thích các dev
dependencies đã pin. DB integration dùng project/database test riêng; tạo role
anon/authenticated ở DB disposable nếu migration Supabase cần, không sửa migration
production chỉ để test qua. Tuyệt đối không down DB dev chung.

Chạy seed hai lần; sửa một document rồi seed lại phải giữ nguyên dữ liệu. Chạy
migration up/down/up trên DB test và codegen drift check. Ghi các step skip do
thiếu secret, không xem đó là đã test DB. Rà tài liệu cũ còn Supabase Auth/Storage
và đưa về quyết định hiện hành public.users + DB-only.

Nghiệm thu cuối tuần dùng auth/canvas thật; test harness của TV2 giúp kiểm chứng
persistence nhưng không thay thế bước này. Evidence cần commit/PR, lệnh chạy,
trạng thái từng case; ticket bị dời vẫn mở và có lý do rõ.
