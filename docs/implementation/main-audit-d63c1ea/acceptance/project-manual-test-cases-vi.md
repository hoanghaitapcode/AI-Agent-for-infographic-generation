# Kịch bản kiểm thử thủ công toàn bộ chức năng hiện tại

Ngày: 25/10/2026. Đối chiếu main `4fbb7c1` và nhánh tài liệu sau commit `f26663e`.

Bộ tài liệu gồm **118 ca, 13 nhóm chức năng**, trong đó có 3 luồng nghiệm thu xuyên suốt.

**Đây là kế hoạch kiểm thử, chưa phải biên bản đã chạy. Mọi ca mặc định là Chưa chạy.** Kết quả 7 bài Playwright sinh ảnh không thay thế kết quả manual của tài liệu này.

## 1. Phạm vi và màn hình

Bao phủ chức năng người dùng hiện có: trang giới thiệu/mẫu; tài khoản; dự án; artifact; sinh ảnh; chỉnh sửa/lưu tài liệu; đề xuất sửa văn bản; tải ảnh lên; lịch sử/khôi phục/xuất PNG; demo. Mỗi nhóm có luồng thành công, dữ liệu biên và lỗi liên quan. Kiểm tra API bổ sung xác nhận quyền truy cập và dữ liệu thực tế.

| Khu vực | Đường dẫn | Khả năng hiện có |
| --- | --- | --- |
| Trang giới thiệu | `/` | Điều hướng, ý tưởng ban đầu, mẫu, câu hỏi thường gặp |
| Tài khoản | `/register`, `/login`, hộp tài khoản | Xác thực, ngôn ngữ, theme, đăng xuất |
| Dự án | `/projects` | Tạo/đọc/tìm/lọc/sắp xếp/tải thêm/xóa |
| Artifact | `/projects/{P}/artifacts/{A}` | Tạo/đổi tên/xóa/chuyển artifact, sinh ảnh |
| Chỉnh sửa hiện có | Route artifact với `?mode=edit`; `/projects/{P}/edit` | Chọn phần tử, sửa text bằng ô nhập, lưu, công cụ AI, lịch sử |
| Sinh ảnh cũ | `/projects/{P}/generate` | Tương thích đường dẫn project cũ |
| Danh mục mẫu | `/templates` | Lọc và chuyển đến khu vực trải nghiệm |
| Demo tài liệu | `/editor-demo`, `/playground` | Dữ liệu mô phỏng, sửa/lưu/đề xuất |
| Demo canvas | `/canvas-demo` | Chọn phần tử, sửa trực tiếp, tỷ lệ, chỉ đọc, xuất |

**Giới hạn cần phân biệt:** editor thật trên main mặc định dùng `PlaceholderCanvas`, chọn phần tử bằng nút và sửa text bằng ô nhập. Nhấp đúp sửa trên canvas/đổi tỷ lệ thuộc `/canvas-demo`; không dùng demo để chứng minh đã tích hợp canvas vào artifact thật. Ảnh AI là ảnh phẳng, không tự tách thành lớp. Danh mục mẫu hiện mở demo, không áp mẫu vào dự án thật. Không coi đổi mật khẩu/quên mật khẩu/chia sẻ nhóm/đổi tên dự án/kéo thả hoặc resize phần tử là chức năng đã có. Tài liệu này không yêu cầu triển khai thêm editor.

## 2. Dữ liệu, môi trường và cách chạy

- Ghi URL, commit/build, trình duyệt/phiên bản; ưu tiên production build.
- Hai tài khoản A/B ở hai phiên trình duyệt riêng, một email mới. Chỉ dùng dữ liệu thử nghiệm.
- A có ít nhất 13 dự án (trang đầu 12), tên có dấu như `Đà Nẵng`, tên dài, dự án cập nhật trong/ngoài 7 ngày.
- P có A1/A2 với prompt/ảnh khác nhau; dự án rỗng; tài liệu có text/shape/khung ảnh trống/ảnh đã gán/text và ảnh khóa nội dung. Nếu UI chưa tạo được loại phần tử này thì chuẩn bị bằng dữ liệu kiểm thử của môi trường.
- Tài liệu có nhiều revision, hơn 20 nếu kiểm tải thêm lịch sử; ghi revision/nội dung ban đầu.
- Prompt mẫu: `Minh họa thành phố Đà Nẵng xanh với giao thông công cộng`; chuỗi chỉ dấu cách và chuỗi dài 1.999/2.000/2.001 ký tự.
- PNG/JPEG hợp lệ, ảnh hỏng, text đổi đuôi `.png`, ảnh vượt dung lượng/kích thước. Ghi giới hạn đang cấu hình, không suy ra từ đuôi file.
- **TT**: ứng dụng với backend thật. **LT**: cần giả lập HTTP/độ trễ có kiểm soát. **DM**: chỉ ở demo. **API**: gửi HTTP thủ công bằng công cụ, không cần script tự động.
- Với LT: ghi method/route/status/body hoặc thời gian delay đã thiết lập. DevTools có thể chặn request/ngắt mạng; thay status/body/delay chính xác cần proxy/fixture kiểm thử. Chỉ thực hiện trong môi trường riêng; không dừng DB/provider dùng chung.
- Thiếu dữ liệu/công cụ tạo lỗi thì ghi **Bị chặn** và lý do. Fixture không chứng minh provider/DB thật; gọi provider trả phí chỉ khi môi trường cho phép.

## 3. Trang giới thiệu và mẫu

| Mã | Chế độ | Điều kiện và bước thực hiện | Kết quả mong đợi |
| --- | --- | --- | --- |
| WEB-01 | TT | Chưa đăng nhập → mở `/` → chọn từng liên kết header/footer. | Đến đúng phần Tính năng/Mẫu/Quy trình hoặc trang đích; không liên kết chết. |
| WEB-02 | TT | 390px → mở menu → chọn mục; mở lại → Escape/bấm ngoài. | Điều hướng đúng; menu đóng, focus về nút mở, không tràn ngang. |
| WEB-03 | TT | Trên `/` và `/templates` → lần lượt lọc tất cả/quy trình/dữ liệu/mẹo/dòng thời gian. | Đúng nhóm mẫu và trạng thái nút; mẫu không bị cắt. |
| WEB-04 | TT | Mở/đóng từng FAQ; chọn đăng nhập/đăng ký/trải nghiệm demo. | Nội dung FAQ đúng; mở đúng route, nhận diện nội dung mẫu/demo. |
| WEB-05 | TT | Chưa đăng nhập → nhập ý tưởng → bắt đầu → đăng nhập → quay về điểm bắt đầu. | Giữ ý tưởng qua xác thực, không tự gọi sinh ảnh chỉ vì mở trang. |
| WEB-06 | TT | Đã đăng nhập → nhập ý tưởng → bắt đầu hai lần nhanh → mở dự án/artifact theo luồng UI. | Một dự án được tạo; prompt chuyển đến nơi sinh ảnh. Nếu dự án rỗng cần tạo artifact, kiểm tiếp prompt sau bước đó; mất prompt phải ghi lỗi. |
| WEB-07 | LT | Chặn sessionStorage hoặc làm lỗi tạo dự án từ trang chủ → phục hồi/thử lại. | Báo lỗi, giữ prompt, không điều hướng tới dự án chưa tạo hoặc treo điều khiển. |

## 4. Xác thực và tài khoản

| Mã | Chế độ | Điều kiện và bước thực hiện | Kết quả mong đợi |
| --- | --- | --- | --- |
| AUTH-01 | TT | Đăng ký tên/email mới, mật khẩu hợp lệ, xác nhận khớp → gửi → refresh. | Tạo một tài khoản, tới đúng trang đích, giữ phiên sau refresh. |
| AUTH-02 | TT | Bỏ trống từng trường, tên chỉ dấu cách → gửi. | Báo lỗi đúng trường và focus lỗi; không gửi đăng ký không hợp lệ. |
| AUTH-03 | TT | Email sai; tên >100 byte UTF-8; email >320 byte. | Bị từ chối đúng giới hạn; tên tiếng Việt tính theo byte ở quy định byte. |
| AUTH-04 | TT | Mật khẩu 7/8 ký tự, >72 byte UTF-8; xác nhận rỗng/không khớp. | Chặn <8 ký tự, >72 byte, xác nhận sai; nhận dữ liệu hợp lệ. |
| AUTH-05 | TT | Đăng ký email đã tồn tại → sửa lại. | Báo trùng email, không tạo tài khoản trùng, sửa được form. |
| AUTH-06 | TT | Nhập mật khẩu → bật/tắt hiện mật khẩu → Tab/Enter. | Không đổi giá trị; nhãn rõ; gửi form và focus bằng bàn phím hoạt động. |
| AUTH-07 | TT | Đăng nhập A hợp lệ → mở vùng riêng tư → refresh. | Đúng tài khoản/dữ liệu; phiên hoạt động sau tải lại. |
| AUTH-08 | TT/LT | Sai email/mật khẩu; mô phỏng account disabled/429. | Thông báo phù hợp, không vào vùng riêng; có thể thử lại khi hợp lệ. |
| AUTH-09 | LT | Delay/ngắt request đăng nhập → gửi liên tục → phục hồi. | Chặn gửi trùng; lỗi mạng/timeout kết thúc trạng thái bận, thử lại được. |
| AUTH-10 | TT | Mở deep link riêng tư khi chưa đăng nhập; chuyển giữa form đăng ký/đăng nhập có `next`. | Quay về đích nội bộ hợp lệ sau xác thực; giữ mục đích điều hướng. |
| AUTH-11 | TT | Thử `/login?next=https://example.com`, `next=//example.com`, `next=/login`. | Không redirect ra ngoài hoặc lặp auth; dùng đích an toàn `/projects`. |
| AUTH-12 | TT | Đã đăng nhập → mở login/register; sau đó mở hộp tài khoản. | Đến vùng làm việc phù hợp; hộp tài khoản đúng tên/email, không nhận nhầm người. |
| AUTH-13 | TT | Logout → Back → mở lại URL riêng tư bằng phiên cũ. | Phiên bị hủy, yêu cầu xác thực lại; không lấy lại dữ liệu riêng bằng cookie cũ. |
| AUTH-14 | LT | Logout trả 503/lỗi mạng → phục hồi → logout lại. | Không giả báo thành công, nút hoạt động lại, lần sau logout được. |

## 5. Dự án

| Mã | Chế độ | Điều kiện và bước thực hiện | Kết quả mong đợi |
| --- | --- | --- | --- |
| PRJ-01 | TT | Tài khoản không dự án → `/projects` → tạo mới. | Trạng thái rỗng, nút tạo và hộp nhập hoạt động. |
| PRJ-02 | TT | Tạo tên tiếng Việt có khoảng trắng đầu/cuối → lưu → refresh. | Trim tên, tạo một dự án, mở đúng workspace, dữ liệu còn sau refresh. |
| PRJ-03 | TT | Tên rỗng/dấu cách/120/121 ký tự → hủy; bấm gửi lặp với tên hợp lệ. | Giới hạn 120, chặn rỗng; hủy không tạo; không gửi trùng khi đang xử lý. |
| PRJ-04 | TT | Tìm `da nang`, `ĐÀ NẴNG`, chuỗi không tồn tại; xóa tìm. | Tìm không phân biệt hoa/thường/dấu trên tập đã tải; trạng thái không kết quả đúng. |
| PRJ-05 | TT | Dữ liệu cập nhật trong/ngoài 7 ngày → lọc tất cả/gần đây. | Lọc gần đây theo updatedAt trong 7 ngày, số kết quả đúng. |
| PRJ-06 | TT | Sắp xếp cập nhật/tên; kết hợp tìm và lọc. | Đúng thứ tự mới nhất trước hoặc tên theo locale trên tập đã tải. |
| PRJ-07 | TT | ≥13 dự án → tải thêm, bấm nhanh → tìm dự án trang sau. | Trang đầu 12, không lặp ID/mất trang cũ; có lưu ý tìm/lọc trong dữ liệu đã tải khi còn trang. |
| PRJ-08 | LT | Lỗi tải đầu/tải thêm → thử lại. | Có thông báo; lỗi trang sau giữ dữ liệu cũ, retry không nhân đôi. |
| PRJ-09 | TT | Mở dự án từ tên/nút/menu; cho thumbnail ảnh lỗi. | Mọi lối mở đúng dự án; ảnh lỗi không làm mất thao tác mở. |
| PRJ-10 | TT | Dự án dùng một lần → xóa/hủy → xóa/xác nhận → refresh. | Hủy giữ dữ liệu, xác nhận xóa đúng mục; tải lại không còn. |
| PRJ-11 | LT | Xóa trả 503/401; phục hồi/thử lại. | Không giả xóa thành công; hiển thị lỗi hoặc yêu cầu xác thực, chặn gửi trùng. |

## 6. Artifact và điều hướng

| Mã | Chế độ | Điều kiện và bước thực hiện | Kết quả mong đợi |
| --- | --- | --- | --- |
| ART-01 | TT | Dự án rỗng → tạo artifact hợp lệ. | Sidebar/số lượng/tiêu đề cập nhật, chọn artifact mới ở tab tạo nội dung. |
| ART-02 | TT | Tên rỗng/dấu cách/120/121 ký tự; hủy; gửi lặp. | Trim, giới hạn 120, chặn tên rỗng; hủy không tạo, không nhân đôi khi đang lưu. |
| ART-03 | TT | A1/A2 có prompt/ảnh riêng → chuyển qua lại → refresh. | Prompt, ảnh, revision/job của đúng artifact, không lẫn dữ liệu. |
| ART-04 | TT | Đổi tên A1/lưu/refresh; đổi tên A2/hủy. | A1 cập nhật tên sidebar/tiêu đề; A2 giữ tên cũ. |
| ART-05 | TT | Xóa artifact không chọn, đang chọn, rồi cuối cùng. | Xóa đúng mục sau xác nhận; chọn mục còn lại; hết mục về trạng thái dự án rỗng. |
| ART-06 | LT | Lỗi list/create/rename/delete → phục hồi/thử lại. | Có lỗi phù hợp, không báo thành công giả hoặc nhân đôi dữ liệu. |
| ART-07 | TT | Mở `/projects/{P}`, deep link A1 hợp lệ và ID không tồn tại. | Dự án mở artifact hiện có; deep link đúng mục; ID sai không lấy nhầm artifact khác. |
| ART-08 | TT | 390px → sidebar → chọn/tạo/đổi tên → Escape. | Nút đủ dùng, không tràn, đóng sidebar/focus đúng. |
| ART-09 | TT/LT | Có draft (giữ autosave prompt hoặc sửa text) → chuyển tab/artifact/về dự án → ở lại/rời đi. | Hỏi trước khi bỏ draft; ở lại giữ nội dung, rời đi theo lựa chọn; thao tác bận không chuyển làm mất dữ liệu. |
| ART-10 | TT | Có draft → Back/Forward/refresh/đóng tab. | Guard phù hợp trình duyệt; kiểm traversal trên trình duyệt có Navigation API, unload trên thoát trang; ghi khác biệt cụ thể. |

## 7. Workspace sinh ảnh

| Mã | Chế độ | Điều kiện và bước thực hiện | Kết quả mong đợi |
| --- | --- | --- | --- |
| IMG-01 | TT | Artifact chưa có ảnh → mở tạo nội dung. | Hai khối nhập ý tưởng/xem ảnh theo style hiện tại, trạng thái trống rõ ràng. |
| IMG-02 | TT | Nhập prompt tiếng Việt → đợi autosave xong → refresh. | Giữ prompt, bộ đếm đúng; lưu prompt không tạo job. |
| IMG-03 | TT | Rỗng/dấu cách/1.999/2.000/2.001 ký tự. | Chặn sinh ảnh từ rỗng; UI giới hạn 2.000; không cắt nội dung hợp lệ bất ngờ. |
| IMG-04 | TT | Chọn từng gợi ý → sửa prompt. | Điền gợi ý và sửa được, không tự tạo ảnh. |
| IMG-05 | TT | Tinh chỉnh bằng AI → hoàn tác. | Chỉ đổi prompt khi chủ động; hoàn tác đúng bản gốc, không gán ảnh. |
| IMG-06 | LT | Tinh chỉnh trả 503/rỗng/sai hoặc treo >15 giây. | Báo lỗi, giữ prompt cũ, hết bận để thử lại; không nhận prompt quá giới hạn. |
| IMG-07 | TT | Chọn khung ảnh mới → tạo → xem Network/tài liệu. | Lưu khung trống trước enqueue theo API; một job, chưa gán nội dung ảnh trước xác nhận. Tạo khung trống là một ghi tài liệu hợp lệ. |
| IMG-08 | TT | Chọn khung có sẵn mở khóa → tạo. | Đúng target/revision, không thêm khung khác hoặc đổi ảnh phần tử khác. |
| IMG-09 | TT | Target khóa hoặc đã bị xóa ở phiên khác → thử generate/apply. | Chặn target không hợp lệ, báo lỗi, không ghi sang phần tử khác. |
| IMG-10 | TT/LT | Bấm sinh ảnh/Enter liên tục; queued → running → succeeded. | Chặn enqueue trùng lúc bận, trạng thái đúng; chỉ kết quả có asset hợp lệ mới áp dụng được. |
| IMG-11 | LT | Enqueue treo >15 giây hoặc mất response → retry yêu cầu cũ, so Network. | Hết bận; giữ prompt/target/revision/idempotencyKey của yêu cầu chưa rõ kết quả, không thêm khung hoặc đổi key. |
| IMG-12 | LT | Enqueue đã nhận ở backend nhưng mất response → refresh → retry. | Khôi phục yêu cầu; cùng key/payload trả cùng job, không sinh job trùng; kiểm ID ở backend/GET, không chỉ đếm POST. |
| IMG-13 | LT | GET job trả 503/treo >10 giây → phục hồi → kiểm tra trạng thái. | Hiện gián đoạn; retry chỉ GET job đã biết, không POST generate mới. |
| IMG-14 | LT | Giữ job queued/running quá thời gian polling. | Kết thúc chờ với thông báo/recovery, không poll vô hạn hoặc tự enqueue mới. |
| IMG-15 | LT | Job failed/cancelled/provider không rõ kết quả. | Trạng thái phù hợp; không áp kết quả thiếu asset; có kiểm tra cho outcome unknown. Không kỳ vọng nút hủy job khi chưa có UI. |
| IMG-16 | LT | Response sai project/target/revision/artifact/key hoặc asset ID không hợp lệ. | Không cho áp dụng response sai scope, báo lỗi/recovery, không ghi tài liệu. |
| IMG-17 | TT/LT | Mode mock/real/không khai báo, ID có chữ `mock`. | Nhãn ảnh mô phỏng theo providerMode rõ ràng, không đoán từ ID; ghi mode thật của môi trường. |
| IMG-18 | TT | Thành công → đợi ảnh load → tải về → mở file. | Preview hợp lệ; PNG/JPEG mở được, tên chứa asset ID; không rời workspace. |
| IMG-19 | LT | Asset GET 404/503/bytes sai → phục hồi/thử tải lại. | Báo ảnh lỗi, có retry; chưa load ảnh hợp lệ không cho áp dụng; không cần generate lại. |
| IMG-20 | TT | Áp dụng → hủy; mở lại → xác nhận áp dụng và lưu. | Hủy giữ prompt/preview, không gán asset; xác nhận gán đúng target và hiện đã áp dụng. |
| IMG-21 | TT | Đã áp dụng → bấm lại/refresh/mở lại artifact. | Kết quả bền vững, không tự enqueue/commit trùng do tải lại. |
| IMG-22 | TT/LT | Revision đổi trước apply hoặc save trả 409/503. | Lỗi ngay trong hộp xác nhận; giữ prompt/preview, không tự ghi đè/replay hoặc báo đã lưu. |
| IMG-23 | TT/LT | Logout/hết phiên khi generate/poll/apply pending → response cũ về → đăng nhập B. | Không áp response cũ; giữ prompt của A trong ngữ cảnh hết phiên phù hợp; B không nhận prompt/ảnh/cache A. |
| IMG-24 | TT | Job kết thúc → tạo ảnh tiếp; chuyển A2; kiểm route generate/edit cũ. | Thao tác mới có ngữ cảnh đúng, mỗi job một ảnh; không lẫn A1/A2; route cũ dùng dữ liệu project cũ, không giả là deep link artifact. |

## 8. Chỉnh sửa và lưu tài liệu hiện có

DOC/TXT/UP/HIS cần phần tử đã chuẩn bị. Không dùng tài liệu chỉ có ảnh phẳng để kỳ vọng sửa riêng chữ nằm trong ảnh.

| Mã | Chế độ | Điều kiện và bước thực hiện | Kết quả mong đợi |
| --- | --- | --- | --- |
| DOC-01 | TT | Tài liệu text/shape/image → tab chỉnh sửa → chọn từng nút phần tử. | Render đúng document, selection/công cụ đúng; lưu ý canvas tạm phản ánh khả năng hiện tại. |
| DOC-02 | TT | Text mở khóa → sửa bằng ô nhập → lưu → refresh. | Draft đổi trước lưu; revision mới sau lưu; refresh giữ text. |
| DOC-03 | TT | Chọn text khóa, sau đó image/shape. | Text khóa không sửa; không áp đề xuất text lên loại khác; không kỳ vọng kéo/resize. |
| DOC-04 | TT | Chưa đổi nội dung → lưu; đang lưu → click nhiều. | Chỉ lưu khi có thay đổi/hợp lệ, không tạo revision thừa do click lặp. |
| DOC-05 | TT | Draft chưa lưu → tải lại/giữ draft; rồi tải lại/xác nhận bỏ. | Chỉ bỏ draft và nạp server khi xác nhận, lựa chọn giữ không mất nội dung. |
| DOC-06 | LT | Load/save 503/mất mạng → phục hồi/thử lại. | Báo lỗi; save lỗi giữ draft, không báo đã lưu hoặc ghi ngầm vô hạn. |
| DOC-07 | TT | Hai cửa sổ cùng tài liệu → 1 lưu → 2 lưu từ revision cũ. | Báo conflict, giữ draft 2; không ghi đè âm thầm, bỏ draft cần xác nhận. |
| DOC-08 | LT | Save 401 → xác minh lại cùng A → thử B. | Chặn ghi khi hết phiên; cùng A giữ draft phù hợp; B không nhận draft A. |

## 9. Đề xuất sửa văn bản AI

| Mã | Chế độ | Điều kiện và bước thực hiện | Kết quả mong đợi |
| --- | --- | --- | --- |
| TXT-01 | TT | Text mở khóa đã lưu → nhập hướng dẫn → tạo đề xuất. | Hiện trước/sau, nguồn/revision; chưa tự đổi tài liệu. |
| TXT-02 | TT | Hướng dẫn rỗng/dấu cách/>2.000 ký tự; target không text/khóa hoặc draft chưa lưu. | Chặn yêu cầu không hợp lệ, chỉ dẫn chọn text/lưu trước phù hợp. |
| TXT-03 | TT | Đề xuất → hủy; tạo lại → áp dụng → refresh. | Hủy không commit; áp dụng chỉ sửa text mục tiêu, revision/nội dung lưu đúng. |
| TXT-04 | TT/LT | Có preview → đổi selection/draft hoặc revision trước apply. | Không áp đề xuất cũ lên mục mới/tài liệu đổi, báo stale/conflict. |
| TXT-05 | LT | Propose cần làm rõ/timeout/provider lỗi → hủy/thử lại. | Thông báo đúng, giữ bản gốc/hướng dẫn, không tự áp nội dung lỗi. |
| TXT-06 | LT | Apply 409/401/503. | Không giả thành công hoặc mất draft/ghi trùng; yêu cầu phiên hợp lệ khi cần. |

## 10. Upload và panel ảnh của tab chỉnh sửa

Upload hiện ở panel **Ảnh minh họa** trong tab chỉnh sửa, không có nút upload tương đương ở studio hai khối.

| Mã | Chế độ | Điều kiện và bước thực hiện | Kết quả mong đợi |
| --- | --- | --- | --- |
| UP-01 | TT | Chọn khung ảnh mở khóa → upload PNG/JPEG hợp lệ. | Hiện tên file/preview, upload chưa tự gán ảnh vào tài liệu. |
| UP-02 | TT | Upload xong → nút áp dụng upload → refresh. | Asset đúng target được lưu, phần tử khác không đổi; panel dùng nút áp dụng riêng, không bắt buộc modal như studio. |
| UP-03 | TT | Chọn lại cùng file sau lỗi; hủy file picker. | Chọn lại được; hủy không request/đổi ảnh. |
| UP-04 | TT/API | Ảnh hỏng/text đổi đuôi/kiểu sai/vượt giới hạn cấu hình. | Backend kiểm bytes/type/size/dimensions và báo lỗi; không asset hợp lệ giả. Picker chặn kiểu thì kiểm bổ sung bằng HTTP. |
| UP-05 | LT | Upload treo >30 giây/503/401; apply upload conflict. | Hết bận, báo lỗi, giữ tài liệu cũ; không vượt quyền/khóa/revision. |
| UP-06 | TT/LT | Panel ảnh refine/undo/generate/poll/apply; enqueue/status lỗi → retry. | Đúng target/revision; retry enqueue chưa rõ giữ key/payload, retry status chỉ GET; chưa apply không đổi ảnh. |
| UP-07 | TT/LT | Pending upload/generate → đổi artifact/logout; target khóa/không có target ảnh. | Chặn thao tác không hợp lệ, response muộn không áp sai scope; trạng thái bận/khóa rõ. |

## 11. Lịch sử, khôi phục và xuất PNG

| Mã | Chế độ | Điều kiện và bước thực hiện | Kết quả mong đợi |
| --- | --- | --- | --- |
| HIS-01 | TT | Mở Lịch sử & Xuất → đổi A1/A2. | Revision đúng artifact, không lẫn cache; dữ liệu mới nhất nhận diện được. |
| HIS-02 | TT/LT | >20 revision → tải thêm; lỗi trang sau/thử lại. | Không trùng revision, giữ dữ liệu cũ khi lỗi, hết dữ liệu thì hết tải thêm. |
| HIS-03 | TT | Có draft → preview revision cũ → đóng. | Preview chỉ đọc, không thay draft hiện tại. |
| HIS-04 | TT | Preview cũ → restore/hủy; restore/xác nhận. | Hủy giữ tài liệu; xác nhận tạo revision mới từ bản cũ, giữ lịch sử nguồn. |
| HIS-05 | TT | Có draft → restore → giữ draft; rồi xác nhận khôi phục và thay thế. | Cảnh báo rõ việc bỏ draft, chỉ thay khi đồng ý. |
| HIS-06 | TT/LT | Restore từ baseRevision cũ; thêm 401/422/503. | Báo conflict/phiên/dữ liệu/mạng tương ứng; không tự ghi đè, giữ draft khi thất bại. |
| HIS-07 | TT | Xuất PNG từ revision đã lưu → mở file. | Đúng revision/kích thước canvas/text/shape/ảnh; tên xác định project/revision, export không tạo revision mới. |
| HIS-08 | LT | Asset lỗi/phiên hết hạn khi xuất. | Báo xuất lỗi, không giả thành công hoặc âm thầm thiếu ảnh; thử lại được sau xử lý. |
| HIS-09 | TT/LT | Mở history → studio apply → quay lại; response cũ về sau đổi scope/account. | Commit làm mới danh sách; response/cache cũ không ghi đè scope mới, 401 không tiếp tục lộ preview cũ. |

## 12. Demo và canvas độc lập

| Mã | Chế độ | Điều kiện và bước thực hiện | Kết quả mong đợi |
| --- | --- | --- | --- |
| DEMO-01 | DM | `/editor-demo`, `/playground` → sửa/lưu/đề xuất/hủy/apply. | Nhận diện demo/mô phỏng; không cập nhật dự án thật hoặc gọi provider thật ngầm. |
| DEMO-02 | DM | Refresh/mở lại demo. | Theo vòng đời dữ liệu in-memory, không cam kết lưu bền như DB. |
| DEMO-03 | DM | `/canvas-demo` → chọn text/shape/image/vùng trống, xem log/thuộc tính. | Selection/overlay/thuộc tính đúng; chỉ chọn không sửa spec. |
| DEMO-04 | DM | Nhấp đúp text → nhập VI, Shift+Enter, Enter/blur; thử Escape/text khóa. | Enter/blur xác nhận, Shift+Enter xuống dòng, Escape hủy, khóa chặn sửa; JSON/log đúng. |
| DEMO-05 | DM | Fit/50/75/100%; readOnly bật/thử sửa/tắt; nạp lại fixture. | Render/selection đúng tỷ lệ; readOnly không đổi dữ liệu; reset về fixture. |
| DEMO-06 | DM | Xuất canvas → tải PNG; tạo lỗi xuất nếu có công cụ. | File mở được hoặc lỗi rõ; không nhầm export demo là save artifact. |

## 13. Giao diện và tương thích

| Mã | Chế độ | Điều kiện và bước thực hiện | Kết quả mong đợi |
| --- | --- | --- | --- |
| UI-01 | TT | Các trang chủ/auth/dự án/artifact/sinh ảnh → VI/EN → refresh. | Giữ ngôn ngữ, nhãn/lỗi/status dịch đủ; chuỗi hardcode sai locale ghi lỗi. |
| UI-02 | TT | Các màn hình → sáng/tối → refresh, kiểm modal/menu/thông báo. | Giữ theme, chữ/viền/lỗi/focus đủ tương phản. |
| UI-03 | TT | 390/768/1440/1920px; gallery thêm 320/360/375/414/600/850/1024px. | Không cắt/tràn; studio dọc mobile/hai khối desktop; sidebar dùng được. Demo kỹ thuật nếu lỗi ghi riêng. |
| UI-04 | TT | Tab/Shift+Tab/Enter/Space, Escape qua form/menu/modal/bộ lọc. | Focus rõ/thứ tự hợp lý; modal giữ focus và trả khi đóng, không đóng sai lúc commit. |
| UI-05 | TT | Zoom 200%, tên/prompt dài, bật giảm chuyển động. | Nội dung/thao tác chính còn tiếp cận được, không đè chữ; animation tôn trọng lựa chọn ở màn hình hỗ trợ. |
| UI-06 | TT | Quan sát Console/Network trong FLOW-01 đến FLOW-03. | Không lỗi JS/hydration/thiếu bản dịch/vòng lặp request; thông báo không lộ credentials. |
| UI-07 | TT | Luồng chính trên Chrome và trình duyệt mục tiêu khác của team. | Kiểm download/Back/refresh; ghi khác biệt cụ thể, không coi chưa chạy là đã hỗ trợ. |

## 14. API, phân quyền và tích hợp

Gửi HTTP thủ công bằng công cụ, chỉ dùng dữ liệu kiểm thử. Ghi method/route/status/body đã che thông tin nhạy cảm và kết quả đọc lại.

| Mã | Chế độ | Điều kiện và bước thực hiện | Kết quả mong đợi |
| --- | --- | --- | --- |
| API-01 | API | GET backend `/api/healthz`, `/api/readyz` hoặc alias `/healthz`, `/readyz`; DB riêng khỏe/lỗi. | Process sống: liveness 200; DB khỏe: readiness 200; lỗi DB: readiness 503. Không dừng DB dùng chung. |
| API-02 | API | Không cookie gọi projects/document/artifact/job/asset; B gọi tài nguyên A. | Không lộ dữ liệu/cho ghi/xóa trái quyền; 401 chưa xác thực, 403/404 theo policy không sở hữu. |
| API-03 | API | Generate hai lần cùng key/payload rồi cùng key/đổi payload. | Cùng yêu cầu cùng job; khác payload trả conflict, không job trùng. |
| API-04 | API | Ghép sai project/artifact; save/restore revision cũ; ID sai định dạng. | Từ chối sai scope/revision/ID, dữ liệu mục khác không đổi. |
| API-05 | API | GET `/api/v1/capabilities`; đối chiếu metadata job mock/real/unavailable ở môi trường riêng. | Mode/availability đúng hợp đồng; không gắn nhãn AI thật khi mock; không cần provider trả phí để kiểm metadata. |
| API-06 | API/TT | Logout rồi dùng cookie cũ; asset URL của A dùng bằng B/không cookie. | Phiên hủy không còn quyền; asset được bảo vệ ở server, không chỉ giấu nút UI. |

## 15. Luồng nghiệm thu xuyên suốt

| Mã | Điều kiện và bước thực hiện | Kết quả mong đợi |
| --- | --- | --- |
| FLOW-01 | Tài khoản mới → đăng ký → tạo P → tạo A1 → prompt/refine/undo → generate → download → hủy apply → confirm apply → refresh → logout/login. | Đúng một P/A1/job theo thao tác; prompt/ảnh đã lưu được đọc lại; chỉ confirm mới gán asset. |
| FLOW-02 | A tạo A1/A2 hai ảnh → đổi tên A2 → chuyển qua lại → history A1/preview/export → restore có xác nhận → logout → B mở A1. | Dữ liệu tách biệt; export đúng revision; restore revision mới; B không truy cập A. |
| FLOW-03 | Hai cửa sổ cùng artifact → 1 lưu → 2 apply kết quả base cũ → xử lý conflict chủ động → tạo lại hợp lệ/lưu/refresh. | Không ghi đè âm thầm, giữ prompt/preview/draft để xử lý; UI và dữ liệu đọc lại nhất quán. |

## 16. Biên bản và tiêu chí hoàn tất

| Mã ca | Build/URL | Người chạy/thời gian | Browser/viewport/locale/theme | Dữ liệu/điều kiện | Thực tế | Trạng thái | Bằng chứng/mã lỗi |
| --- | --- | --- | --- | --- | --- | --- | --- |
| FLOW-01 | Điền khi chạy | Điền khi chạy | Ví dụ Chrome/1440/VI/sáng | A, P/A1 | Chưa thực hiện | Chưa chạy | Ảnh/video/log đã che thông tin nhạy cảm |

Trạng thái: **Chưa chạy / Đạt / Không đạt / Bị chặn / Không áp dụng**. Không áp dụng phải có lý do, không dùng để bỏ chức năng đang lỗi. Lỗi cần URL, mã ca, bước tái hiện, kỳ vọng/thực tế và bằng chứng.

Ưu tiên FLOW-01, AUTH-07/13, PRJ-02, ART-03, IMG-07/20/21, API-02/06 trước, sau đó toàn bộ ca còn lại. Hoàn tất khi mỗi nhóm đang phát hành có kết quả, lỗi mất dữ liệu/lẫn tài khoản/sai scope được xử lý và các ca chặn có người phụ trách. Bộ ca bao phủ các chức năng đã xác định, không chứng minh mọi tổ hợp đầu vào.

## 17. Nguồn đối chiếu

| Nhóm | Mã nguồn chính |
| --- | --- |
| WEB/UI | `frontend/src/features/landing`, `features/templates`, các LanguageSwitcher/ThemeSwitcher |
| AUTH | `frontend/src/features/auth`, `components/common/AccountDialog.tsx` |
| PRJ | `frontend/src/features/projects` (12/trang đầu, tên 120, gần đây 7 ngày) |
| ART | `frontend/src/features/artifacts/ProjectWorkspace.tsx` |
| IMG | `frontend/src/features/generation/GenerationPage.tsx`, `useImageGeneration.ts`, `GeneratedResult.tsx` |
| DOC/TXT | `frontend/src/features/editor/components`, `canvas/PlaceholderCanvas.tsx`, `persistence.ts` |
| UP | `frontend/src/features/images/components/ImageGenerationPanel.tsx`, `features/images/api.ts` |
| HIS | `frontend/src/features/data-versions` |
| DEMO | `frontend/src/features/editor/demo`, `components/CanvasDemoView.tsx`, `canvas/CanvasHost.tsx` |
| API | `backend/internal/platform/httpserver/router.go`, handler auth/project/artifact/image/document/version |
