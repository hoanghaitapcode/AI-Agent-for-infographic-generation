# TV2 — Persistence và chỉnh sửa tiêu đề

Owner TV2; review FE/planner bởi TV1, transaction bởi TV4. [Spec chung](SHARED_SPEC.md).
Hướng dẫn triển khai theo source và branch mới: [Implementation guide](TV2_IMPLEMENTATION_GUIDE.md).
Không viết lại schema/CRUD/save/version read đã có trên main local.

| Ticket | Ước lượng | Dependency chính |
|---|---|---|
| [W2-TEAM-01](tickets/W2-TEAM-01.md) Chia sẻ baseline | 1h | Giữ FE cuối ngoài main |
| [W2-TV2-01](tickets/W2-TV2-01.md) Hoàn tất test FE đang làm | 2h | Chờ quyền merge của người dùng |
| [W2-TV2-02](tickets/W2-TV2-02.md) Nối auth/canvas thật | 3h | TV1-01/02 và FE save được merge |
| [W2-TV2-03](tickets/W2-TV2-03.md) Scoped replace_text | 4h | Baseline; BE test độc lập được |
| [W2-TV2-04](tickets/W2-TV2-04.md) Planner/preview/apply | 4h | TV1 provider và operation commit |

## Persistence hiện có và cổng nghiệm thu

Store/hook giữ draft, savedRevision, dirty, phase và conflict revision. Không
refetch trên focus; readOnly trong load/save; chỉ accept revision mới sau response
đúng documentId và revision+1. 409 giữ draft, không tự retry. API client nhận shared
fetch từ TV1. Canvas không được có bản draft thứ hai tự đồng bộ qua effect.

Ghi chú cập nhật 2026-10-03: FE save đã có trên main và browser DB test đã pass.
Các mô tả “giữ FE ngoài main” ở kế hoạch ban đầu là trạng thái lịch sử. Thay đổi
Week 2 mới nằm trên branch riêng, chờ review; TV2-02/04 dùng placeholder tại
dependency chưa bàn giao. Xem [báo cáo bàn giao](reports/TV2_DELIVERY.md) và báo cáo
từng ticket để phân biệt phần đã kiểm chứng với auth/canvas/provider thật còn chờ.

## EditOperation v1 đề xuất

```json
{
  "baseRevision": 3,
  "targetId": "title-01",
  "operations": [{"type":"replace_text","targetId":"title-01","text":"Tiêu đề mới"}]
}
```

POST `/api/v1/projects/{id}/edit-operations`. Tuần 2 chỉ đúng một operation,
target phải là text và trùng scope targetId; không hỗ trợ đường dẫn JSON tùy ý.
Server kiểm tra các trường cho phép, độ dài, owner, locks và baseRevision.
Response thành công là DocumentSpec mới giống PUT save; lỗi giữ envelope chung.
Mọi field ngoài target text (trừ metadata revision/timestamp) giữ nguyên.

Có thể refactor internal commit helper để dùng chung Save/operations/restore;
không mở transaction riêng cho snapshot. Nếu candidate được dựng từ read trước,
Save phải kiểm tra lại expected revision trong transaction để tránh race.

## Proposal và diff

POST `/projects/{id}/edit-proposals` nhận `{baseRevision,targetId,instruction}`.
Backend đọc snapshot đúng revision và gọi text provider của TV1; trả đề xuất
`{baseRevision,targetId,operations,diff}`. Diff tối thiểu gồm targetId, field=text,
before, after; server dựng diff từ operation đã validate, không tin diff của LLM.
Proposal không ghi DB/document. UI cho Preview/Cancel/Apply; Apply gửi operation
và expected revision tới endpoint commit, nơi kiểm tra lại toàn bộ.

Lệnh mơ hồ trả kết quả cần làm rõ hoặc 422 với code có trong contract; không tự
chọn một target khác. Lệnh đổi bố cục/ảnh/chart ngoài scope tuần2 phải được từ chối.
Giới hạn text giữ theo JSON Schema (5000 ký tự); input instruction chốt tối đa
2000 ký tự cho sprint. Không hỗ trợ multi-target hoặc auto reflow trong ticket này.

## Case bắt buộc

Title đúng/target sai/kind sai; locks content; không đổi các element khác; stale
proposal; hai tab; tampered operation; provider trả JSON sai; Cancel không có
revision; lỗi snapshot rollback; timeout không mất draft; auth hết hạn không mất
nội dung. UI báo rõ phần mock nếu provider thật chưa được tích hợp.
