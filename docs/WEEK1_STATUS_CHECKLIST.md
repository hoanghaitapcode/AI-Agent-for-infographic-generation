# Checklist thực tế tuần 1

Đối chiếu ngày 21/09/2026. Đây là trạng thái code/Git; không thay thế review của nhóm.
Không chạy lại các integration tests trong lần lập checklist này. Kết quả pass
dưới đây được ghi nhận trong các lần chạy ngày 19/09; test browser mới nhất còn fail.

## Đã commit và merge vào main LOCAL

| Xong local | Task | Branch | Commit | Kết quả |
|---|---|---|---|---|
| [x] | Schema | feat/tv2-schema | 25264b3 | Sáu bảng, UUID, quan hệ, owner, revision và jobs |
| [x] | Migration | feat/tv2-migration | f856d0e | Goose migration và env mẫu; up trên Supabase đã thành công |
| [x] | DocumentSpec | feat/tv2-document-spec | 54ba6ea | JSON Schema v1, text/shape/image và fixture tiếng Việt |
| [x] | Database access | feat/tv2-db-access | 38ceef3 | pgx pool, startup ping, sqlc query/generated code |
| [x] | Seed | feat/tv2-seed | edd4fc5 | Seed user disabled/project/document/snapshot; chạy hai lần không nhân đôi |
| [x] | Project API | feat/tv2-project-api | 2b9813b | Create/list/get/delete, owner, phân trang, tạo doc/snapshot r1 nguyên tử |
| [x] | Document API | feat/tv2-document-api | c7e3999 | GET/PUT, schema/locks/asset, baseRevision, transaction và snapshot |
| [x] | Version API | feat/tv2-version-api | 63b3b81 | List/read snapshot, phân trang và kiểm tra owner |

Backend Go tests, go vet và sqlc vet đã pass. Integration tests Supabase đã pass
cho CRUD, owner isolation, cascade với job/asset, snapshot r1, hai PUT cùng revision
(một 200/một 409), snapshot bất biến, rollback khi snapshot INSERT lỗi và asset
thuộc project khác. Test identity chỉ có trong test; chưa nghiệm thu auth thật.

## Task cuối: FE lưu tài liệu — giữ chưa merge

- [x] Có code trên working tree của `feat/tv2-editor-save`: types, API client,
  persistence store/hook, nút lưu, trạng thái revision, xác nhận bỏ draft khi reload.
- [x] 21 tests FE đã pass; typecheck, lint, production build đã pass trước lần
  bổ sung/chỉnh sửa browser harness cuối cùng. Không xem đó là kết quả kiểm tra
  toàn bộ trạng thái working tree hiện tại.
- [x] Có Go test server + browser harness riêng cho luồng UI → Go → Supabase.
- [ ] Browser E2E pass: lần gần nhất được ghi nhận fail ở locator nhãn textarea;
  đã sửa label/for nhưng lần chạy lại bị ngắt, chưa có bằng chứng pass.
- [ ] Rà soát cuối, hoàn thiện docs bàn giao, commit và review task FE.
- [ ] Merge task FE: **đang giữ theo yêu cầu người dùng, không tự merge**.
- [ ] Nối canvas và auth thật của TV1. Người dùng xác nhận hai phần này chưa có.

Các file FE và browser test hiện chưa commit; không bị mất khi chưa push.
`.gitignore` là thay đổi local được giữ ngoài các commit task. `.env`, `.tools/`,
thư mục task và output kiểm thử không nằm trong 8 commit kể trên.

## Trạng thái GitHub được kiểm tra trực tiếp

`git ls-remote --heads origin` ngày 21/09/2026 trả:

| Remote branch | Commit |
|---|---|
| main | 068d85e2d81812c53cbeef1fcef9365487820800 |
| DB/schema | ab3490093bc09d9a26c0ab979c50f390747ac60f |
| feat/Adapter-AssetService | 401f0557868f8eceeb859cd37a219d5bd5bfa59e |

**Chưa push 8 commit task TV2.** `main` local ở `63b3b81`, trước remote main 8
commit. Các branch `feat/tv2-*` cũng chỉ có local, chưa có upstream. Nguyên nhân:
đã chạy commit/merge local, chưa chạy git push; không phải GitHub làm mất branch.
Push main chỉ cập nhật main, không tự tạo các branch task trên GitHub. Muốn nhóm
thấy từng branch cần push từng branch tương ứng. Chưa tạo PR/review trên GitHub.

Không push hoặc merge thêm trong lần lập checklist/ticket này. Ticket
[W2-TEAM-01](week2/tickets/W2-TEAM-01.md) mô tả bước chia sẻ baseline cần làm tiếp;
task FE cuối vẫn bị giữ ngoài main.

## Phần của nhóm và việc chưa nghiệm thu

- TV1: auth ứng dụng và canvas chưa có theo xác nhận người dùng; API runtime
  truyền `authenticate=nil` và trả 401 cho route nghiệp vụ.
- TV3: remote branch có ImageAdapter/mock, FileStore, handler/service/tests và
  spec. Đọc source cho thấy metadata dùng `MemoryRepository`, ID chuỗi tự tạo,
  job status pending/done; chưa khớp UUID/PostgreSQL/queued-running-succeeded của
  schema đã làm. Branch chưa merge; chưa chạy lại test của TV3 trong lần audit.
- TV4: chưa thấy phần history/restore/export/CI trong checkout hiện tại; không
  kết luận về công việc ngoài repo. Version read API đã do TV2 bàn giao.
- [ ] Migration down/up trên database test dùng riêng; không down DB dev chung.
- [ ] Seed sau khi sửa document vẫn giữ nguyên nội dung, kiểm chứng tự động riêng.
- [ ] Ảnh thật upload/serve có quyền, gắn canvas và mở lại từ snapshot.
- [ ] Checkout sạch/CI của nhóm, tài liệu cũ thống nhất lại (còn chỗ ghi Supabase Auth).
- [ ] Demo với auth và canvas thật, review chéo của các thành viên.

Vì các mục trên, **chưa đánh dấu hoàn thành toàn bộ tuần 1**.
