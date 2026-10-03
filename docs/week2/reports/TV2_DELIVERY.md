# Bàn giao TV2 Week 2

Ngày đối chiếu: 2026-10-03. Phạm vi: bốn ticket TV2; cho phép placeholder ở
dependency chưa bàn giao theo yêu cầu người dùng. Code được chia thành bốn branch
xếp chồng. Main vẫn ở baseline `8a7c1bc`; các branch mới chưa push hoặc merge.

| Ticket | Branch | Báo cáo | Trạng thái kỹ thuật |
|---|---|---|---|
| TV2-01 | `codex/w2-tv2-01-persistence-tests` | [Report](W2-TV2-01.md) | Browser DB test và contract hoàn tất, commit `7ff422f` |
| TV2-03 | `codex/w2-tv2-03-edit-operations` | [Report](W2-TV2-03.md) | Operation nguyên tử, unit/DB regression pass, commit `8d6df11` |
| TV2-02 | `codex/w2-tv2-02-editor-integration` | [Report](W2-TV2-02.md) | Editor tích hợp qua placeholder, commit `b295219`; real auth/canvas chờ TV1 |
| TV2-04 | `codex/w2-tv2-04-edit-planner` | [Report](W2-TV2-04.md) | Planner/preview/apply pass với mock; LLM thật chờ TV1 |

Review/merge theo thứ tự bảng. Diff mỗi task so với branch trước; branch cuối
chứa toàn bộ phần triển khai để chạy demo. Reviewer TV1/TV4 chưa xác nhận;
“hoàn tất kỹ thuật” không đồng nghĩa ticket đã qua review hoặc real dependencies
đã nghiệm thu. Guide: [TV2 implementation](../TV2_IMPLEMENTATION_GUIDE.md).

## Demo trực tiếp

```powershell
cd D:\DATN\frontend
npm.cmd run dev
```

Mở `http://localhost:3000/editor-demo`. Dữ liệu mẫu lưu trong trình duyệt, backend
không cần chạy cho demo này.

1. Sửa Tiêu đề rồi Lưu: revision tăng một; reload giữ nội dung.
2. Hai tab cùng revision: tab A lưu, tab B lưu nhận conflict và giữ draft.
3. Ở tab đã lưu, nhập `Đổi tiêu đề thành: Infographic dễ hiểu` và Tạo đề xuất.
4. Preview hiển thị Trước/Sau; Hủy đề xuất không đổi title/revision.
5. Tạo lại và Xác nhận áp dụng: title/revision cập nhật, reload giữ kết quả.

Muốn thử HTTP + DB chạy Go browser integration theo report TV2-04. Muốn mở project
thật dùng `/projects/<uuid>/edit` sau khi TV1 nối auth; hiện route nhận 401 đúng
boundary. Project list/login đang là dependency, `/projects` hiển thị trang chờ.

## Đối chiếu acceptance

| Yêu cầu | Evidence hoặc phần chờ |
|---|---|
| FE save gates, save/reload, hai tab, network giữ draft | Report 01 và browser DB cuối report 04 |
| Scope/target/kind/locks/text, không thay element khác | operations_test + operations_integration_test |
| Concurrent operation chỉ một success, snapshot atomic/rollback | DB tests TV2-03 và Save regression |
| Fixture/schema/diff bàn giao | edit-operation schema, 2 fixtures, edit-operations contract |
| Một nguồn draft, saving readOnly, reload confirmation | EditorHost tests + browser DB |
| Session expired giữ draft | 401 component test; login thật chờ TV1 |
| Canvas thật + tài khoản thật | Chưa đạt; placeholder Canvas prop và authenticated fetch sẵn |
| Preview/cancel không mutate, Apply có xác nhận | panel tests + Next demo E2E + DB browser assertion |
| Apply revalidate, stale/tamper không bypass | planner + operation DB integration |
| Provider lỗi/timeout/injection/mơ hồ | planner unit/integration bằng fake/mock |
| Real provider evidence | Chưa có; textprovider interface và mock được ghi nhãn |
| Branch riêng + báo cáo mỗi task | Bốn branch/commits và bốn report ở trên |
| Reviewer / PR / merge | Chờ review/publish workflow của nhóm |

Các placeholder thay thế theo điểm nối: TV1 truyền Canvas vào EditorHost; truyền
shared authenticated fetch vào createDocumentAPI/createEditAPI; truyền real
textprovider.Provider vào NewWithTextProvider. Hành vi persistence/operation và
tests giữ làm contract cho integration tiếp theo.
