# InfoCraft · Content-first Generation

**Trạng thái** · Spec v2 · Quick và Guided đã được tích hợp cục bộ vào `feat/content-analysis` tại `6365346`. [Ma trận Task 10](../implementation/content-first-regression-matrix.md) đã ghi kết quả Studio, API, compiler và cặp ảnh thật RM-03. Một số ca còn thiếu bằng chứng theo từng lớp.

**Phạm vi** · Studio trên web, Artifact trong Project, 10 Task của backlog Content-first Generation
**Baseline** · `main` tại `35c4e69` (PR #88). [Prototype tích hợp](../implementation/content-analysis-prototype.html) dùng fixture cục bộ.

## Problem Statement

Khi nhập “Câu lạc bộ Real Madrid”, người dùng có thể nhận được ảnh đúng Style cắt giấy nhưng ba card cuối chỉ có nhãn, trong đó “Thủ đô Madrid” lặp lại phần giới thiệu. Người dùng chỉ phát hiện vấn đề sau khi đã chờ và trả phí tạo ảnh. Một ảnh mẫu chưa cho biết ý bị thiếu từ Source, khi chuẩn bị prompt hay khi model vẽ chữ.

Task 01 cho phép lưu Outline trước khi chọn Direction trong Article Planning. Studio trên main tách bước nhập prompt, chọn Design và Review. Người dùng khó biết lúc nào hệ thống bổ sung kiến thức, khi nào cần duyệt lại và nút nào phát sinh phí tạo ảnh.

Người dùng cần biết **ảnh dự kiến sẽ ghi gì, dữ kiện nào có nguồn và mỗi trang sẽ chứa những ý nào** trước khi chọn cách trình bày. Người chỉ muốn tạo nhanh vẫn cần đi từ prompt đến một ảnh mà không phải duyệt Outline.

## Kiến trúc để review

**Quyết định** · Quick gửi prompt đang hiển thị tới image provider sau khi ghép hướng dẫn thiết kế tại backend. Guided chuẩn bị và duyệt nội dung trước khi dựng ảnh. Hai mode chia sẻ catalog, Settings và hạ tầng image job. Mỗi mode có nguồn nội dung riêng.

| Điểm so sánh | main · Studio thông thường | v2 · Quick Generate | v2 · Guided Generate |
|---|---|---|---|
| Nguồn cho image prompt | Structured Content do Design Analysis tạo | Prompt tại lần xác nhận, gồm Enhance nếu đã áp dụng | Approved Content Snapshot theo ID, hash và Page ID |
| Gemini text | Suggest hoặc Generate khi cache miss | Chỉ Enhance và Suggest do user bấm | Analyse, Enrichment theo Decision và Suggest theo Snapshot khi cần |
| Validation | Input, Analysis, Structured Content, Compiler | Input, selection, quyền, billing và giới hạn provider | Thêm Evidence, coverage, copy budget, version và approval |
| Khi text provider lỗi | Suggest có fallback, Generate có thể fail ở worker | Giữ prompt và Manual Selection. Generate độc lập | Giữ Draft và cho retry. Không tự đổi mode |
| Đầu ra | Một ảnh, Batch riêng qua Planning | Một ảnh | Single hoặc Batch 2–5 trang |

### A. Baseline trên main

[main tại 35c4e69](https://github.com/hoanghaitapcode/AI-Agent-for-infographic-generation/tree/35c4e69ca6bf2fb22b60acd1b12c0cff39ea5e42) đã có Content Draft trước Direction. Đây là kiến trúc trước khi tách hai mode.

```mermaid
flowchart LR
  P[Studio Prompt] -->|Suggest Design| S[SuggestDesign]
  P -->|Generate với locale| J[Reserve job → Worker]
  S --> C{DesignCache.Resolve}
  J --> C
  C -->|Hit| V[Validated Design]
  C -->|Miss| A[Gemini Design Analysis]
  A -->|ValidateDesign| V
  V -->|Suggest| R[Recommendations]
  V -->|Generate| T[Structured Content + Preserved Facts]
  T --> K[CompilePrompt] --> I[Image provider]
  A -->|Lỗi khi Suggest| F[Local fallback nếu phù hợp]
  A -->|Lỗi khi Generate| X[Job failed trước image call]
```

- Studio gửi locale cả khi chọn Design thủ công. Job có thể đã trả HTTP 202 trước khi Analysis lỗi. Cache theo owner, Project, input đã chuẩn hóa và schema, TTL 24 giờ. Cache hit vẫn kiểm tra Design. Có 3 gợi ý trên UI chưa chứng minh Analysis thành công.
- Planning trên main đi riêng qua Source → Brief → Analysis → Outline. Có thể lưu Draft thiếu Direction. Approve và Batch legacy vẫn cần Direction. Approved Design, Image Edit, Background và MCP Illustration có đường xử lý riêng.
- Điểm đối chiếu trên main gồm [image worker preparation](https://github.com/hoanghaitapcode/AI-Agent-for-infographic-generation/blob/35c4e69/backend/internal/images/design.go), [cache](https://github.com/hoanghaitapcode/AI-Agent-for-infographic-generation/blob/35c4e69/backend/internal/promptpipeline/design_cache.go) và [validation](https://github.com/hoanghaitapcode/AI-Agent-for-infographic-generation/blob/35c4e69/backend/internal/promptpipeline/validation.go).

### B. Quick Generate trên feat/content-analysis

```mermaid
flowchart TD
  P[Prompt hiện tại] -->|Bấm Enhance| E[Gemini text → đề xuất sửa]
  E -->|Hiển thị, có thể Undo| P
  P -->|Bấm Suggest| S{Suggestion cache}
  S -->|Miss| T[Gemini text → recommendations]
  S -->|Hit| R[Layout + Variant + Style + Reason]
  T -->|Hợp lệ| R
  T -->|Lỗi| F[Local fallback hoặc Manual Selection]
  R -->|User chọn| D[Design và Settings]
  F --> D
  P -->|Chọn tay hoặc mặc định| D
  D -->|Xác nhận giá và payer| J[Freeze input → Single job]
  J --> K[CompileQuickPrompt cục bộ]
  K -->|Hợp lệ| I[Image provider → Preview → Apply]
```

**Invariant** · Từ Generate đến dispatch có **0 text call**, kể cả cache lạnh, provider lỗi, retry, reload hoặc prompt mơ hồ. Quy tắc này áp dụng cho Gemini text. Nếu user chọn Gemini Image qua BYOK thì một image request vẫn được gửi theo payer đã xác nhận.

- Suggest đọc prompt và locale. Chỉ trả ba tổ hợp khác nhau với Variant hợp lệ nếu có, Style và Reason, có thể kèm fallback và ID tương thích. Cache schema 3 chỉ lưu recommendations và cờ fallback. Generate không gửi hay tra cứu analysisId của Suggest. Client cũ vẫn có thể gửi ID hợp lệ.
- Worker lấy prompt từ job, ghép Quick Base Prompt + Layout/Variant Markdown + Text Placement + Style Markdown + Aspect Ratio và ngôn ngữ. Không inject nội dung Guided, gợi ý chưa chọn hay Reason. Ưu tiên outputLanguage rồi yêu cầu ngôn ngữ trong prompt, nếu thiếu thì theo ngôn ngữ của prompt. Giữ yêu cầu không chữ. sourceOnly ở API chỉ thêm ràng buộc cho image model.
- Vẫn kiểm tra prompt tối đa 10.000 ký tự, có chữ cái, không có credential, selection, quyền, revision, provider, billing, idempotency và kích thước sau compile. Không áp schema Structured Content, Numeric Literal hay Preserved Facts cho prompt gốc. Request không hợp lệ dừng trước provider.
- Ví dụ “Bóng đá” đi thẳng đến một image job. “Real Madrid” không tự nhận thêm năm thành lập hay danh hiệu từ text model. Image model quyết định cách trình bày. Quick không bảo đảm tính chính xác của chữ hoặc dữ kiện như một bản đã review.
- Code review theo [Studio](../../frontend/src/features/generation/GenerationPage.tsx) → [worker preparation](../../backend/internal/images/design.go) → [Quick Compiler](../../backend/internal/promptpipeline/quick.go). [Suggest](../../backend/internal/promptpipeline/suggestions.go) là đường riêng.

### C. Guided Generate theo Spec v2

```mermaid
flowchart TD
  U[Prompt + Source + overrides] -->|Bấm Analyse| A[Gemini Analysis → Brief và Evaluation]
  A -->|Clarify| U
  A -->|Proceed hoặc Source-only| C[Structured Content và Page Plan]
  A -->|Enrich| E[Ý bổ sung có provenance] --> C
  C --> R[Review → Save Draft]
  R -->|Sửa| R
  R -->|Approve| V[Snapshot ID + hash]
  V --> D[Suggest theo Snapshot hoặc chọn tay]
  D --> K[Settings + payer → CompilePrompt theo Page ID]
  K --> B[Single hoặc Batch → Apply riêng]
```

**Hiện trạng tại `0db1428`** · Task 02–04 cung cấp Analyse, Evaluation, candidate và Save/Load. Khi thay Draft, Studio chỉ gắn candidate mới sau khi chuẩn bị thành công. Task 05–07 đã có Review, Approve trước Design và Suggest theo Snapshot. Người dùng cũng có thể chọn Design thủ công.

Task 08 dùng chung [route generation-batches](../../frontend/src/features/generation/planning/batch/api.ts) cho Guided Single và Batch. Một trang tạo một job trong Batch. Studio gửi ID bản duyệt, hash, version, Design, settings và payer tường minh. Compiler lấy chữ theo Page ID từ Snapshot, không chạy lại Analysis. Studio khôi phục polling và cho Apply từng trang.

- [Form tạo ảnh](../../frontend/src/features/generation/planning/batch/BatchStartForm.tsx) cho chọn 1:1, 3:2 hoặc 2:3 với Single hỗ trợ chỉnh tay, resolution 1k và quality low, medium hoặc high. Nhiều trang khóa ở 2:3, 1k, low. Riêng Gemini dùng 2:3 với resolution và quality do provider quản lý (`auto`) cho cả hai trường hợp. Tỉ lệ 4:5 chỉ dùng cho SVG Preview trong Guided.
- Với nguồn phí platform, Guided giữ nguyên `providerMode` khi xử lý lại yêu cầu, giữ chỗ và gửi job. Khi triển khai, cập nhật worker và coordinator trước API. Hành vi này chưa được kiểm thử hồi quy.

## Solution

Trong **Tạo nội dung**, dùng chung Prompt Input và Enhance tùy chọn. Hai mode **Tạo nhanh** và **Duyệt nội dung trước** có thể chuyển qua lại. Quick là mặc định cho phiên mới. Chọn mode chỉ đổi UI. Chỉ nút cuối có số ảnh và chi phí mới được phép gửi yêu cầu tạo ảnh.

| Mode | Hành vi | Xác nhận tạo ảnh |
|---|---|---|
| **Quick Generate** | Chọn Layout, Variant nếu có, Style và Settings ngay tại Studio. Suggest tùy chọn. | **Tạo 1 ảnh** với chi phí hoặc thông báo BYOK, không cần Approve. |
| **Guided Generate** | Bấm Analyse một lần, chỉnh Brief và Outline cùng màn hình, Approve rồi chọn Design và Settings. | **Tạo N ảnh** từ đúng Snapshot. Một ảnh dùng Single, 2–5 ảnh dùng Batch. |

```mermaid
flowchart TD
  P[Prompt] --> M{Mode}
  M -->|Quick| Q[Manual Selection hoặc Suggest từ Prompt]
  Q --> K[Settings và chi phí]
  K -->|Tạo 1 ảnh| S[Quick Compiler → Single]
  M -->|Guided| A[Analyse và Evaluate]
  A -->|Clarify| P
  A -->|Extract hoặc Enrich| R[Brief và Outline cùng màn hình]
  R -->|Save Draft và sửa tiếp| R
  R -->|Approve| D[Snapshot và Design Suggestions]
  D --> G[Chọn Design và Settings]
  G -->|Tạo N ảnh| B[Single hoặc Batch]
  S --> V[Preview kết quả và Apply từng ảnh]
  B --> V
```

### Quick Generate

- Giữ Suggest và Manual Selection như Studio hiện tại. Suggest lấy prompt hiện tại, tách biệt với Brief của Guided. Không bấm Suggest vẫn tạo được ảnh. Chọn gợi ý cập nhật tổ hợp Design, giữ nguyên Prompt, Aspect Ratio, Resolution, Quality và billing.
- Freeze prompt và lựa chọn hiện tại khi Generate. Compile trực tiếp, không gọi Evaluation, Enrichment, Structured Content hoặc Analysis Cache.
- Quick không dùng nội dung từ Guided Snapshot. Khi quay lại Guided, hiển thị Draft gốc và báo nếu prompt hiện tại đã khác. Chỉ thay Draft khi user xác nhận Analyse lại.

### Guided Generate

1. **Analyse** tự xác định loại input, Audience, Goal và mức độ đầy đủ. Trả Brief, Main Message, Outline và đề xuất chia trang trong một lần thao tác. Nếu chưa xác định được chủ đề thì yêu cầu làm rõ trước.
2. **Content Review** hiển thị chữ dự kiến lên từng ảnh. Người dùng sửa trực tiếp, đối chiếu Evidence, thêm hoặc chuyển Section, lưu rồi quay lại sau.
3. **Approve** khóa đúng bản vừa xem. Studio xác nhận “Đã duyệt nội dung” rồi tải Design Suggestions. Nếu có đủ lựa chọn, hiển thị “Có 3 phương án thiết kế phù hợp”.
4. **Design** cho chọn một tổ hợp Layout, Variant nếu có và Style, kèm lý do. Người dùng có thể tự chọn từ catalog. Ảnh mẫu minh họa Style, không cam kết ảnh cuối giống hệt.
5. **Generate** hiển thị Aspect Ratio, Resolution, Quality, nguồn phí và chi phí ước tính. Một trang tạo Single, từ hai đến năm trang tạo Batch. Người dùng Preview, Download hoặc Apply riêng từng kết quả.

### Ví dụ Guided Generate

Với prompt Real Madrid, AI có thể đề xuất Audience là người mới tìm hiểu bóng đá và Goal là giới thiệu tổng quan. Nếu Source không có tên sân, Studio có thể đề nghị bổ sung dữ kiện đó. Khi người dùng thêm đoạn nguồn chứa tên sân, một Section có thể hiển thị Heading “Sân nhà” cùng tên sân trích từ Source. Người dùng có thể sửa câu đó hoặc bỏ Section trước khi duyệt. Đổi từ Paper Cut sang Watercolor sau khi duyệt phải giữ nguyên phần chữ đã chọn.

## User Stories

1. Là người tạo infographic, tôi muốn chuyển giữa Quick và Guided mà không mất prompt, cấu hình Quick hoặc Guided Draft, và biết chính xác thao tác nào phát sinh phí tạo ảnh.
2. Là người đã có prompt hoàn chỉnh, tôi muốn bỏ qua Enhance để giữ nguyên yêu cầu của mình.
3. Là người chỉ có một topic, tôi muốn xem AI hiểu chủ đề và người đọc như thế nào để biết cần bổ sung thông tin gì.
4. Là người đã ghi Audience và Goal trong prompt, tôi muốn Studio nhận ra các yêu cầu đó để không phải nhập lại.
5. Là người viết cho nhiều nhóm độc giả, tôi muốn override Audience hoặc Goal để điều chỉnh cách diễn đạt mà vẫn giữ những câu tôi đã sửa.
6. Là người sử dụng bài viết có sẵn, tôi muốn xem Main Message và những ý chính để phát hiện điều AI hiểu sai.
7. Là người cần bảo toàn số liệu, tôi muốn truy được từng Must-Keep về đúng đoạn nguồn để kiểm tra giá trị, đơn vị và ngữ cảnh.
8. Là người có nguồn bổ sung, tôi muốn chọn các ý mới đưa vào Draft để tránh lặp lại hoặc đưa vào thông tin ngoài ý muốn.
9. Là người tạo nội dung, tôi muốn đọc nguyên văn Title, Heading, Text Labels và Dialogues để biết ảnh dự kiến chứa chữ gì.
10. Là người dùng bài viết dài, tôi muốn biết lý do chia trang và sửa Page Count để kiểm soát độ dài Series.
11. Là người chỉnh Outline, tôi muốn thêm, xóa, sắp xếp và chuyển Section bằng chuột hoặc bàn phím để tổ chức lại nội dung.
12. Là người chỉnh dữ kiện, tôi muốn phân biệt ý thiếu Source với ý đã bị xóa khỏi Draft để giải quyết đúng vấn đề.
13. Là người làm việc nhiều phiên, tôi muốn mở lại Draft đã lưu để tiếp tục đúng trang và đúng nội dung.
14. Là người đang chỉnh thủ công, tôi muốn xem bản AI đề xuất lại trước khi thay thế Draft để không mất công việc.
15. Là người duyệt, tôi muốn xác nhận đúng version đã xem để tránh dùng nội dung cũ từ tab khác.
16. Là người đã duyệt, tôi muốn so sánh ba Design có lý do phù hợp với Content để lựa chọn trước khi trả phí tạo ảnh.
17. Là người có ý tưởng riêng, tôi muốn chọn Layout, Variant và Style ngoài danh sách gợi ý để tự quyết định Design.
18. Là người thay đổi Style, tôi muốn giữ nguyên câu chữ và thứ tự trang để không phải Approve lại.
19. Là người sửa Content sau Approve, tôi muốn biết bản nào cần duyệt lại để không Generate nhầm bản cũ.
20. Là người dùng BYOK hoặc on-demand, tôi muốn biết provider, nguồn phí và số ảnh trước khi xác nhận để kiểm soát chi phí.
21. Là người tạo Series, tôi muốn tải lại trang và theo dõi từng job để xử lý trang lỗi mà không tạo trùng các trang đã thành công.
22. Là người dùng Editor, tôi muốn Preview và Apply từng trang để giữ nguyên thiết kế nguồn cho đến khi quyết định sử dụng kết quả.
23. Là người đang có Guided Draft, tôi muốn Quick Generate một ảnh độc lập để thử ý tưởng mà không thay đổi bản đang sửa.
24. Là người có Project cũ, tôi muốn tiếp tục mở Outline, Batch và kết quả đã lưu để không phải chạy Analysis lại.
25. Là người đánh giá chất lượng, tôi muốn đối chiếu bản duyệt, request và ảnh để xác định bước xuất hiện sai lệch.
26. Là người nhập Topic ngắn, tôi muốn thấy phần AI bổ sung và có thể bỏ từng ý trước khi duyệt.
27. Là người chọn Design, tôi muốn so sánh cùng một nội dung mẫu theo Layout và Style trước khi dùng image provider.
28. Là người muốn giữ nguyên Source, tôi muốn giới hạn nội dung theo nguồn ngay cả khi AI đánh giá bài còn thiếu ý.
## Implementation Decisions

### 1. Một flow trong Studio, hai cách bắt đầu

- Dùng lại Article Planning, Outline Editor, Prompt Compiler và Image Generation. Giữ navigation của Project, Artifact, Lớp chữ, theme và locale hiện có. Trên màn hình hẹp, xếp các bước theo chiều dọc. Action và lỗi gắn với bước đang xử lý.
- Studio đọc capability của Artifact. Khi Planning chưa khả dụng, Quick Generate vẫn dùng được nếu image capability cho phép. Phân biệt đang tải, không hỗ trợ và lỗi tải có thể retry. Giữ đường mở dữ liệu Planning cũ và quyền đọc theo capability.
- Một thao tác Analyse có thể điều phối nhiều job nội bộ. Trên UI chỉ có một tiến trình và kết quả cuối là Content Draft. Không buộc người dùng chọn Direction ở giữa. Phân tích có thể dùng text provider. Analyse, Save, Approve và Suggest đều không được gọi image provider.
- Prompt Input của Studio giữ giới hạn 10.000 ký tự. Khi thêm bài dài qua Source của Planning, dùng giới hạn riêng của Source, hiện tối đa 50.000 ký tự. Hiển thị lỗi nếu vượt giới hạn, không âm thầm cắt văn bản hay gộp cả Source vào Prompt Input.

#### Auto Save và chuyển mode

- Baseline dùng debounce 600 ms cho Prompt, Layout, Variant và Style. [Auto Save của Studio v2](../../frontend/src/features/generation/useStudioSave.ts) dùng 2 giây. Yêu cầu flush khi blur, chuyển Artifact hoặc Generate. Không gọi Analysis hay image provider khi gõ. Các thay đổi liên tiếp chỉ ghi bản mới nhất.
- Tách state theo owner, Project, Artifact và mode. Lưu Settings hợp lệ riêng cho Quick. Không lưu API key vào Draft. Khi khôi phục phải kiểm tra lại capability và billing. Chuyển mode không xóa Draft, không tự đổi payer.
- Serialize các lần ghi và so sánh với bản server đã xác nhận. Nếu Undo về A trong lúc ghi B, sau khi B thành công phải đưa server về A. Nếu đã lưu đúng version thì Generate không gửi PATCH trùng. Bỏ trạng thái busy sau lỗi, giữ thay đổi để retry và cảnh báo khi rời màn hình.
- Save Draft là thao tác lưu Outline có version riêng. Auto Save không thay thế Approve. Không đưa bản chưa lưu hoặc khác hash vào Guided Generate.
### 2. Content Draft của Guided và API contract

Dùng Outline làm bản lưu cho Content Draft. Tách điều kiện phải có Direction khỏi việc tạo, đọc, sửa và duyệt Draft mới. Không điền một Direction giả để qua validation. Dùng contract có version để phân biệt dữ liệu mới và Outline cũ có Direction, Style hoặc Palette. Đọc dữ liệu cũ không tự biến đổi hoặc duyệt lại nội dung.

| Operation | Input chính | Kết quả và hiệu ứng quan sát được |
|---|---|---|
| Analyse | Project, Artifact, prompt hiệu lực, Source nếu có, sourceOnly, locale, ngôn ngữ đầu ra, Brief override, workspace version và idempotency key | Trả job ID để theo dõi. Khi hoàn tất, trả hoặc cho tải candidate Draft cùng issues và thông tin nguồn. Candidate cũ không tự thay Draft đang sửa. |
| Save Draft | Parent Outline hoặc candidate hợp lệ, toàn bộ nội dung đã sửa, base workspace version, idempotency key | Lưu một revision, trả Outline ID, content hash, workspace version và issues. Gỡ approval đang hoạt động khi Content thay đổi. |
| Load | Project, Artifact và session hiện tại | Khôi phục Draft, active approval, trạng thái job hoặc Batch và capability tương ứng. |
| Approve | Outline ID đã lưu, content hash đã review, base workspace version, idempotency key | Backend xác thực và tạo Approved Content Snapshot bất biến, trả ID cùng version mới. Chưa thay đổi Document. |
| Suggest · Quick | Prompt hiệu lực, locale, tùy chọn outputLanguage và sourceOnly. Studio kiểm tra input revision, server dùng catalog | Tổ hợp hợp lệ và Reason. Không cần Snapshot. Hủy hiệu lực khi input đổi, không ghi đè lựa chọn thủ công mới hơn. |
| Suggest · Guided | Approved Snapshot ID, hash, locale và catalog | Chỉ áp dụng kết quả khớp bản đang xem. Không sửa chữ đã duyệt. |
| Generate | Mode, Design, settings, billing và idempotency key. Guided gửi thêm Approved Snapshot ID và hash. Quick dùng prompt hiện tại và sourceOnly. | Backend xác thực lại capability, scope và version. Trả một job ID hoặc Batch ID và liên kết Page ID với job tương ứng. |

### 3. Guided · Dữ liệu người dùng nhận sau Analyse

| Nhóm | Nội dung | Quy tắc hiển thị và chỉnh sửa |
|---|---|---|
| Brief | Topic, Audience, Goal, Language, Main Message | Hiện giá trị đề xuất và cho sửa. Main Message định hướng nội dung, chỉ xuất hiện trên ảnh khi nằm trong phần chữ được duyệt. |
| Page Plan | Suggested Page Count, lý do, Page Count đã chọn | Cho chọn 1–5 trang. Đổi số trang phải xem lại phân bổ trước khi thay bản đã chỉnh. |
| Pages | Page ID ổn định, thứ tự, Title, Sections | Title của mỗi trang là chữ dự kiến in trên ảnh đó. Với Single chỉ có một Title. |
| Sections | Section ID ổn định, Heading, Text Labels, Dialogues, thứ tự | Một bản chữ có thể sửa. Preview chữ và Prompt Compiler đọc cùng bản. Không bắt người dùng đồng bộ hai trường có cùng ý nghĩa. |
| Must-Keep | Information Unit, Preserved Facts, Evidence, liên kết Page và Section, trạng thái coverage | Hiển thị nguồn khi mở chi tiết và chỉ ra vị trí đang dùng hoặc đang thiếu. |
| Internal Metadata | Source và Brief revision, Analysis ID, origin, Content Type, Complexity, visualDescription, issues | Ẩn chỉ dẫn vẽ khỏi phần chữ. Hiển thị vấn đề có thể xử lý tại đúng field, Section hoặc Page. |

### 4. Guided · Content Sufficiency Evaluation, Adaptive Enrichment và Auto Pagination

- Mỗi field của Brief có một giá trị hiệu lực. Thứ tự ưu tiên là lựa chọn rõ ràng của user, yêu cầu nêu trong prompt, rồi AI inference. Không nối Audience hay Goal lặp vào prompt. Nếu AI không suy luận chắc chắn, cho user sửa đề xuất. Dùng các Goal được backend hỗ trợ.
- Phân biệt topic-only, source-based và input mơ hồ. Đánh giá theo mức rõ của Topic, Coverage, Information Density, Goal, Audience, Fact Availability và Redundancy. Ưu tiên ý nghĩa và yêu cầu cụ thể. Không dùng độ dài prompt làm ngưỡng duy nhất.
- Analysis trả `inputType`, `decision`, `reason`, `missingAspects`, `sourceOnly` và nguồn của từng field. Evaluation có thể nằm trong cùng text call với Analysis. Chưa ấn định số call. Source-only có hiệu lực khi user chọn giới hạn hoặc ghi rõ trong prompt.

| Decision | Khi nào | Hành vi |
|---|---|---|
| Proceed | Đủ ý cho Goal, kể cả quy trình chỉ có ba bước | Extract, khử trùng lặp và Structure. Không tự mở rộng nội dung. |
| Enrich | Chủ đề rõ, thiếu ý để truyền tải và được phép bổ sung | Chỉ bổ sung khía cạnh còn thiếu. Guided hiển thị từng ý để sửa hoặc bỏ. |
| Clarify | Không biết user muốn trình bày chủ đề nào, hoặc thiếu dữ kiện bắt buộc không thể suy luận | Giữ prompt và options, hỏi cụ thể phần thiếu. Dừng trước image provider. |
| Source-only | Chỉ thị giới hạn nguồn có ưu tiên trên Enrich | Giữ bản ngắn, chỉ dùng Source. Nếu thiếu Must-Keep thì báo thiếu và xin thêm nguồn. |

**Ví dụ** · “Câu lạc bộ Real Madrid” có thể đề xuất phần giới thiệu về môn thể thao và bản sắc đội bóng. “Đăng ký → Xác thực → Đăng nhập” đủ cho quy trình ba bước. “Bóng đá” cần hỏi rõ chủ đề khi chưa biết user muốn giới thiệu luật, câu lạc bộ hay giải đấu.
- Tách `source`, `ai_enriched` và `user_edited`. Source có Evidence trỏ về đoạn gốc. Ý do AI thêm chỉ là đề xuất, không tự trở thành Preserved Fact hoặc Verified Source. Khi sửa tay giữ liên kết nguồn gốc nếu có, không xác nhận câu mới đã khớp. Không tự thêm số liệu, ngày, kỷ lục, trích dẫn hoặc thông tin thời sự thiếu căn cứ. Evaluation không kiểm chứng sự thật.
- Với Source bổ sung, hiển thị ý mới cùng Evidence để chọn trước khi merge. Ưu tiên Source nếu mâu thuẫn với AI. Gộp ý trùng, giữ phần sửa tay và không phục hồi ý đã bỏ. Nếu không đủ căn cứ cho một ý tùy chọn, bỏ ý đó hoặc hỏi người dùng. Khi Enrichment bắt buộc thất bại, giữ input và cho retry, không gửi ảnh.
- Lưu lý do và provenance trong Draft. Prompt Compiler chỉ lấy chữ được chọn, không in badge, câu hỏi hoặc hướng dẫn. Guided không chạy lại Evaluation hoặc Enrichment sau Approve.
- Auto Pagination ưu tiên các nhóm ý liên quan, thứ tự kể chuyện và độ dài phần chữ trước khi chọn Layout. Giữ số, đơn vị, đối tượng và điều kiện so sánh cùng nhau. Đề xuất 1–5 trang và nêu lý do. Tôn trọng lựa chọn thủ công trong giới hạn. Nếu không đủ chỗ, chỉ ra trang cần rút gọn hoặc chia lại.
- Áp dụng copy budget của Outline và giới hạn của từng provider tại bước tương ứng. Không bỏ dữ kiện để vừa prompt. Khi đổi Design làm vượt giới hạn, giữ nguyên Snapshot và cho đổi Design hoặc quay lại sửa Content.
- Với text mode standard, ưu tiên các Section có thông tin riêng. Minimal giảm số nhãn theo yêu cầu. None chỉ áp dụng khi user yêu cầu không có chữ. Không để Style tự tắt chữ. Nếu yêu cầu không chữ xung đột với Must-Keep cần in nguyên văn, yêu cầu user giải quyết trước Approve.

### 5. Review, version và quyền chỉnh sửa

| Hành động | Trạng thái sau thao tác | Phần phải giữ |
|---|---|---|
| Sửa Audience hoặc Goal trong Review | Draft thay đổi. Cho giữ nguyên chữ hoặc chủ động yêu cầu AI đề xuất lại. | Bản chỉnh tay còn nguyên cho đến khi user chọn nhận bản mới. |
| Đổi Source, prompt hoặc ngôn ngữ | Tách input mới khỏi kết quả cũ. Cảnh báo nếu có thay đổi chưa lưu. | Giữ bản trước để user đối chiếu. Bỏ qua response đến trễ không đúng phiên. |
| Thêm, xóa, chuyển hoặc reorder Section | Tính lại coverage và copy budget. Có điều khiển bằng bàn phím. | Giữ ID qua thao tác di chuyển và giữ nguyên dữ kiện gắn với Section. |
| Save rồi reload | Khôi phục bản lưu mới nhất. | Không làm mất câu đã sửa hoặc tự gọi lại AI. Cảnh báo khi rời form còn thay đổi chưa lưu. |
| Sửa Content hoặc Brief sau Approve | Tạo Draft kế tiếp. Ngừng dùng approval và recommendation cũ cho lần Generate mới. | Snapshot cũ và job đã gửi không bị sửa. |
| Đổi Layout, Variant, Style hoặc Generation Settings | Giữ nguyên approval, tính lại khả năng hỗ trợ và chi phí. | Không thay Title, các nhãn, số trang, thứ tự hay Evidence. |
| Quick Generate khi có Guided Draft | Tạo một lần Generate riêng. | Không lấy snapshot cũ thay prompt mới và không ghi đè Guided Draft. |

- Lưu được Draft còn thiếu coverage để làm tiếp. Chặn Approve nếu cấu trúc hoặc reference sai, mất ý bắt buộc, vượt giới hạn hoặc còn cảnh báo cần xác nhận. Nếu Must-Keep Note chưa có nguồn, cho thêm Source, sửa yêu cầu hoặc xác nhận rõ phần tự cung cấp theo quy tắc Planning. Không mô tả nội dung đó là đã được Source xác minh.
- Bản còn chỉnh sửa phải được lưu và hiển thị đúng version trước khi Approve. Backend kiểm tra owner, Project, Artifact, parent, hash và workspace version trong cùng transaction. Dùng lại Approved Outline làm Content Snapshot. Mọi thay đổi nội dung cần approval mới. Đổi Design nằm ngoài content hash.
- Cache tách theo owner, Project, Artifact, prompt, Source revision, Brief override, sourceOnly, ngôn ngữ và version logic. Quick Suggest theo input và catalog. Guided Suggest theo Snapshot và catalog. Không dùng Analysis Cache thay cho approval. Cache hết hạn không thay Snapshot.

### 6. Design Suggestions và Generate

- Quick Suggest do user yêu cầu, dựa trên prompt. Guided Suggest sau Approve dựa trên Snapshot. Hai mode dùng chung catalog, validation và Manual Selection. Không tự thay lựa chọn đã chỉnh tay khi response về muộn.
- **Design Preview** ghép Layout Template và Style Tokens bằng SVG cục bộ. Dùng một nội dung cố định cho mọi tổ hợp, ghi rõ độc lập với prompt và kết quả AI. Chỉ hiển thị Variant có hỗ trợ. Đổi Design hoặc tỉ lệ cập nhật mẫu mà không tạo job hay đổi Snapshot. Chọn ô trong bảng so sánh chỉ cập nhật Design. Nếu thiếu SVG, hiển thị thông tin preset và cho chọn tiếp.
- Prototype minh họa Bento Grid, Hub & Spoke, Linear Progression (Process) × Paper Cut, Blueprint, Chalkboard ở 1:1, 4:5, 9:16 và 16:9. Ba Layout × ba Style là phạm vi thử nghiệm. Catalog production không thu hẹp theo số mẫu. **Result Preview** chỉ xuất hiện khi có output. Không cho Apply mẫu SVG như ảnh kết quả.
- Thông thường trả 3 tổ hợp khác nhau theo Layout, Variant và Style. Mỗi Variant phải thuộc Layout. Kiểm tra điều kiện nội dung, ví dụ không ép dữ liệu thiếu mốc thời gian vào Timeline. Nếu ít hơn 3 tổ hợp hợp lệ, hiển thị đúng số có sẵn, không nhân bản. Khi lỗi vẫn có Manual Selection và retry.
- Một Design áp dụng cho cả Series. Preview dùng preset cục bộ. Khi bấm Generate, đóng băng Design, Generation Settings, provider và billing của lần gửi cùng ID bản duyệt. Prompt Compiler kết hợp bản duyệt với Layout, Variant, Text Placement và Style theo hướng additive. Không gọi Gemini Analysis hoặc tự bổ sung chữ sau Approve.
- Mỗi chữ dự kiến in phải xuất phát từ bản review, kể cả nhãn sinh từ Preserved Facts. Với chế độ có chữ, so khớp phần chữ đã duyệt theo từng Page ID. Không biến visualDescription, Reason, tên preset hoặc chỉ dẫn hệ thống thành nhãn in. Ảnh thực tế vẫn cần Preview để phát hiện lỗi render.
- Single và Batch chỉ cung cấp tổ hợp Settings được hỗ trợ. Với Batch còn cố định aspect ratio, hiển thị giá trị thực tế và khóa thay đổi. Nếu không xác định được chi phí BYOK, ghi rõ provider tính phí thay vì báo miễn phí. Không tự đổi sang on-demand khi key hoặc provider gặp lỗi.
- Quick Generate dùng CompileQuickPrompt. Guided dùng CompilePrompt với nội dung đã duyệt. Hai compiler dùng chung LayoutGuidance và StyleGuidance.
- Sau Generate, tiếp tục polling hoặc khôi phục từ ID. Batch tạo một job cho mỗi Page ID. Trang lỗi có thể retry riêng theo trạng thái được phép. Chỉ Apply mới thay đổi tài liệu đích. Preview và Download không tự Apply. Batch giữ thiết kế nguồn và không sửa các trang khác.

### 7. Lỗi, concurrency và compatibility

| Tình huống | Hành vi bắt buộc |
|---|---|
| Analyse lỗi hoặc timeout | Giữ input, Draft và lựa chọn. Cho biết bước lỗi. Nếu đã có job ID, tra cứu job trước khi gửi lại. |
| Workspace version hoặc approval đã cũ | Trả 409, cho reload và đối chiếu. Không ghi đè bản mới, không tạo job ảnh. |
| Guided dùng Draft chưa duyệt | Chặn từ UI và trả 422 ở API. Không tạo Single, Batch hoặc job ảnh. |
| Truy cập tài nguyên ngoài quyền | Tài nguyên của tài khoản khác trả 404. Không để lộ Source, Evidence, Snapshot, Batch hoặc credential. |
| Lặp request | Cùng idempotency key và payload trả lại kết quả trước. Cùng key nhưng thay payload hoặc billing trả 409. |
| Chưa rõ provider đã nhận request hay chưa | Tiếp tục kiểm tra trạng thái. Không tự submit lại hoặc chuyển payer. Khi retry, bỏ thông báo lỗi cũ khỏi lần thử mới. |
| Tính năng bị tắt hoặc dữ liệu cũ | Tôn trọng capability. Giữ luồng cũ cho Outline và Batch hiện hữu. Không bắt buộc migrate lại bằng AI. Không thay hành vi Image Edit hay Lớp chữ. |

## Testing Decisions

Kiểm tra hành vi tại ranh giới người dùng nhìn thấy và request gửi ra provider. Không khóa test vào tên hàm, cách tổ chức component hay số bước nội bộ của Analyse. Một case đạt khi quan sát được nội dung, version, quyền và số lần tạo ảnh đúng như cam kết.

### A. Studio và API với mock provider

Dùng lại hai điểm kiểm tra chính. Studio dùng Playwright với HTTP fixture theo các case Planning, Directions, Generation và Batch hiện có. API dùng integration test với PostgreSQL tách biệt, mock text provider và mock image provider ghi nhận request. HTTP fixture chỉ xác nhận UI, còn API test xác nhận persistence, authorization, billing và job. Giữ Vitest cho lifecycle, Outline Editor và Go compiler matrix 770 cấu hình × 3 độ dài làm regression bổ trợ.

| Case | Thao tác | Expected Output |
|---|---|---|
| RM-01 | Analyse “Câu lạc bộ Real Madrid” rồi thử Source-only | Auto có gợi ý AI được gắn nguồn, có thể bỏ. Source-only giữ bản ngắn. Không bịa số danh hiệu hoặc gọi image provider. |
| RM-02 | Source có 4 ý, 2 Must-Keep. Sửa câu, lưu, reload, Approve. | Cả 4 ý có trong bản standard đủ chỗ. Hai ý bắt buộc truy về nguồn. Snapshot giữ nguyên câu đã sửa. |
| RM-03 | Cùng snapshot, so request không Style và Paper Cut | Chữ, thứ tự, dữ kiện, Text Placement và Page ID không đổi. Chỉ hướng dẫn Style khác. |
| RM-04 | Source có tổng quan và lịch sử. Chọn Auto rồi chỉnh thành 2 trang và chuyển Section. | Có lý do chia. Reload giữ 2 trang, ID ổn định, đúng ý và thứ tự. |
| RM-05 | Đề nghị giữ một số liệu không có trong bài, sau đó xóa một ý có nguồn | UI phân biệt thiếu Evidence với mất coverage. Không xác nhận sai dữ kiện. Chặn duyệt khi còn blocker. |
| RM-06 | Thêm Source có tên sân, một ý trùng và một ý không chọn | Tên sân xuất hiện một lần cùng Evidence. Ý bị loại không quay lại khi Generate. |
| FG-01 | Prompt đã nêu học sinh. Đổi Audience thành chuyên gia, sửa Goal, nhận response cũ sau đó. | Mỗi field có một giá trị hiệu lực. Chữ chỉnh tay còn nguyên. Response cũ không ghi đè. |
| FG-02 | Đổi Style sau Approve, sau đó sửa Title từ tab thứ hai | Đổi Style giữ Snapshot ID. Sửa Title cần duyệt lại. Gửi version cũ trả 409. |
| FG-03 | So sánh Suggest thành công, thiếu lựa chọn và lỗi | Bình thường có 3 tổ hợp khác nhau kèm Reason. Khi thiếu chỉ hiện số hợp lệ. Khi lỗi vẫn Manual Selection. Không có image job cho Suggest. |
| FG-04 | Quick Generate trong lúc có Guided Draft, thử thêm khi Planning tắt | Một job, không yêu cầu Approve, không mất Guided Draft, không phát sinh Batch. |
| FG-05 | Single và Batch với BYOK và on-demand. Thử settings không hỗ trợ và retry. | Request khớp settings và payer. Không tự đổi nguồn phí. Không tạo trùng job hoặc gửi trùng request khi chưa rõ kết quả. |
| FG-06 | Mở Outline cũ, Batch đang chạy và thử Analyse lỗi | Dữ liệu cũ đọc được, polling nối lại. Analyse lỗi giữ input, không tạo job ảnh. |
| 82.1 | Tạo Batch từ Draft trên UI và API | UI chặn, API 422. Không Batch hoặc job ảnh mới. |
| 82.2 | Duyệt 2 trang, tạo Batch, reload khi chạy, Apply lần lượt | Cùng Batch ID, đúng 2 job ID riêng. Trước Apply thiết kế không đổi. Mỗi lần Apply chỉ sửa trang đích, giữ thiết kế nguồn. |
| 82.3 | Dùng Page ID `_page-1` và `-page-2`, đọc bằng tài khoản khác | Giữ nguyên ID, Apply được cả hai trang. Tài khoản khác nhận 404. |
| WF-01 | Guided · Prompt ngắn đủ ba bước, Topic thiếu dữ kiện, input mơ hồ | Lần lượt Proceed, Enrich, Clarify. Không thêm bước thứ tư, không coi AI là Evidence, Clarify giữ input. |
| WF-02 | Đổi mode, Quick Suggest, chọn thủ công, thay tỉ lệ, mở 9 mẫu | Không có image job. Preview không dùng prompt. Settings còn nguyên. Chỉ nút tạo cuối gửi một yêu cầu ảnh. |
| WF-03 | Xóa ý AI, Approve, đổi Style, Generate | Không phục hồi ý đã xóa. Không gọi lại Analysis. Chữ, version và thứ tự khớp Snapshot. |
| WF-04 | Undo A → B → A khi PATCH đang chờ, blur rồi Generate, thử lỗi mạng | UI và server kết thúc ở A. Không ghi trùng, không treo busy, lỗi giữ bản mới để retry. |
| QG-01 | Tắt Planning và Gemini text, nhập “Bóng đá”, chọn thủ công và Generate | 0 text call, đúng một image request. Prompt có nguyên văn input và hướng dẫn đã chọn, không có Draft hay Batch mới. |
| QG-02 | Bấm Suggest với cache lạnh, thử lại khi cache hit, timeout hoặc response lỗi. Đổi Design rồi Generate | Chỉ Suggest cache miss cần text provider. Generate không chờ Suggest, không dùng analysisId hoặc Reason. Kết quả muộn không sửa attempt. |
| QG-03 | Bấm Enhance rồi thử Undo và giữ bản mới. Đối chiếu payload, retry cùng key, thử prompt quá dài | Prompt đúng phiên bản đã chọn. Generate và retry có 0 text call. Không gửi ảnh trùng. Input quá giới hạn bị chặn. |
### B. Đánh giá ảnh thật độc lập

- Dùng cặp RM-03 với cùng snapshot, model, Layout, Variant, aspect ratio, resolution và quality. Một ảnh không Style và một ảnh Paper Cut. Giữ lại ID lần chạy và cấu hình để đối chiếu. Không tự chạy provider có phí trong CI.
- Đánh dấu từng ý ở các bước Source → Analysis → Draft đã duyệt → chữ trong compiled prompt → ảnh. Ghi bước đầu tiên thiếu, sai, trùng hoặc khó đọc. Ghi riêng lỗi dấu tiếng Việt, sai số hoặc đơn vị, Text Placement, Layout và độ phù hợp Style.
- Nếu thiếu request của ảnh cũ, ghi “chưa đủ bằng chứng”. Không quy lỗi cho một module từ một mẫu. Không ghi credential, cookie hoặc nội dung riêng tư vào báo cáo.
- Báo cáo riêng số case đạt, lỗi, chưa chạy và bằng chứng ảnh. Nếu chưa tạo ảnh thật, ghi **chưa kiểm chứng output thực tế**. Mock pass không xác nhận chất lượng render. Không suy ra tỷ lệ lỗi chung từ một cặp ảnh.

## Out of Scope

- Tự động tra cứu web, tự xác minh sự thật bên ngoài Source hoặc tự thêm số liệu chưa có căn cứ.
- Chọn Layout hoặc Variant riêng từng trang trong cùng Batch. Phiên bản đầu dùng một Design cho toàn Series.
- OCR tự động, tự sửa hoặc tự Generate lại ảnh khi phát hiện chữ sai.
- Tạo ba ảnh thật để preview Design Suggestions, bổ sung catalog mới hoặc thay image provider.
- Viết lại Image Editor, Lớp chữ, CLI hoặc MCP. Các module này giữ contract độc lập.

## Prototype và cách kiểm tra

[Mở Studio v2](../implementation/content-analysis-prototype.html). Dùng nút So sánh 9 mẫu để xem SVG. Chọn cùng prompt “Bóng đá” ở hai mode để đối chiếu.

| Ví dụ | Thử trên Studio | Mong đợi |
|---|---|---|
| Chủ đề ngắn | Chọn Duyệt nội dung trước → Phân tích nội dung. Xóa một ý AI, duyệt rồi đổi Style. | Real Madrid có ba ý mô phỏng. Sau khi xóa còn hai ý. Mở phần chữ đã duyệt để kiểm tra độc lập với mẫu SVG. |
| Chủ đề ngắn với Source-only | Bật Chỉ sử dụng thông tin tôi cung cấp và phân tích lại. | Không thêm thông tin về sân nhà hoặc màu áo. |
| Guided · Quy trình và Mơ hồ | Chạy lần lượt hai ví dụ. | Ba bước được giữ nguyên. Chủ đề mơ hồ dừng lại để làm rõ. |
| Bài dài | Duyệt, tạo Batch và Apply ảnh đầu. | Hai trang có trạng thái Apply độc lập. |
| Quick | Gợi ý thiết kế, đổi Style thủ công, đổi mode rồi quay về. | Lựa chọn còn nguyên. Mở Preview không Generate. Xác nhận tạo đúng một ảnh. |

**Giới hạn demo** · Phân loại và nội dung dùng fixture và quy tắc cục bộ. Không có Gemini, kiểm chứng nguồn, Auto Save qua backend, billing hoặc job thật. Prototype lưu input và Quick Settings tại máy. Result là bản minh họa Canvas. Phần Preview trước Generate dùng SVG. Thử nghiệm prototype không thay thế bộ test API và đánh giá ảnh thật.

## Further Notes

### Đối chiếu 10 Task và điều kiện nghiệm thu

| Task | Phụ thuộc | Bàn giao quan sát được | Case chính |
|---|---|---|---|
| 01 · Content Draft API | — | Tạo, lưu, mở lại Draft trước khi có Direction. Đọc được dữ liệu cũ. | RM-02, FG-06 |
| 02 · Gemini Analysis + Evaluation | 01 | Resolve Brief, inputType, decision, missingAspects và Reason. | RM-01, FG-01, WF-01 |
| 03 · Adaptive Enrichment + Structured Content | 01, 02 | Bổ sung có giới hạn, provenance, Source-only, Must-Keep và đề xuất 1–5 trang. | RM-01–06, WF-01, WF-03 |
| 04 · Studio UI | 01 | Hai mode, Prompt chung, Auto Save, state riêng và capability fallback. | FG-04, FG-06, WF-02, WF-04 |
| 05 · Content Review | 03, 04 | Brief và Outline cùng màn hình, sửa và bỏ ý AI, xem Evidence và coverage. | RM-02, RM-04–06, FG-01, WF-03 |
| 06 · Approve và Snapshot | 05 | Version đã duyệt bất biến, chặn Draft chưa duyệt và version cũ. | FG-02, 82.1 |
| 07 · Design Suggestions | 06 | Guided Suggest, Manual Selection và SVG Preview dùng chung. | FG-03, RM-03, WF-02 |
| 08 · Generation Settings | 06, 07 | Single và Batch dùng đúng snapshot, settings, payer và Apply riêng. | FG-05, 82.1–82.3 |
| 09 · Quick Generate | 04 | Suggest tùy chọn từ prompt, giữ Manual Selection, xác nhận chi phí trước khi tạo đúng một ảnh. | FG-04, WF-02, QG-01–03 |
| 10 · Regression và Output Quality | 07, 08, 09 | Báo cáo Studio, API với mock provider và phần đánh giá ảnh thật riêng. | Toàn bộ bảng A và đánh giá B |

### Cách triển khai

Task 01 cung cấp contract Content Draft cho Studio. Task 09 dùng Studio của Task 04 và giữ luồng Quick độc lập với Evaluation của Guided. Task 10 đã đối chiếu 9 mẫu SVG ở 4 tỉ lệ trong cả hai mode và tổng hợp bằng chứng từ từng lớp theo [ma trận hồi quy](../implementation/content-first-regression-matrix.md).

Dùng capability để mở Guided Generate theo từng môi trường. Trước khi bật, xác nhận có thể đọc Outline cũ, khôi phục Batch đang chạy và chuyển về Quick Generate khi Planning không khả dụng. Nếu cần đổi schema, giữ đường đọc dữ liệu cũ khi tắt flow mới.

**Điểm cần phân biệt khi nghiệm thu** · Approval đảm bảo nội dung mà hệ thống gửi cho image provider. Độ chính xác của chữ trong ảnh được đo riêng. Không dùng kết quả compiler để cam kết model sẽ vẽ đúng từng ký tự.
