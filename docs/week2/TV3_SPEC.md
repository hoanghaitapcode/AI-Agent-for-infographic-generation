# TV3 — Asset storage và job bền vững

Owner TV3; TV4 review storage/worker, TV2 review document integration.
[Spec chung](SHARED_SPEC.md) có ưu tiên hơn các ví dụ chưa đồng bộ của branch cũ.

## Code đã có để tiếp tục

Remote `feat/Adapter-AssetService` tại `401f055` có ImageAdapter, mock, FileStore,
handler, service và tests. Audit source ngày21/09 cho thấy MemoryRepository giữ
metadata, ID chuỗi asset-/job-, status pending/done. Chưa đánh dấu DB persistence,
auth hoặc restart recovery xong; chưa chạy lại bộ test branch này trong audit.
Tái sử dụng code đó, không tạo adapter/mock thứ hai.

| Ticket | Giờ | Nội dung |
|---|---|---|
| [W2-TV3-01](tickets/W2-TV3-01.md) | 2 | Reconcile router/DTO/schema với main |
| [W2-TV3-02](tickets/W2-TV3-02.md) | 4 | Metadata DB, upload/serve có quyền |
| [W2-TV3-03](tickets/W2-TV3-03.md) | 5 | Durable job, worker, idempotency |
| [W2-TV3-04](tickets/W2-TV3-04.md) | 3 | UI upload/poll/apply image |
| [W2-TV3-05](tickets/W2-TV3-05.md) | 3 | Stretch: spike provider thật |

## Contract thống nhất đề xuất

- POST `/api/v1/assets/upload`: multipart file + **projectId bắt buộc**; UUID từ DB,
  PNG/JPEG tối đa10MiB. Nếu giữ tên project_id từ branch cũ phải chốt một tên duy
  nhất và cập nhật FE/spec/tests cùng PR; không để hai nhóm đoán cách gọi.
- GET `/api/v1/assets/{id}`: xác thực owner trước trả bytes. MIME theo file đã
  kiểm chứng; không public hóa thư mục FileStore để bỏ qua kiểm tra quyền.
- POST `/api/v1/projects/{id}/images/generate` nhận ví dụ dưới; trả202 jobId/status.
- GET `/api/v1/jobs/{id}` chỉ đọc trạng thái, không làm worker chạy trong request.

```json
{"targetId":"illustration-01","baseRevision":3,"prompt":"Minh họa quy trình nghiên cứu","idempotencyKey":"client-request-uuid"}
```

DB statuses: queued/running/succeeded/failed/cancelled. Có thể map trạng thái
provider riêng trong adapter. Job gắn project/document/target/baseRevision;
succeeded cần resultAssetId hợp lệ. Cùng key+payload trả cùng job; cùng key khác
payload trả409 idempotency_conflict. So sánh payload canonical, không chỉ string JSON.

## Storage/worker

Supabase chỉ giữ metadata PostgreSQL. FileStore đặt ở thư mục cấu hình bền vững,
ngoài mã nguồn; cấu trúc project/asset UUID tránh unique(storage_bucket,storage_path)
xung đột khi hai project dùng cùng bytes. Dedup nội dung chỉ làm khi không phá
quyền sở hữu và FK hiện tại. Bytes bất biến; chưa xóa asset lẻ/GC trong sprint.

Worker claim có durability/lease/recovery; chọn River theo stack hoặc ghi quyết
định thay thế trước code. Migration queue/lease mới không sửa 00001_init.sql.
Chính sách retry phân biệt submit chưa rõ kết quả với poll/download; không tự
gửi lại job có phí chỉ vì mất response. Mock dùng để chứng minh state machine;
contract provider thật phải được xác minh ở TV3-05, không suy ra từ mock.

UI giữ result như phương án chờ, chỉ Apply khi target còn tồn tại, thuộc image,
locks cho phép và current revision còn phù hợp. Thay assetId qua state/save TV2,
không worker ghi JSONB trực tiếp. 409 giữ result để người dùng xử lý.

## Bằng chứng cần bàn giao

Upload/download bằng hai tài khoản; invalid file/oversize; restart API và worker;
hai submit cùng key; storage fail; stale job; old snapshot giữ ảnh cũ. UI trạng
thái cần nối API thật, nhưng ghi rõ nếu image provider vẫn là mock.
