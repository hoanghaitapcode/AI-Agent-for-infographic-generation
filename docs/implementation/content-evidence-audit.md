# Audit nội dung, nguồn số liệu và prompt infographic

## Quyết định đề xuất

Giữ Guided làm luồng chuẩn cho nội dung được duyệt. Một lần gọi Gemini để soạn bản nháp, không gọi khi nhập trực tiếp. Bản nháp có số liệu đáng ngờ vẫn mở được để sửa. Backend kiểm tra trước khi duyệt và trước khi tạo công việc sinh ảnh. Giữ Layout, Style, Best For và Design Planner bằng code. Không đưa schema thử nghiệm Combined10 vào Studio.

Phạm vi kiểm tra gồm mã nguồn, các chỉ dẫn nhúng, 68 bản nháp thành công từ Brief40, Diverse24 và Combined10, cùng 20 prompt ảnh Brief20. Đây là kiểm tra tĩnh và đối chiếu dữ liệu đã lưu. Chưa chạy thử biện pháp đề xuất. Không suy rộng kết quả trên một cấu hình cho mọi layout, style hoặc phiên bản model.

## 1. Bản đồ các đường đi

Đường dẫn backend bên dưới tính từ `backend/internal/`.

| Luồng | Cách ghép chỉ dẫn đang chạy | Ý nghĩa đối với việc kiểm soát số |
|---|---|---|
| Guided có AI | `images/content_editor.md` + `editorial_focus.go` + schema trong `content_editor.go` → bản nháp → `studio_content.go` → `studio_dispatch.go` → `designplanner/planner.go` → `promptpipeline/compiler.go` → `guided.go` | Dùng chữ từ bản duyệt, bỏ nhóm/ý bị loại. Kiểm tra nguồn trước khi bỏ metadata. |
| Nhập trực tiếp và SourceOnly | `images/import_copy.go` → cùng đường duyệt Guided | Không gọi Gemini. Phải bảo toàn nội dung, không mặc định mọi chỉnh sửa sau nhập đều có trích dẫn. |
| Quick có artifact | Nhánh quick ở `images/studio_dispatch.go` ghép yêu cầu trực tiếp với LayoutGuidance và StyleGuidance | Không có bản chữ hoàn chỉnh trước khi gửi. Không hứa kiểm tra được nội dung model ảnh tự viết. |
| Gợi ý thiết kế ở Quick và Poster | `images/design_http.go` → `images/design.go` → `promptpipeline/design_cache.go` → analyzer nếu thiếu cache | Có thể gọi Gemini khi nhấn gợi ý. Không đồng nghĩa worker sẽ gọi lại. |
| Generate độc lập, khi có design và chưa duyệt | `images/design.go` → cache → `promptpipeline/analysis.go` → `validation.go` → compiler không có Contract | Analyzer dùng analysis-framework.md + structured-content-template.md + schema và catalog. Compiler dùng base-prompt.md. |
| Poster | `images/poster.go`, `poster_composition.go`, `layouts/selection.go` | Prompt lập nội dung và chỉ dẫn nền riêng. Kiểm tra chữ ở title, heading, body trước khi ghép. |
| Phân tích bài viết | `planning/analysis.go`, `planning/batch_coordinator.go` | Có kiểm tra literal, trích đoạn, mã nguồn và vị trí. Tận dụng nguyên tắc đối chiếu, không kéo quy trình phân tích bài dài sang Guided. |
| MCP | `mcp/planner.go`, `mcp/create.go` | Có đường minh họa không chữ và đường in nội dung được cung cấp. Rà riêng chữ do AI tạo. |
| Viết lại prompt | `images/gemini.go` → Enhance | Nếu nhận lại văn bản đã được AI viết, cần giữ nguồn ban đầu để không nhầm số AI tạo với dữ kiện người dùng nhập. |

## 2. Phát hiện và cách phân quyền

| Vị trí | Phát hiện | Đề xuất |
|---|---|---|
| `images/content_editor.go` → valid | Với AI, quote phải rỗng. Với user, quote được phép rỗng. Với source thông thường chỉ cần trích đoạn tồn tại. Chưa chứng minh số, đơn vị và đối tượng trong câu được hỗ trợ. | Giữ kiểm tra cấu trúc tách khỏi kiểm tra nguồn. Cả hai phải qua khi duyệt. |
| `images/combined_editor_test.go` | Kiểm từng preservedFact có trong nguồn rồi bỏ metadata. Mảng rỗng hợp lệ cả khi nội dung hiển thị chứa phần trăm tự tạo. | Kiểm từ từng phát biểu hiển thị ngược về nguồn. Không dùng số lượng phần tử của mảng làm điểm tin cậy. |
| `frontend/src/features/generation/ContentReview.tsx` và `images/selection_hints.go` | Sửa chữ thường chuyển origin thành user và xóa quote. Trường origin do client gửi không đủ chứng minh dữ kiện. | Đối chiếu phía server với bản đầu vào, lưu liên kết bằng chứng theo phiên bản. Khi sửa, tính lại thay vì cho qua theo origin. |
| `images/content_editor.md`, `content_editor.go`, `editorial_focus.go` | Cùng hướng dẫn độ dài, nội dung cần bao phủ và cách viết mục tiêu. Một số schema yêu cầu tổng quan nghề trong khi người dùng có thể chỉ muốn một nhiệm vụ cụ thể. | Markdown sở hữu cách viết và thứ tự ưu tiên. Schema chỉ mô tả kiểu, enum, giới hạn bắt buộc. Code tính ngân sách một lần. Yêu cầu hẹp ưu tiên hơn mẫu tổng quan. |
| `promptpipeline/references/analysis-framework.md` | Có mục tiêu học tập và bảo toàn nguồn tốt. Đồng thời yêu cầu ba gợi ý thiết kế. | Tách các nguyên tắc chung thành một đoạn ngắn dùng chung cho prompt text. Giữ đề xuất thiết kế riêng của analyzer cũ đến khi chuyển hết caller. |
| `promptpipeline/references/structured-content-template.md` | Có quan hệ thông tin, content, textLabels, preservedFacts, visualDescription, textMode. Schema khác Guided. | Lấy nguyên tắc phân biệt nghĩa với chữ in. Guided giữ label và description. Không truyền cả hai schema hoặc in thêm content. |
| `promptpipeline/references/base-prompt.md` và `promptpipeline/guided.go` | Hai cách xuất prompt ảnh, có nguyên tắc trùng qua hai luồng. Có Contract thì compiler trả về guidedPrompt trước khi load base-prompt. | Dùng chung quy tắc bảo toàn chữ ở bước render, với bộ ghép riêng cho standard, minimal, none. Không ghép nguyên hai prompt. |
| `layouts/references/bento-grid.md` | Text Placement có “Minimal text, maximum visual”. Nhánh LayoutGuidance lấy phần này. GuidedLayout dùng Guided Structure và Guided Adaptation. | Với chữ đã duyệt, quy tắc mật độ chỉ điều chỉnh không gian và trang trí. Xử lý quá tải trước duyệt. Không cho phép layout bỏ chữ. |
| `promptpipeline/compiler.go` → withVisibleFacts | Trong standard, nếu ngôn ngữ khớp hoặc lang nguồn trống, compiler có thể bổ sung trích đoạn vào nhãn. Dùng tập số để xét trùng có thể bỏ qua hai số giống nhau thuộc hai nhóm. Guided hiện không chuyển quote thành preservedFacts. | Không đưa nguyên bằng chứng trở lại chữ đã duyệt. Các luồng khác phải đối chiếu bản chữ cuối trước khi render. |
| `promptpipeline/validation.go` | Analyzer cũ đối chiếu số theo section, yêu cầu bao phủ nguồn. Kiểm tra literal không xác minh đơn vị hoặc chủ thể. Cấm mọi số mới gây khó cho số tính từ dữ liệu đầu vào. | Tái sử dụng nhận diện số và trích đoạn, giữ chính sách khác nhau theo vai trò của số. |
| `layouts/guided.go`, `designplanner/planner.go`, `images/studio_dispatch.go` | hasMetric chỉ phục vụ xác định dạng trình bày. Audience, goal và một số gợi ý có thể xuất hiện ngoài khối chữ in. | Giữ số bố cục, tỷ lệ khung và mã màu ngoài kiểm tra dữ kiện. Ngăn metadata không đáng tin đi vào mô tả hình. |

## 3. Bằng chứng thực tế

- Brief40/B09-B và Brief20/B09-B có 40% và 20% dù người dùng chỉ yêu cầu mở đầu 60 giây. Combined10/B09 có 70% và 40% với preservedFacts rỗng. Nguyên nhân có thể kiểm soát được là thiếu kiểm tra phát biểu trước duyệt.
- 20/20 prompt Brief20 có yêu cầu in nguyên văn. Không prompt nào có “Minimal text” hay khối CORE PRINCIPLES của base-prompt. Không quy lỗi B09 cho Markdown layout.
- Diverse24/X06 tự tạo 35°C hôm nay. X19 giữ số nhưng đổi lượt mượn thành đầu sách. X17 tính đúng tỷ lệ nhưng suy diễn lý do. X18 cần phân biệt 15 điểm phần trăm và tăng tương đối 25%.
- Combined10 có 8/10 phản hồi hợp lệ. Trung bình chữ giảm 11,7% trên 8 cặp, nhưng B06 để đối chiếu cụ thể ở visualMeaning, B10 mất bước học thử. Không coi metadata là phần người xem đã đọc.

## 4. Chính sách đã triển khai trong Guided

Các phần 1–3 mô tả mốc trước thay đổi. Số liệu chưa đối chiếu được chỉ gây cảnh báo. Không yêu cầu bấm xác nhận, không đổi chữ và không phát sinh lượt gọi Gemini bổ sung.

| Mốc | Xử lý |
|---|---|
| P0.1–2 | Dùng lại bản nháp cũ và kiểm tra tỷ lệ, tiền, số đếm và một số đơn vị đo. Đối chiếu với prompt và nguồn đã lưu. Đối tượng và mục tiêu chỉ hỗ trợ nhận diện thời lượng hoặc tuổi. |
| P0.3–4 | So khớp giá trị kèm đơn vị. Tính tỷ lệ có mẫu số tường minh, chênh lệch điểm phần trăm, thay đổi tương đối và chênh lệch tháng liền kề theo mẫu hỗ trợ. |
| P0.5 | Tính lại khi trả bản nháp, gồm nhập, sửa, mở lại và duyệt. Bỏ qua phần loại khỏi ảnh. Không dựa vào origin do client gửi. |
| P0.6 | Tóm tắt tại màn hình duyệt và chỉ rõ trường có số cần đối chiếu. Vẫn cho duyệt và giữ nguyên chữ. |
| P0.7 | Vẫn cho tạo ảnh với bản đã duyệt có cảnh báo. Kiểm tra phiên bản, quyền và chế độ trích nguyên văn vẫn hoạt động. Không đưa cảnh báo vào prompt ảnh. |

Ví dụ trường bổ sung trong phản hồi HTTP 200 của B09

```json
{"quantityWarnings":[{"path":"sections[1].items[0].description","value":"70%"},{"path":"sections[1].items[0].description","value":"40%"}]}
```

## 5. Phân chia trách nhiệm

- P1. content-principles.md tập hợp mục tiêu người đọc, quan hệ và nguyên tắc dùng nguồn từ analysis-framework và structured-content-template. Mỗi luồng giữ schema riêng. Guided dùng content_editor.md và một lượt Gemini khi tạo nháp. Nhập nguyên văn bỏ qua Gemini.
- P2. base-prompt.md sở hữu quy tắc in chữ dùng chung. Best For dùng cho gợi ý. Guided Structure, Guided Adaptation và nhận diện style tiếp tục lấy từ Markdown. Chỉ dẫn bố cục không được bỏ nội dung đã duyệt hoặc tạo số liệu mới. Quick và Poster không có bước duyệt số liệu mới.
- P3. Khi có dữ liệu cục bộ, đặt `QUALITY_EVIDENCE=1` và chạy `go -C backend test -tags quality_eval ./internal/images -run ^TestQuantityReplay$ -count=1`. Các benchmark dùng dữ liệu cục bộ hoặc API bên ngoài đều cần tag `quality_eval`. Kiểm thử cảnh báo và duyệt bản nháp vẫn thuộc bộ test mặc định. Đã chạy lại 68 bản lịch sử. 14 bản cần xem, gồm đủ bốn tỷ lệ ở hai bản B09. Đây không phải số bản sai. Bộ mới có 13/14 phản hồi, B09 timeout. B08 thêm ba tỷ lệ không có nguồn. E01 thiếu số tuyệt đối trong chữ hiển thị. E04 cho dàn ý thay vì lời mở đầu. Mở output/quality/content-only/Evidence/index.html để đối chiếu.

Giới hạn. So khớp theo giá trị và đơn vị trên toàn đầu vào chưa đủ để xác minh chủ thể, dấu, thời điểm hoặc phát biểu viết bằng chữ. Có thể cảnh báo thừa khi mẫu số chỉ được ngầm hiểu như X17 hoặc thời lượng chỉ là gợi ý. Không có cảnh báo không có nghĩa dữ kiện đúng. Kiểm thử Chrome dùng ảnh mô phỏng, chưa đánh giá khả năng vẽ đúng chữ của model ảnh.
