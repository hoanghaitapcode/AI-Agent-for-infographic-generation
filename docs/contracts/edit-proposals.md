# Edit proposals v1

POST `/api/v1/projects/{id}/edit-proposals` dưới identity middleware chung.

```json
{"baseRevision":3,"targetId":"title-01","instruction":"Đổi tiêu đề thành: Nội dung mới"}
```

Request có đúng ba trường; instruction không rỗng, không NUL, tối đa 2000 Unicode
code points. Owner/revision/target/kind/locks được kiểm tra trước provider. Chỉ hỗ
trợ một text element đã chọn. UI Week 2 yêu cầu lưu draft trước khi tạo proposal.

```json
{
  "baseRevision":3,
  "targetId":"title-01",
  "operations":[{"type":"replace_text","targetId":"title-01","text":"Nội dung mới"}],
  "diff":{"targetId":"title-01","field":"text","before":"Nội dung cũ","after":"Nội dung mới"},
  "providerSource":"mock"
}
```

Proposal không ghi DB và không giữ transaction lúc gọi provider. Trạng thái
document có thể thay đổi trong thời gian chờ: Apply dùng expected revision để
từ chối đề xuất cũ. Diff được server dựng từ current spec và operation đã validate.
Proposal không cấp quyền bỏ qua owner/revision/locks khi Apply.

Provider interface tạm tại `backend/internal/platform/textprovider/provider.go`:
Complete(ctx, Request{Instruction,TargetID,CurrentText}) trả raw JSON và Source()
trả nhãn nguồn. Handoff TV1: adapter thật phải tôn trọng ctx, dùng key phía backend,
trả đúng một operation hoặc clarification. Kết quả là dữ liệu chưa tin cậy; server
reject field lạ, JSON dư, nhiều operation, target khác, loại operation khác, text
quá dài/NUL. Output tối đa 64 KiB; timeout 5 giây dưới router timeout 10 giây.

Provider mock chỉ nhận câu bắt đầu `Đổi tiêu đề thành:` và dùng phần sau làm text.
Câu khác trả clarification_required. Nó không tóm tắt, suy luận hay sinh nội dung
bằng LLM. Production mặc định không có provider: 503. Muốn bật mock backend đặt
`INFOCRAFT_TEXT_PROVIDER=mock`; không bỏ qua auth. Browser demo dùng mock riêng và
luôn có nhãn; không cần API key hoặc kết nối backend.

| Lỗi | HTTP/code |
|---|---|
| JSON/type/field lạ | 400 invalid_json |
| No identity / owner khác | 401 unauthenticated / 404 not_found |
| Revision cũ | 409 revision_conflict + currentRevision |
| Input instruction sai | 422 invalid_instruction |
| Target/kind/lock sai | 422 invalid_document |
| Lệnh mơ hồ hoặc ngoài scope | 422 clarification_required |
| Chưa có provider | 503 provider_unavailable |
| Provider lỗi / output sai | 502 provider_failed / invalid_provider_output |
| Provider timeout | 504 provider_timeout |

FE kiểm tra proposal target/revision/diff khớp trước preview. Cancel/preview không
đổi draft. Apply gửi riêng EditRequest tới edit-operations và commit qua persistence
store. Chỉ accept response đúng documentId và revision+1. Khi dirty, đổi selection,
reload, hoặc revision thay đổi: đề xuất cũ không được Apply. 409 giữ proposal/draft
để đối chiếu; không tự đổi baseRevision hoặc retry.

Token, prompt provider nội bộ và lỗi credential không được đưa vào response.
Các test injection chứng minh output ngoài scope bị từ chối, không chứng minh
chất lượng hiểu câu lệnh của LLM thật; đánh giá đó chờ TV1 provider.
