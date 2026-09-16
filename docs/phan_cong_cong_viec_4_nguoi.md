# PHÂN CÔNG 4 THÀNH VIÊN THEO TÍNH NĂNG FULL-STACK

Cập nhật: 14/09/2026. Thay thế cách chia cố định theo frontend/backend/AI trước đây theo yêu cầu của nhóm.

Mỗi thành viên đều trực tiếp làm Next.js/React, backend Go, database, tích hợp AI, kiểm thử và tham gia triển khai. Giữ thời gian dự kiến 15 tuần, demo đầu tiên cuối tuần 3; chưa gán ngày bắt đầu cụ thể. Mỗi người khoảng 12–15 giờ/tuần; tổng 720–900 giờ, dành khoảng 20% cho tích hợp, báo cáo, lỗi và dự phòng.

## 1. Nguyên tắc phân công

Chia theo tính năng người dùng. Một thành viên phụ trách tính năng từ màn hình đến API, lưu trữ, kiểm tra và bản demo. Các thư viện, schema và dịch vụ nền dùng chung, có người điều phối và người review; người điều phối không phải người duy nhất được làm lĩnh vực đó.

Mỗi thành viên phải có đóng góp lập trình thực tế ở FE và BE. Review hoặc quan sát người khác làm không thay thế phần thực hành. Cuối kỳ, mỗi người trình bày được một luồng request từ UI đến database/AI và kết quả quay lại.

## 2. Phân công theo tính năng

| Thành viên | Tính năng chính | FE — Next.js/React | BE — Go | Dữ liệu và AI | Kết quả nghiệm thu |
|---|---|---|---|---|---|
| **TV1** | **Tạo dự án và tạo infographic ban đầu** | Danh sách dự án, nhập nội dung, duyệt dàn ý, chọn template/theme, hiển thị bản nháp | API dự án, tạo dàn ý, tạo tài liệu; kiểm tra quyền và lưu bản đầu | projects, sources, template metadata; text LLM tạo ContentSpec | Nhập tiếng Việt → duyệt dàn ý → infographic có layer → lưu/mở lại |
| **TV2** | **Chỉnh sửa và bảo toàn thành phần** | Canvas, chọn layer, thuộc tính, chat sửa, khóa và preview | API đề xuất/áp dụng thao tác, kiểm tra scope/locks/revision; ghi thay đổi qua dịch vụ tài liệu chung | EditOperation, diff; text LLM hiểu câu lệnh, target và giá trị | Sửa text/màu/vị trí đúng đối tượng; chặn thay đổi ngoài phạm vi |
| **TV3** | **Sinh và thay hình minh họa** | Thư viện asset, nhập yêu cầu ảnh, trạng thái job, preview/thay image layer | Adapter GPTi2, worker, polling, retry, idempotency, tải/lưu asset | assets, generation records, usage; prompt hình theo theme và tham chiếu | Tạo hoặc thay riêng một hình; job phục hồi được; không ghi đè bản mới |
| **TV4** | **Dữ liệu, phiên bản và xuất bản thiết kế** | Bảng số liệu, chart, lịch sử/so sánh phiên bản, khôi phục, xuất PNG/PDF | API dataset, version/restore, kiểm tra số liệu và quyền tải asset/export | datasets, document_versions; AI đề xuất loại chart hoặc diễn giải dựa trên dữ liệu đã duyệt | Sửa số liệu đồng bộ chart/nhãn; phục hồi bản cũ; xuất file đúng |

TV4 có nhiều chức năng nhỏ nên triển khai tối thiểu trước: một bar chart, snapshot/restore, PNG. PDF và AI gợi ý chart chỉ làm sau khi luồng lõi hoạt động. TV1 hỗ trợ template chart và TV2 cung cấp diff dùng chung để TV4 không viết lại.

AI gợi ý chart không có quyền tự thay số liệu: người dùng duyệt loại biểu đồ/diễn giải; dữ liệu gốc và các phép tính được kiểm tra bằng mã. Không thêm chatbot riêng cho từng module; các module dùng chung text provider và schema.

## 3. Ticket mẫu: mỗi người làm đủ các lớp

| Thành viên | Ticket xuyên suốt | Phần FE | Phần BE/DB | Phần AI | Kiểm tra quan trọng |
|---|---|---|---|---|---|
| TV1 | GEN-01: tạo infographic quy trình | Form, dàn ý, xem bản nháp | POST tạo dàn ý/document, lưu nguồn và revision đầu | Phân nhóm nội dung thành các bước | Không làm mất số liệu nguồn; save/load giữ đủ đối tượng |
| TV2 | EDIT-01: sửa tiêu đề bằng tiếng Việt | Chọn tiêu đề, nhập lệnh, preview | Đề xuất và commit operation có revision | Chuyển lệnh thành replace_text với targetId | Sửa đúng text; không đổi phần khóa; phát hiện bản cũ |
| TV3 | IMG-01: thay minh họa bước 2 | Chọn image, nhập prompt, hiện tiến độ | Job + GPTi2 + lưu bytes + thay asset qua commit chung | Sinh/sửa image theo yêu cầu và theme | Retry cùng request; asset còn sau restart; không áp dụng nhầm revision |
| TV4 | DATA-01: đề xuất chart và cập nhật số liệu | Bảng dữ liệu, chọn gợi ý, chart | Lưu dataset và cập nhật các đối tượng phụ thuộc | Đề xuất chart spec từ dữ liệu, qua kiểm tra | Nhãn và chart khớp; không sửa dữ liệu để hợp gợi ý |

Một ticket hoàn thành khi UI gọi API thật của module, dữ liệu được lưu, lỗi có phản hồi, kiểm tra phù hợp đã chạy và một người khác review. Module chưa tích hợp xong có thể dùng fixture để phát triển, nhưng phải ghi rõ fixture và thay bằng luồng thật trước nghiệm thu.

## 4. Dịch vụ chung và tránh viết trùng

| Phần dùng chung | Người điều phối ban đầu | Người review/hỗ trợ | Quy tắc |
|---|---|---|---|
| Next.js shell, design system, API client | TV1 | TV3 | Mọi người bổ sung màn hình trong feature của mình |
| Canvas host và adapter DocumentSpec ↔ Fabric | TV2 | TV1 | TV3/TV4 thêm image/chart qua interface; không tạo canvas riêng |
| Go router, truy cập DB và quyền/session | TV1 | TV4 | Mọi người viết handler, SQL và migration của tính năng; mọi request được kiểm tra quyền |
| Document schema, commit, locks và revision | TV2 | TV4 | Các đường sửa tay, AI, ảnh, dữ liệu, restore dùng cùng cơ chế commit |
| Snapshot/version repository | TV4 | TV2 | Lưu tài liệu và phiên bản trong giao dịch; tránh version writer thứ hai |
| Text LLM adapter | TV1 | TV2 | TV2/TV4 thêm prompt/schema riêng cho tác vụ; credential và HTTP client dùng chung |
| GPTi2 adapter, River worker và asset storage | TV3 | TV4 | Các module tạo request qua service, không gọi provider trực tiếp từ FE |
| Template và quy tắc bố cục | TV1 | TV4 | TV2 dùng cho sửa có reflow; TV4 thêm template/chart |
| Docker Compose, CI và môi trường demo | TV4 | TV3 | Cả nhóm chạy thử và luân phiên triển khai bản tuần |
| Bộ đánh giá và dữ liệu thử | TV4 | Cả nhóm | Mỗi người chuẩn bị 5 brief; gán nhãn và chấm chéo |

Phần nền của Go, canvas và schema cần được làm chung trong 2–3 ngày đầu. Phân công điều phối nhằm chốt interface, không dựng hàng rào giữa thành viên và một công nghệ.

## 5. Quy ước kiến trúc chung

- Một ứng dụng FE: Next.js + React + TypeScript. Editor là Client Component; thư viện canvas phụ thuộc DOM được nạp phía client khi cần. Các trang còn lại dùng cách render phù hợp.
- Một backend Go theo module, chạy API và worker. Logic tài liệu, quyền, validator, gọi AI và truy cập DB ở Go; Next.js dùng để trình bày và routing.
- Reverse proxy đưa `/api/*` tới Go và phần giao diện tới Next.js. Cả hai dùng cùng origin khi triển khai demo. Nếu dùng cookie session phải kiểm tra CSRF/origin cho các request thay đổi dữ liệu; không coi cùng origin là đủ bảo vệ.
- Text/image provider chỉ được gọi ở backend. Các module chia sẻ interface thay vì mỗi người tự tích hợp một SDK và format lỗi.
- PostgreSQL giữ dữ liệu quan hệ và document snapshot JSONB. Ảnh nằm ở kho asset; version tham chiếu asset bất biến, không ghi đè ảnh cũ.
- UI state dùng Zustand; dữ liệu API và job polling dùng TanStack Query. Document đang sửa có một nguồn trạng thái rõ; dữ liệu refetch không được ghi đè bản nháp chưa lưu.
- Preview là đề xuất. Khi commit, server kiểm tra lại revision, quyền, scope và khóa. Kết quả AI hoặc ảnh đến trễ phải trở thành phương án chờ nếu không còn áp dụng được.

Chi tiết lựa chọn công nghệ và nguồn tài liệu nằm trong `techstack_nextjs_golang.md`.

## 6. Hợp đồng chốt ở tuần 1

Cả nhóm thống nhất `DocumentSpec`, `ContentSpec`, `EditOperation`, `ImageRequestSpec`, `JobStatus`, `Asset`, `Dataset`, `ValidationResult`, `Diff` và mã lỗi. Document dùng ID ổn định và revision; operation nêu targetId và baseRevision; job gắn với thao tác logic và document mục tiêu.

OpenAPI mô tả HTTP; JSON Schema mô tả các payload tài liệu/phản hồi AI cần kiểm tra. TypeScript type có thể sinh từ OpenAPI, nhưng type tĩnh không thay thế kiểm tra dữ liệu runtime trên Go. Một file schema nguồn, một bộ fixture dùng chung; version schema khi thay đổi không tương thích.

Mỗi module có ví dụ request/response thành công, lỗi và xung đột. Schema thay đổi cần thông báo các thành viên sử dụng và cập nhật code/fixture trong cùng đợt tích hợp.

## 7. Kế hoạch demo ba tuần đầu

| Tuần | TV1 — Tạo mới | TV2 — Chỉnh sửa | TV3 — Minh họa | TV4 — Phiên bản/dữ liệu/export | Mốc chung |
|---|---|---|---|---|---|
| **1** | Form + API create/save/load; text LLM spike; template cố định | Canvas với tài liệu mẫu + endpoint sửa text và validate khóa | UI upload/asset + endpoint lưu ảnh; thử GPTi2 | UI lịch sử + endpoint snapshot/restore; Docker/CI tối thiểu | Cả 4 người có UI nối một API Go và dữ liệu lưu thật |
| **2** | Duyệt dàn ý, tạo 4 bước qua LLM và template | Chat sửa tiêu đề, planner + validator, preview/commit | UI job, generation worker và tải ảnh về kho | Lịch sử/restore tích hợp; PNG; dùng fixture chart để phát triển song song | Tạo → sửa tiêu đề → lưu phiên bản chạy xuyên suốt |
| **3** | Hoàn thiện luồng tạo, xử lý nội dung thiếu/tràn | Diff, xung đột, khóa; test bảo toàn | Thay một image layer; retry và lỗi; trạng thái chi phí | Khôi phục ảnh cũ, xuất PNG; chart đơn giản nếu đủ thời gian | Demo đầy đủ; dùng số đo và asset API thật đã ghi nhận |

Demo 8–10 phút gồm tạo infographic, sửa một tiêu đề, khóa bố cục, thay một minh họa, xem phiên bản và xuất PNG. Mỗi người trình bày tính năng mình phụ trách từ UI đến API và dữ liệu. Một người thao tác máy chính để tránh gián đoạn.

Demo sớm dùng một template, một theme, một tỉ lệ; bar chart và gợi ý chart không chặn mốc tuần 3. API ảnh chậm thì tiếp tục với asset đã sinh trước, ghi rõ phần chuẩn bị sẵn và có video/log lần gọi thật. Không dùng kết quả giả lập để tuyên bố tích hợp thật.

## 8. Lịch hoàn thiện 15 tuần

| Giai đoạn | TV1 | TV2 | TV3 | TV4 |
|---|---|---|---|---|
| Tuần 4–5 | Thêm template/theme, nguồn nội dung và quyền dự án | Công cụ text/shape, khóa, undo/redo | Tham chiếu/style, thư viện asset, preview | Dataset/bar chart, nhãn liên kết, lịch sử |
| Tuần 6–7 | Cải thiện layout và chất lượng ContentSpec | Hoàn thiện scope/validator và reflow có kiểm soát | Restart/retry, idempotency, job cũ | Restore với asset bất biến, đồng bộ chart và dữ liệu |
| Tuần 8–10 | Cải thiện tạo bản nháp, thử đầu vào khó | Lệnh mơ hồ và nhiều thao tác trong phạm vi hỗ trợ | Giới hạn chi phí, timeout, chất lượng ảnh | Gợi ý chart, PDF nếu đủ thời gian; bộ đo dùng chung |
| Tuần 11–12 | Đánh giá tạo mới; hỗ trợ nội dung baseline | Đánh giá sửa, bảo toàn và các cấu hình đối chứng | Đánh giá generation/edit, latency, chi phí | Tổng hợp benchmark và kiểm tra chart/export/version |
| Tuần 13 | Cùng tổ chức thử người dùng và sửa lỗi tính năng mình | Cùng tổ chức thử người dùng và sửa lỗi tính năng mình | Cùng tổ chức thử người dùng và sửa lỗi tính năng mình | Tổng hợp kết quả với cả nhóm |
| Tuần 14–15 | Báo cáo luồng tạo, hướng dẫn và bảo vệ | Báo cáo chỉnh sửa, ràng buộc và bảo vệ | Báo cáo provider/jobs và bảo vệ | Báo cáo dữ liệu/phiên bản/thực nghiệm và bảo vệ |

Đóng băng tính năng MVP cuối tuần 10. Mỗi người tự viết kiểm tra cho chức năng của mình và đóng góp một ca E2E. Đánh giá dùng bộ test giữ riêng, không dùng để tinh chỉnh prompt trong quá trình phát triển.

## 9. Cơ chế để mọi người tham gia thực sự vào các lĩnh vực

### 9.1. Ghép cặp luân phiên

- Tuần 1–3: TV1 ↔ TV2; TV3 ↔ TV4.
- Tuần 4–6: TV1 ↔ TV3; TV2 ↔ TV4.
- Tuần 7–9: TV1 ↔ TV4; TV2 ↔ TV3.
- Tuần 10–15: review theo thay đổi; ưu tiên người chưa phụ trách module đó và một người nắm phần lõi khi cần.

Mỗi vòng, người hỗ trợ tự thực hiện ít nhất một ticket nhỏ ở tính năng của bạn cặp, có cả FE và BE khi phù hợp. Không đổi chủ toàn bộ module giữa chừng vì sẽ mất thời gian bàn giao.

### 9.2. Ticket trao đổi gợi ý

| Thành viên | Tính năng hỗ trợ | Đầu việc thực hành |
|---|---|---|
| TV1 | Minh họa của TV3 | UI chọn ảnh tham chiếu + Go validation/lưu tham chiếu qua asset service |
| TV2 | Dữ liệu của TV4 | UI sửa một giá trị + Go operation cập nhật dataset và các nhãn phụ thuộc |
| TV3 | Tạo mới của TV1 | UI chọn theme + Go kiểm tra/lưu theme + đưa theme vào ContentSpec/image spec |
| TV4 | Chỉnh sửa của TV2 | UI khóa một thuộc tính + Go validator + ca test thay đổi gián tiếp qua theme |

### 9.3. Triển khai và chia sẻ kiến thức

Luân phiên người phát hành bản demo tuần: TV1 → TV2 → TV3 → TV4, có một người hỗ trợ. Mỗi người phải tự chạy migration trên môi trường thử, đọc log, triển khai và biết khôi phục bản ứng dụng trước. Không thực hành thao tác nguy hiểm trên dữ liệu duy nhất của nhóm.

Mỗi tuần có một buổi ngắn giải thích một luồng FE → Go → DB/AI. Người nghe phải chạy thử và đặt câu hỏi; ghi lại quyết định kỹ thuật vào tài liệu chung. Mỗi người cùng viết báo cáo tính năng, sơ đồ, test và hạn chế của mình.

### 9.4. Bằng chứng đóng góp

Cuối kỳ, mỗi thành viên có ít nhất: một tính năng FE–BE–DB hoàn chỉnh; một phần tích hợp AI có kiểm tra đầu ra; một ticket đóng góp module khác; kiểm tra lỗi phù hợp; một lần triển khai có ghi nhận; một phần báo cáo và demo cá nhân. Chất lượng đầu ra quan trọng hơn số commit hoặc số dòng code.

## 10. Điều chỉnh tải và phạm vi

Nhóm chưa quen Next.js/Go nên dành đầu tuần 1 cho một ví dụ mẫu xuyên suốt và pair programming. Mỗi tuần chốt số ticket vừa sức; vướng interface quá một ngày cần trao đổi ngay. Mỗi tính năng có một người chịu trách nhiệm cuối, nhưng có người khác hiểu và hỗ trợ được.

Nếu TV4 quá tải: TV1 hỗ trợ chart template; TV2 hỗ trợ version transaction; lùi PDF và gợi ý chart. Nếu TV2 quá tải: giữ tập lệnh nhỏ, dùng template cố định, TV4 hỗ trợ diff. Nếu TV3 vướng provider: dùng asset sẵn có cho phần còn lại và giữ log lỗi để quyết định adapter. Không để một dependency chặn cả nhóm.

Không thêm microservices, realtime collaboration, thanh toán, OCR tài liệu dài hoặc raster brush/mask vào MVP. Các chức năng tùy chọn chỉ bắt đầu sau khi tạo, sửa, bảo toàn, lưu và demo đã đạt.
