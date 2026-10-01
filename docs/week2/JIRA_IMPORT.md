# Đưa backlog tuần 2 vào Jira

Đã chuẩn bị 20 tickets trong `tickets/` và [jira-tickets.csv](jira-tickets.csv).
Chưa tạo ticket trên Jira, chưa biết site/project key hoặc account ID của nhóm.
Mã `[W2-TV1-01]` trong Summary chỉ để tra cứu; Jira sẽ cấp issue key thật.

## Cấu trúc và cách nhập

CSV UTF-8, mỗi hàng một Task; Description chứa toàn bộ nội dung ticket, acceptance,
owner/reviewer/estimate/dependency và đường dẫn spec. Không chỉ chứa link tới file
local. Các spec nhóm bổ sung contract chung; upload/chia sẻ bốn file spec cùng plan,
hoặc thay link bằng URL GitHub sau khi docs được push.

1. Chọn Jira project của nhóm và chức năng import CSV phù hợp quyền tài khoản.
   Jira admin có thể dùng Settings → System → External system import → CSV.
2. Mapping: `Summary → Summary`, `Issue Type → Work/Issue type`,
   `Description → Description`, `Priority → Priority`, ba cột `Labels → Labels`.
   Summary là trường bắt buộc. Chọn/mapping Task và mức ưu tiên theo project.
3. Ba labels mỗi ticket: `week2`, `tv1|tv2|tv3|tv4`, `core|conditional|stretch`.
   Baseline có ownerTV2. Không cần tạo bốn Jira project riêng; lọc board theo label.
4. Chưa map Assignee: sau import gán account thật theo owner trong Description,
   hoặc bổ sung cột Assignee bằng email/Atlassian account ID đúng trước import.
   Không nhập chuỗi TV1/TV2 vào Assignee nếu đó không phải account hợp lệ.
5. Sau import tạo Sprint Week2, chọn Core phù hợp capacity; Stretch để Backlog.
   Estimate nằm trong Description để không phụ thuộc cấu hình story points/time tracking.
6. Tra từng mã nội bộ trong Summary, tạo link `is blocked by` theo Dependency.
   CSV này **không tự tạo dependency links hoặc Epic/Parent**; làm sau khi có issue key thật.
   Có thể tạo bốn Epic theo nhóm nếu nhóm muốn; không cần để sử dụng bộ ticket này.
7. Kiểm tra đủ20 ticket, Description/tiếng Việt/labels/owner và thử một ticket trước
   khi bulk assign. Không import lại nguyên CSV nếu đã tạo thành công vì có thể trùng.

Việc import thực tế phụ thuộc quyền/cấu hình Jira. Nội dung này đã đối chiếu
[hướng dẫn CSV của Atlassian](https://support.atlassian.com/jira-cloud-administration/docs/import-data-from-a-csv-file/)
và [mapping field](https://support.atlassian.com/jira-software-cloud/docs/mapping-csv-data-to-jira-fields/)
ngày21/09/2026. Các cột Labels lặp được dùng cho nhiều label; chưa xác minh import
trong Jira của nhóm vì chưa có site/project và quyền truy cập.

## Template dùng cho ticket mới

Summary: kết quả người dùng nhận được. Description gồm:

- Owner và reviewer; mục tiêu; phạm vi và phần ngoài phạm vi.
- Spec/API/schema, request-response thành công/lỗi, file dự kiến.
- Dependency bằng issue key thật; branch từ main sau dependency.
- Acceptance dạng có thể test; evidence test/PR và hạn chế.
- Ước lượng, nhóm Core/Conditional/Stretch và trạng thái blocker.

Không chuyển Done chỉ vì code tồn tại hoặc unit test pass; cần đúng acceptance,
tích hợp theo scope và review. Task editor-save của TV2 vẫn giữ chưa merge theo
yêu cầu người dùng cho đến khi có chỉ dẫn mới.
