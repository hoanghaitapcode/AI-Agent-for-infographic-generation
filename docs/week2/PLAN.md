# Tuần 2 — backlog và spec cho nhóm

Lập ngày 21/09/2026. Mã W2-* là mã nội bộ của kế hoạch, chưa phải issue key Jira.
Đây là ticket/spec được đề xuất; chưa tạo issue trực tiếp trên Jira. Không gán
ngày bắt đầu hoặc tài khoản Jira khi chưa có thông tin.

## Kết quả mục tiêu

Đăng nhập → mở project → render DocumentSpec → sửa tiêu đề và preview → áp dụng
qua transaction chung → xem revision → restore và xuất PNG. TV3 hoàn thiện
upload/serve ảnh và job bền vững. Tạo dàn ý bằng LLM là nhánh mở rộng sau khi
auth/canvas hoạt động; provider ảnh thật chỉ làm khi có key/ngân sách đã được chốt.

## Cơ sở và điều chỉnh so với kế hoạch cũ

- [Checklist tuần 1](../WEEK1_STATUS_CHECKLIST.md) là baseline thực tế.
- [Phân công nhóm](../phan_cong_cong_viec_4_nguoi.md), mục tuần 2, xác định hướng
  tạo mới/chỉnh sửa/minh họa/phiên bản-export cho TV1/2/3/4.
- Supabase **chỉ là PostgreSQL**; auth của Go dùng public.users, do TV1 làm.
  Dùng kho file riêng của TV3; không đưa Supabase Auth/Storage trở lại kế hoạch.
- Giữ Go chi + pgx/sqlc, Next/React; không đổi sang Gin/Docker theo ví dụ tài liệu cũ.
- Các API Project/Document/Version đã có: tái sử dụng, không giao viết lại CRUD.
- TV1 làm canvas nền còn thiếu của tuần 1; TV2 nối persistence và tiếp quản phần
  chỉnh sửa. Handoff bằng một canvas host/adapter, không hai editor song song.
- Branch TV3 đã có code ở remote; ticket là đồng bộ/persist/nối UI, không làm lại mock.

## Nhóm ticket và ngân sách dự kiến

| Nhóm | Spec | Ticket | Giờ phát triển dự kiến |
|---|---|---|---|
| Baseline | [Quy tắc chung](SHARED_SPEC.md) | W2-TEAM-01 | TV2: 1h |
| TV1 | [Auth, canvas và tạo mới](TV1_SPEC.md) | W2-TV1-01…05 | 13h nền + 8h mở rộng |
| TV2 | [Lưu và chỉnh sửa](TV2_SPEC.md) | W2-TV2-01…04 | 13h, cộng 1h baseline |
| TV3 | [Asset và jobs](TV3_SPEC.md) | W2-TV3-01…05 | 14h lõi + 3h provider thật tùy chọn |
| TV4 | [CI, history, restore và PNG](TV4_SPEC.md) | W2-TV4-01…05 | 14h |

Ước lượng chưa gồm khoảng 2h/người cho review và lỗi tích hợp. Với ngân sách
12–15h/người, không cam kết tất cả ticket trong tuần: TV1-04/05 và TV3-05 là
Stretch, TV2-04/TV4-04 chỉ bắt đầu khi dependency đã xong. Không cắt test owner,
revision hoặc rollback để ép đủ thời gian. Nếu auth/canvas trễ, cập nhật Sprint
Backlog và dời phần phụ thuộc; vẫn phát triển service/test độc lập trên fixture.

## Thứ tự triển khai

1. Chia sẻ baseline 8 commit đã hoàn tất; giữ task FE chưa merge. Chốt contract
   chung và reconcile router của branch TV3 với signature mới.
2. TV1 auth/canvas; TV2 hoàn tất test FE nhưng chờ người dùng cho merge; TV3 asset
   DB/ownership; TV4 CI và history read có thể bắt đầu song song.
3. Khi auth/canvas sẵn: TV2 nối save rồi edit operations; TV3 nối UI/jobs;
   TV4 nối history/restore. TV1 thực hiện LLM/generation nếu còn năng lực.
4. Chạy checklist chéo; chỉ đánh dấu Done khi đủ acceptance và reviewer xác nhận.

Mỗi ticket có owner, reviewer, dependency, phạm vi, file dự kiến và acceptance.
`Ready` nghĩa dependency đã merge và contract chốt; `In progress` tối đa một
ticket chính/người; sau đó `Review → Done`. Ticket chưa thể tích hợp ghi rõ blocker.

## Quy trình Git

Mỗi ticket mới tạo branch từ main đã nhận các dependency; tên branch có trong
ticket. Fetch/pull trước khi bắt đầu, không force push branch của người khác.
Chỉ stage file của ticket, chạy check phù hợp, push branch rồi mở PR. Reviewer
review trước merge; sau merge dependency, task tiếp theo lấy main mới.

Các branch TV2 tuần 1 đã merge local nên không giả lập PR chưa-merge bằng cách
reset main: chia sẻ baseline hiện có và lưu evidence review. Việc publish là
ticket riêng; lần lập kế hoạch này không tự push/merge. Task cuối chỉ merge khi
người dùng bỏ yêu cầu giữ hiện tại.

Artifact ghi chú mỗi task đặt `task/task-w2-tvN-XX/`; source chạy thật vẫn ở
frontend/backend, spec dùng chung ở docs. `task/` đang bị ignore: spec cần chia
sẻ phải ở docs/ticket hoặc Jira, không chỉ nằm trong thư mục local đó.

## Nhập Jira

[Hướng dẫn](JIRA_IMPORT.md) · [CSV ticket](jira-tickets.csv).
CSV có đủ mô tả và acceptance; label tv1/tv2/tv3/tv4 phân nhóm. Chưa có Jira
project key/account ID nên không tự gán Assignee hoặc tạo Epic giả.
