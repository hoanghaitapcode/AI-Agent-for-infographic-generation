# W2-TEAM-01 — Chia sẻ baseline tuần 1 và giữ task FE cuối chưa merge

- Loại: Task · Ưu tiên: Highest · Nhóm: core
- Owner: TV2 · Reviewer: TV1 + TV4
- Ước lượng phát triển: 1h (chưa gồm dự phòng review/tích hợp).
- Trạng thái ban đầu: To Do; phụ thuộc chưa xong thì chưa nghiệm thu.
- Dependency: Không.
- Branch dự kiến: baseline hiện có; không tạo branch code.
- Spec nhóm: [SHARED_SPEC.md](../SHARED_SPEC.md); [quy tắc chung](../SHARED_SPEC.md).
- Ghi chú local: task/task-w2-team-01/ (không thay thế source/docs được chia sẻ).

## Mục tiêu

Nhóm truy cập được 8 commit TV2 đã hoàn tất trên GitHub.

## Phạm vi và hành vi

Rà file/secret và baseline local 63b3b81 so với origin/main. Push các branch task đã hoàn tất và cập nhật main theo quy trình nhóm đã chốt; không push --all/--force. Lưu bản đồ commit và review baseline. Không đưa working tree editor-save vào main.

## File dự kiến

.git refs (qua Git), docs/WEEK1_STATUS_CHECKLIST.md

Đường dẫn mới là đề xuất; tái sử dụng module hiện có nếu trùng trách nhiệm.

## Acceptance criteria

- [ ] 8 branch task đã hoàn tất xuất hiện trên origin với đúng commit; main remote chứa đủ 8 commit đã kiểm thử.
- [ ] feat/tv2-editor-save và các thay đổi chưa commit được giữ nguyên, chưa merge.
- [ ] Không có .env, task/, .tools/, output test hoặc thay đổi .gitignore ngoài phạm vi trong commit/push.
- [ ] Ghi rõ các merge tuần 1 là local fast-forward; không trình bày như PR đã review.

## Bàn giao

Đính kèm PR/commit, request/response hoặc ảnh UI cần thiết, lệnh test và kết quả,
phần mock/real và hạn chế. Reviewer kiểm tra đủ acceptance trước Done. Không commit
secret hoặc output sinh ra. Không dùng Supabase Auth/Storage; mọi mutation document
phải giữ owner, locks, baseRevision và snapshot transaction của spec chung.
