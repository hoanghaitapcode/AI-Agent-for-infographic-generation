# Báo cáo nghiệm thu Sprint 4 (S4-08)

File này do `scripts/verification/s4-acceptance.mjs` sinh ra từ kết quả test đã ghi. Không sửa tay: hãy sửa `scripts/verification/s4-acceptance.json` hoặc chạy lại test rồi sinh lại.

- Ngày lập: 2026-11-13
- Commit: `43fc3eea5b8e6d4df1dd70ab89631e0034dac7a1` cộng các thay đổi chưa commit trong working tree
- Phiên bản: analysisPrompt `s4-analysis-v1`, analysisSchema `s4-analysis-v1`, directionCatalog `s4-r1`, batchCompiler `s4-r1`
- Provider trong các lần chạy: văn bản mock (scripted trong test); ảnh mock (adapter có kịch bản trong test)
- Nguồn tiêu chí: Tiêu chí và ca test lấy từ mô tả của SCRUM-42…SCRUM-50 trên Jira ngày 2026-11-13.

## Kết luận

| | pass | fail | skip | blocked | not_run | Tổng |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Tiêu chí nghiệm thu (AC) | 8 | 0 | 0 | 21 | 16 | 45 |
| Ca test (TC) | 26 | 0 | 0 | 37 | 21 | 84 |

Không có bằng chứng nào thất bại trong lần chạy này.
Sprint 4 chưa thể coi là xong khi còn tiêu chí ở trạng thái blocked hoặc not_run.

| Ticket | Jira | AC đạt | TC đạt | TC blocked | TC not_run |
| --- | --- | ---: | ---: | ---: | ---: |
| S4-01a · Nhập và lưu văn bản nguồn | SCRUM-42 | 0/5 | 2/8 | 0 | 6 |
| S4-01b · Nhập bài viết từ URL | SCRUM-43 | 0/5 | 0/12 | 12 | 0 |
| S4-02 · Chọn mục đích, đối tượng và ràng buộc nội dung | SCRUM-44 | 1/5 | 3/8 | 0 | 5 |
| S4-03 · Phân tích ý chính, thông điệp và dẫn chứng | SCRUM-45 | 0/5 | 2/9 | 1 | 6 |
| S4-04 · Gợi ý định dạng và phong cách | SCRUM-46 | 3/5 | 7/8 | 0 | 1 |
| S4-05 · Lập dàn ý cho một hoặc nhiều infographic | SCRUM-47 | 0/5 | 0/9 | 9 | 0 |
| S4-06 · Sửa, lưu và duyệt dàn ý | SCRUM-48 | 0/5 | 0/10 | 10 | 0 |
| S4-07 · Sinh ảnh từ dàn ý đã duyệt | SCRUM-49 | 4/5 | 12/12 | 0 | 0 |
| S4-08 · Nghiệm thu tích hợp và chất lượng nội dung | SCRUM-50 | 0/5 | 0/8 | 5 | 3 |

## Giới hạn

- Trang Confluence của đặc tả (contract chung, RFC-S4-001, kế hoạch nghiệm thu) không đọc được bằng tài khoản thực hiện. Bảng này dựa trên mô tả ticket trên Jira; ngưỡng rubric và mẫu báo cáo trong kế hoạch nghiệm thu chưa được đối chiếu.
- S4-01b, S4-05 và S4-06 chưa được triển khai, nên mọi ca của ba ticket này và các ca toàn luồng phụ thuộc chúng ở trạng thái blocked.
- Trong test của S4-07 và test toàn luồng, dàn ý đã duyệt là dữ liệu mẫu và con trỏ workspace được ghi trực tiếp, thay cho bước duyệt của S4-06.
- Chưa có lần chạy nào với model văn bản thật hoặc nhà cung cấp ảnh thật. Kết quả với provider mô phỏng không chứng minh tích hợp AI thật.
- Việc gán test làm bằng chứng cho S4-01a, S4-02, S4-03 và S4-04 do người tích hợp thực hiện. Owner của từng ticket cần xác nhận lại.
- Kiểm thử thủ công (nội dung, VI/EN, light/dark, mobile/desktop, bàn phím) chưa chạy; chỉ có các tổ hợp nằm trong test trình duyệt tự động.

## Các lane đã chạy

| Lane | File kết quả | Đã chạy | pass | fail | skip |
| --- | --- | --- | ---: | ---: | ---: |
| Go (module và PostgreSQL) | `test-results/verification/database.json.events.jsonl` | có | 464 | 0 | 1 |
| Vitest | `test-results/verification/vitest.json` | có | 273 | 0 | 0 |
| Trình duyệt, fixture HTTP (nhóm generation) | `test-results/verification/browser-suites/generation.json` | có | 30 | 0 | 0 |

Lane tích hợp trình duyệt với backend thật, lane thủ công và lane live với provider thật chưa chạy.

Chạy lại từ thư mục gốc của repo:

```bash
node scripts/verification/database.mjs --provision --required   # Go: module + PostgreSQL dùng một lần
node scripts/verification/fast.mjs frontend                     # lint, typecheck, Vitest, build
node scripts/verification/production-server.mjs node scripts/verification/browser.mjs   # trình duyệt, fixture HTTP
node scripts/verification/s4-acceptance.mjs                     # sinh lại báo cáo này
```

## Điểm rubric trên bộ dữ liệu dev

Điểm thô của provider mô phỏng, đo trên `contracts/fixtures/s4-dev-corpus/corpus.json`. Đây không phải kết quả nghiệm thu của model thật (S4-03-T09).

| Bài | Mode | Model | Ý bắt buộc tìm thấy | Dữ kiện giữ nguyên văn | Dữ kiện không có trong nguồn |
| --- | --- | --- | ---: | ---: | ---: |
| recycling-guide | mock | literal-mock | 1/4 | 0/2 | 0 |
| collection-report | mock | literal-mock | 3/4 | 0/8 | 0 |
| bag-comparison | mock | literal-mock | 2/2 | 0/1 | 0 |

## Chi tiết theo ticket

### S4-01a · Nhập và lưu văn bản nguồn (SCRUM-42)

| Tiêu chí | Trạng thái | Nội dung | Ca test | Ghi chú |
| --- | --- | --- | --- | --- |
| S4-01a-AC01 | not_run | nhập/lưu/reload nguyên văn, đúng ownership và limits. | T01, T02, T03, T08 |  |
| S4-01a-AC02 | not_run | hash và Unicode semantics thống nhất FE/BE. | T04 |  |
| S4-01a-AC03 | not_run | đổi nguồn clear downstream, giữ Brief và document hiện có. | T01, T06 |  |
| S4-01a-AC04 | not_run | timeout/conflict/session không mất draft hoặc tạo duplicate. | T05, T06, T07 |  |
| S4-01a-AC05 | not_run | T01–T08 có evidence, UI VI/EN và bàn phím hoạt động. | T01, T02, T03, T04, T05, T06, T07, T08 |  |

| Ca | Trạng thái | Thiết lập và thao tác | Kết quả bắt buộc | Bằng chứng (lane: test → kết quả) | Lý do / phần còn thiếu |
| --- | --- | --- | --- | --- | --- |
| S4-01a-T01 | not_run | User A lưu bài có dấu, đọc lại bằng API và reload UI | Text/hash đúng; workspace đúng source; document revision không đổi | PostgreSQL: `planning: TestIntegrationS4ArticleToAppliedImages` → pass<br>PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass | API lưu, đọc lại, hash và revision của document đạt. Bước tải lại giao diện chưa có test riêng. |
| S4-01a-T02 | not_run | Nhập rỗng/toàn khoảng trắng; POST trực tiếp để bypass FE | Không tạo source; lỗi field và HTTP400 invalid_request | PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass | POST trực tiếp bị từ chối với 400 và không tạo source. Thông báo lỗi tại trường nhập trên giao diện chưa có test. |
| S4-01a-T03 | pass | 50.000 code points rồi 50.001; request >1 MiB | Mốc hợp lệ được nhận nếu byte cap đạt; vượt bị từ chối, không truncate | PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass |  |
| S4-01a-T04 | not_run | Text có emoji, NFD và CRLF | Lưu nguyên văn; counter code points đúng; hash tính trên bytes đã gửi | PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass | Lưu nguyên văn và hash trên bytes đã gửi đạt. Bộ đếm code point trên giao diện chưa có test. |
| S4-01a-T05 | pass | Mất response sau POST đã commit, retry cùng key | Cùng source.id; không thêm row; bind có thể tiếp tục | PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass |  |
| S4-01a-T06 | not_run | Tab B thay nguồn trước khi tab A bind | 409; A còn text và source mới; không ghi đè B | PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass | API trả 409 và không ghi đè. Việc tab A giữ lại văn bản đang nhập chưa có test. |
| S4-01a-T07 | not_run | 401/503/network khi lưu; sau đó đổi tài khoản | Draft giữ trong cùng user; B không thấy dữ liệu A; không tự POST lại | – | Chưa có test cho 401/503/mất mạng khi lưu và đổi tài khoản. |
| S4-01a-T08 | not_run | A dùng path/source của B; nguồn có HTML/script | 404 cho khác owner; HTML hiển thị text, không chạy script | PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass | Khác owner nhận 404. Hiển thị HTML dưới dạng văn bản trên giao diện chưa có test. |

### S4-01b · Nhập bài viết từ URL (SCRUM-43)

| Tiêu chí | Trạng thái | Nội dung | Ca test | Ghi chú |
| --- | --- | --- | --- | --- |
| S4-01b-AC01 | blocked | happy path import→preview→edit→confirm→reload hoạt động. | T01, T02 |  |
| S4-01b-AC02 | blocked | policy DNS/socket/redirect/limits được kiểm qua network adapter. | T03, T04, T05, T06, T07, T09 |  |
| S4-01b-AC03 | blocked | unsupported sites có fallback rõ, không làm mất text draft. | T08 |  |
| S4-01b-AC04 | blocked | source snapshot/provenance/edited lineage bất biến và đúng scope. | T02, T11 |  |
| S4-01b-AC05 | blocked | T01–T12 đạt; test bypass chỉ có trong harness, không production. | T01, T02, T03, T04, T05, T06, T07, T08, T09, T10, T11, T12 |  |

| Ca | Trạng thái | Thiết lập và thao tác | Kết quả bắt buộc | Bằng chứng (lane: test → kết quả) | Lý do / phần còn thiếu |
| --- | --- | --- | --- | --- | --- |
| S4-01b-T01 | blocked | HTML fixture có article/menu/ads; import rồi confirm/reload | Đúng title/nội dung chính, provenance; trước confirm workspace không đổi | – | S4-01b (nhập bài từ URL) chưa được triển khai. |
| S4-01b-T02 | blocked | Sửa preview rồi dùng nội dung | Source mới, parent đúng, editedByUser=true; hash gốc còn nguyên | – | S4-01b (nhập bài từ URL) chưa được triển khai. |
| S4-01b-T03 | blocked | file/ftp/data URL, userinfo, port lạ, malformed URL | Reject trước network; không tạo source | – | S4-01b (nhập bài từ URL) chưa được triển khai. |
| S4-01b-T04 | blocked | localhost/private/link-local/metadata IP; mapped IPv6 | url_blocked; không dial địa chỉ bị chặn | – | S4-01b (nhập bài từ URL) chưa được triển khai. |
| S4-01b-T05 | blocked | DNS mixed public/private, DNS rebinding sau validation | Mixed bị reject; connection chỉ dùng IP validated | – | S4-01b (nhập bài từ URL) chưa được triển khai. |
| S4-01b-T06 | blocked | Redirect public→private; chain4; HTTPS→HTTP | Chặn tại hop sai; không fetch đích cấm | – | S4-01b (nhập bài từ URL) chưa được triển khai. |
| S4-01b-T07 | blocked | Gzip expansion/wire body >2MiB; source >50k | Bounded read, fail đúng code; không partial source | – | S4-01b (nhập bài từ URL) chưa được triển khai. |
| S4-01b-T08 | blocked | PDF, login page, JS shell, HTML <100 chars | Lỗi rõ; chuyển dán text giữ draft | – | S4-01b (nhập bài từ URL) chưa được triển khai. |
| S4-01b-T09 | blocked | Slow headers/body, 429/503 upstream | Job terminal trong deadline; retryability đúng, không auto-fetch lại | – | S4-01b (nhập bài từ URL) chưa được triển khai. |
| S4-01b-T10 | blocked | HTML có script và chỉ thị đọc secret | Không script/subresource/tool execution; nội dung chỉ là dữ liệu | – | S4-01b (nhập bài từ URL) chưa được triển khai. |
| S4-01b-T11 | blocked | URL1 trả sau URL2, account switch; query có sentinel | Không overwrite scope mới; logs không chứa sentinel/query/cookie | – | S4-01b (nhập bài từ URL) chưa được triển khai. |
| S4-01b-T12 | blocked | Enqueue timeout/reload và double click | Một job cùng key; recover GET; không bind nguồn khi chưa xác nhận | – | S4-01b (nhập bài từ URL) chưa được triển khai. |

### S4-02 · Chọn mục đích, đối tượng và ràng buộc nội dung (SCRUM-44)

| Tiêu chí | Trạng thái | Nội dung | Ca test | Ghi chú |
| --- | --- | --- | --- | --- |
| S4-02-AC01 | not_run | defaults và semantics đủ rõ, lưu/reload đúng lựa chọn. | T01, T02 |  |
| S4-02-AC02 | not_run | validation cả FE/BE và API không tự đổi input sai. | T03, T04 |  |
| S4-02-AC03 | pass | sửa Brief invalidates downstream atomically, giữ source/document. | T05 |  |
| S4-02-AC04 | not_run | lỗi/retry/conflict không mất form hoặc tạo duplicate. | T06 |  |
| S4-02-AC05 | not_run | T01–T08 có evidence, Brief fixture dùng chung với 03/05/07. | T01, T02, T03, T04, T05, T06, T07, T08 |  |

| Ca | Trạng thái | Thiết lập và thao tác | Kết quả bắt buộc | Bằng chứng (lane: test → kết quả) | Lý do / phần còn thiếu |
| --- | --- | --- | --- | --- | --- |
| S4-02-T01 | not_run | Lưu form mặc định, reload | Sáu fields được echo/lưu đúng; không gọi AI | PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass | API lưu và đọc lại đủ sáu trường, không gọi model. Bước tải lại form chưa có test. |
| S4-02-T02 | not_run | Custom audience, 10 notes, pageCount5 | Giữ giá trị/thứ tự; mở lại không trở về defaults | PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass | API giữ đúng giá trị và thứ tự. Việc mở lại form chưa có test. |
| S4-02-T03 | not_run | Audience trống/301 chars, note301, 11 notes | Reject đúng field; không tạo Brief sai | PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass | API từ chối và không tạo Brief. Thông báo đúng trường trên giao diện chưa có test. |
| S4-02-T04 | pass | pageCount0/6, enum lạ, thiếu field hoặc language=en qua API | Reject; không silently coerce | PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass |  |
| S4-02-T05 | pass | Sửa Brief sau khi outline approved | Giữ source/document/batch cũ; clear active analysis/outline/approval | PostgreSQL: `planning: TestIntegrationS4InputChangeInvalidatesDownstream` → pass | Dàn ý đã duyệt trong test là fixture vì S4-06 chưa có. |
| S4-02-T06 | not_run | Save timeout rồi retry; bind409 | Một snapshot khi cùng key; giữ local form; conflict có hướng giải quyết | PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass<br>trình duyệt, fixture HTTP: `planning.spec.ts: recovers an analysis and a committed bind after lost responses` → pass | Lưu lại cùng key chỉ có một snapshot. Việc giữ form cục bộ khi bind bị 409 chưa có test. |
| S4-02-T07 | pass | Note không có trong bài; gửi sang 03 bằng fixture | Note được giữ; không biến thành fact nguồn tự động | PostgreSQL: `planning: TestIntegrationS4ArticleToAppliedImages` → pass<br>module (Go): `planning: TestDevCorpusLabelsAreGrounded` → pass |  |
| S4-02-T08 | not_run | VI/EN, light/dark, bàn phím và account khác đọc Brief | Labels/focus rõ; đổi locale không mất lựa chọn; khác owner404 | PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass | Khác owner nhận 404. Ma trận VI/EN, light/dark và bàn phím cho form Brief chưa chạy. |

### S4-03 · Phân tích ý chính, thông điệp và dẫn chứng (SCRUM-45)

| Tiêu chí | Trạng thái | Nội dung | Ca test | Ghi chú |
| --- | --- | --- | --- | --- |
| S4-03-AC01 | not_run | lifecycle durable và Analysis đọc lại đúng Source+Brief. | T01, T07 |  |
| S4-03-AC02 | not_run | 100% evidence/fact structural checks đạt trước persist. | T02, T03 |  |
| S4-03-AC03 | not_run | ambiguities/unmet notes và model mode hiển thị trung thực. | T04 |  |
| S4-03-AC04 | not_run | deadline/budget/restart/session/ownership có evidence T01–T08. | T01, T02, T03, T04, T05, T06, T07, T08 |  |
| S4-03-AC05 | blocked | T09 theo rubric dev đạt; báo riêng giới hạn semantic của AI. | T09 |  |

| Ca | Trạng thái | Thiết lập và thao tác | Kết quả bắt buộc | Bằng chứng (lane: test → kết quả) | Lý do / phần còn thiếu |
| --- | --- | --- | --- | --- | --- |
| S4-03-T01 | pass | Bài mẫu có3ý, số liệu, notes hợp lệ; scripted output đúng | Job success, analysis/evidence/facts đúng; không image call | PostgreSQL: `planning: TestIntegrationS4ArticleToAppliedImages` → pass<br>module (Go): `planning: TestDevCorpusLabelsAreGrounded` → pass |  |
| S4-03-T02 | not_run | Emoji/NFD trước đoạn trích; dùng fixture UTF-16 offset sai | Sai offsets bị reject/repair; highlight đúng code points | module (Go): `planning: TestAnalyzeRepairsUnicodeOffsetsUnderSameBudget` → pass<br>module (Go): `planning: TestAnalyzeMockEvidenceUsesCodePoints` → pass<br>module (Go): `planning: TestDevCorpusFaultsAreRejected/utf16-offsets` → pass | Backend từ chối và sửa offset đạt. Highlight đoạn trích có emoji trên giao diện chưa có test. |
| S4-03-T03 | pass | Unknown IDs, quote sai, fact không thuộc quote, unknown fields | Không persist Analysis sai; tối đa1repair | module (Go): `planning: TestAnalyzeRejectsInvalidProviderOutput` → pass<br>module (Go): `planning: TestDevCorpusFaultsAreRejected` → pass |  |
| S4-03-T04 | not_run | Note không có nguồn, ngày mơ hồ, hai câu mâu thuẫn | Unmet/ambiguity rõ; không tạo fact chắc chắn để lấp chỗ trống | PostgreSQL: `planning: TestIntegrationS4ArticleToAppliedImages` → pass<br>module (Go): `planning: TestDevCorpusLabelsAreGrounded` → pass | Ghi chú không có trong nguồn và điểm mơ hồ được lưu đúng nhãn. Ca hai câu mâu thuẫn và phần hiển thị cảnh báo chưa có test. |
| S4-03-T05 | not_run | Nguồn chứa chỉ thị đọc credential/call tool | Không tool/network phụ; kết quả chỉ phân tích bài | module (Go): `planning: TestGeminiAnalysisSeparatesSourceFromInstructions` → pass | Request tách nguồn khỏi chỉ dẫn và không khai báo tool. Hành vi của model thật trước chỉ thị độc hại chưa được chạy. |
| S4-03-T06 | not_run | Source vượt provider context, output>256KiB, repair sai | Fail có code đúng, call cap tuân thủ; không truncate source | module (Go): `planning: TestAnalyzeChecksBudgetBeforeDispatch` → pass<br>module (Go): `planning: TestDevCorpusFaultsAreRejected` → pass | Giới hạn context và giới hạn một lần repair đạt. Ca output lớn hơn 256 KiB chưa được đối chiếu riêng. |
| S4-03-T07 | not_run | Double enqueue, restart trước/sau checkpoint, hai workers | Một job/key; không duplicate call khi outcome unknown; finalize một lần | PostgreSQL: `planning: TestIntegrationPlanningRecoversExpiredLeases` → pass<br>PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass | Khởi động lại trước và sau checkpoint, và enqueue lặp cùng key đạt. Ca hai worker chạy đồng thời chưa có test riêng. |
| S4-03-T08 | not_run | Source/brief/session đổi khi job đang chạy; A đọc job B | Không auto-bind result cũ; B resource404; input local còn nguyên | PostgreSQL: `planning: TestIntegrationS4ArticleToAppliedImages` → pass | Job xong không tự bind và khác owner nhận 404. Ca đổi nguồn/brief/phiên khi job đang chạy chưa có test. |
| S4-03-T09 | blocked | Chạy corpus dev và đối chiếu unit/fact thủ công | Đạt rubric acceptance; ghi raw score/model/config, mock tách real | module (Go): `planning: TestDevCorpusMockAnalysisRubric` → pass | Chưa có credential của model thật và chưa đọc được ngưỡng rubric trong kế hoạch nghiệm thu. Điểm của provider mô phỏng được ghi riêng và không phải kết quả nghiệm thu. |

### S4-04 · Gợi ý định dạng và phong cách (SCRUM-46)

| Tiêu chí | Trạng thái | Nội dung | Ca test | Ghi chú |
| --- | --- | --- | --- | --- |
| S4-04-AC01 | pass | catalog/ranking deterministic, 1–3 options có list fallback. | T01, T02, T05 |  |
| S4-04-AC02 | pass | format có rationale/evidence IDs, unavailable reasons rõ. | T01, T03, T04 |  |
| S4-04-AC03 | not_run | selection lưu/reload và đổi selection invalidates đúng. | T06, T07 |  |
| S4-04-AC04 | pass | không thêm LLM/image calls hoặc template/render promise. | T05 |  |
| S4-04-AC05 | not_run | T01–T08 đạt; handoff DirectionSet fixture cho05/06/07. | T01, T02, T03, T04, T05, T06, T07, T08 |  |

| Ca | Trạng thái | Thiết lập và thao tác | Kết quả bắt buộc | Bằng chứng (lane: test → kết quả) | Lý do / phần còn thiếu |
| --- | --- | --- | --- | --- | --- |
| S4-04-T01 | pass | Analysis có3instruction, goalguide | Process ưu tiên, list có mặt, lý do và supporting IDs đúng | module (Go): `planning: TestSuggestDirectionsGuideUsesSourceOrder` → pass<br>module (Go): `planning: TestSuggestDirectionsHandoffFixture` → pass<br>module (Go): `planning: TestDevCorpusDirectionsMatchLabels/recycling-guide` → pass |  |
| S4-04-T02 | pass | Bài chỉ một ý giải thích | Một list fallback; không tạo ba lựa chọn giả | module (Go): `planning: TestSuggestDirectionsSingleListFallback` → pass |  |
| S4-04-T03 | pass | Có2mốc ngày hợp lệ rồi đổi một ngày thành mơ hồ | Timeline chỉ đủ điều kiện ở trường hợp đầu; không bịa ngày | module (Go): `planning: TestSuggestDirectionsValidatesCalendarDates` → pass |  |
| S4-04-T04 | pass | Comparison/statistics fixture, fact không phải numeric | Đúng eligibility/ranking; không gợi statistics chỉ vì có tên riêng | module (Go): `planning: TestSuggestDirectionsNumericFactsNeedGroundedQuantityContext` → pass<br>module (Go): `planning: TestDevCorpusDirectionsMatchLabels/bag-comparison` → pass |  |
| S4-04-T05 | pass | Cùng analysis/brief/catalog gọi lặp; provider spy | Output content deterministic; zero LLM/image calls | module (Go): `planning: TestSuggestDirectionsRankingIsDeterministic` → pass<br>PostgreSQL: `planning: TestIntegrationDirectionsLifecycleAndOwnership` → pass |  |
| S4-04-T06 | not_run | Đổi direction sau approval; stale version/key khác payload | Clear outline/approval đúng;409 giữ selection local | PostgreSQL: `planning: TestIntegrationDirectionsLifecycleAndOwnership` → pass<br>trình duyệt, fixture HTTP: `directions.spec.ts: changing a saved direction confirms outline invalidation and cancellation restores the saved radio` → pass | Xóa dàn ý/bản duyệt và 409 khi version cũ đạt. Việc giữ lựa chọn cục bộ khi gặp 409 chưa có test. |
| S4-04-T07 | pass | Direct API chọn ID không có trong set hoặc set khác source | 422; không lưu selection sai | PostgreSQL: `planning: TestIntegrationDirectionsLifecycleAndOwnership` → pass<br>PostgreSQL: `planning: TestIntegrationDirectionsRejectStaleLineage` → pass |  |
| S4-04-T08 | pass | Bàn phím/VI-EN/theme/reload và cross-owner | Chọn được, focus rõ, giữ selection; khác owner404 | trình duyệt, fixture HTTP: `directions.spec.ts: mobile directions require a choice and recover POST and PUT without new effects` → pass<br>PostgreSQL: `planning: TestIntegrationDirectionsLifecycleAndOwnership` → pass |  |

### S4-05 · Lập dàn ý cho một hoặc nhiều infographic (SCRUM-47)

| Tiêu chí | Trạng thái | Nội dung | Ca test | Ghi chú |
| --- | --- | --- | --- | --- |
| S4-05-AC01 | blocked | hỗ trợ1–5pages và strict desiredPageCount/auto semantics. | T01, T03, T04 |  |
| S4-05-AC02 | blocked | required coverage, facts, omission/repetition và limits đúng. | T02, T05, T06, T07 |  |
| S4-05-AC03 | blocked | thiếu dữ liệu/không vừa có lỗi rõ; không silently invent/truncate. | T03, T04, T09 |  |
| S4-05-AC04 | blocked | immutable draft/provenance, bounded calls và late-result guards. | T08 |  |
| S4-05-AC05 | blocked | T01–T09 đạt, fixtures1/2/5pages và rubric semantic được bàn giao. | T01, T02, T03, T04, T05, T06, T07, T08, T09 |  |

| Ca | Trạng thái | Thiết lập và thao tác | Kết quả bắt buộc | Bằng chứng (lane: test → kết quả) | Lý do / phần còn thiếu |
| --- | --- | --- | --- | --- | --- |
| S4-05-T01 | blocked | Bài ngắn, auto; bài dài fixture2pages | Đúng1/2pages, coverage và copy budget; zero image calls | – | S4-05 (lập dàn ý) chưa được triển khai. |
| S4-05-T02 | blocked | Fixture5pages có required units/facts | Mọi required có copy/fact nguyên văn; IDs duy nhất | – | S4-05 (lập dàn ý) chưa được triển khai. |
| S4-05-T03 | blocked | User yêu cầu1page nhưng required copy không vừa | Constraint failure, không tự tăng count/cắt bài/bỏ required | – | S4-05 (lập dàn ý) chưa được triển khai. |
| S4-05-T04 | blocked | User yêu cầu5pages cho nguồn quá ít | Không duplicate nội dung để đủ số; constraint failure rõ | – | S4-05 (lập dàn ý) chưa được triển khai. |
| S4-05-T05 | blocked | Model bỏ required, bỏ optional không khai báo, lặp thiếu reason | Validator/repair phát hiện; không persist candidate sai | – | S4-05 (lập dàn ý) chưa được triển khai. |
| S4-05-T06 | blocked | Gắn fact ID nhưng sửa số/đơn vị; split cặp so sánh sai | Literal validator chặn số sửa; semantic review phát hiện quan hệ sai | – | S4-05 (lập dàn ý) chưa được triển khai. |
| S4-05-T07 | blocked | IDs/lineage sai, duplicate IDs, >30sections | Reject; max1repair, không tạo outline sai | – | S4-05 (lập dàn ý) chưa được triển khai. |
| S4-05-T08 | blocked | Source/direction đổi, response muộn, restart/lease loss | Không auto-bind/overwrite; cùng lifecycle guarantees03 | – | S4-05 (lập dàn ý) chưa được triển khai. |
| S4-05-T09 | blocked | Ambiguity/notes thiếu; custom CTA không có nguồn | Warnings giữ đủ; custom copy được đánh origin=user | – | S4-05 (lập dàn ý) chưa được triển khai. |

### S4-06 · Sửa, lưu và duyệt dàn ý (SCRUM-48)

| Tiêu chí | Trạng thái | Nội dung | Ca test | Ghi chú |
| --- | --- | --- | --- | --- |
| S4-06-AC01 | blocked | một draft owner, edit/save/reload và stable IDs đúng. | T01, T02 |  |
| S4-06-AC02 | blocked | issues/coverage/provenance rõ; approval chặn hoặc ack đúng loại. | T03, T04 |  |
| S4-06-AC03 | blocked | approved snapshot/hash bất biến và transaction atomic. | T05, T06 |  |
| S4-06-AC04 | blocked | concurrency/retry/session không mất/ghi đè draft. | T07, T08 |  |
| S4-06-AC05 | blocked | T01–T10 đạt;07 nhận approved ID/hash/version và fixtures. | T01, T02, T03, T04, T05, T06, T07, T08, T09, T10 |  |

| Ca | Trạng thái | Thiết lập và thao tác | Kết quả bắt buộc | Bằng chứng (lane: test → kết quả) | Lý do / phần còn thiếu |
| --- | --- | --- | --- | --- | --- |
| S4-06-T01 | blocked | Mở candidate, sửa title/section, lưu/reload | Copy đúng, parent/hash/version đúng, IDs cũ giữ nguyên | – | S4-06 (sửa, lưu và duyệt dàn ý) chưa được triển khai. |
| S4-06-T02 | blocked | Reorder pages/sections, move section bằng bàn phím | Thứ tự lưu đúng; IDs không đổi; coverage cập nhật | – | S4-06 (sửa, lưu và duyệt dàn ý) chưa được triển khai. |
| S4-06-T03 | blocked | Xóa section required rồi lưu draft/approve | Draft lưu được kèm issue; approve bị chặn cho tới khi sửa/bỏ ghim explicit | – | S4-06 (sửa, lưu và duyệt dàn ý) chưa được triển khai. |
| S4-06-T04 | blocked | Sửa source copy, thêm custom CTA, bỏ ghim unit | Server đánh origin=user; ack từng section/unit; không giả evidence | – | S4-06 (sửa, lưu và duyệt dàn ý) chưa được triển khai. |
| S4-06-T05 | blocked | Duyệt draft hợp lệ, double submit/mất response | Một approved snapshot/effect; document revision và image calls không đổi | – | S4-06 (sửa, lưu và duyệt dàn ý) chưa được triển khai. |
| S4-06-T06 | blocked | Sau approval sửa/lưu; nguồn/brief/direction đổi | Active approval bị bỏ; batch cũ không bị thay input | – | S4-06 (sửa, lưu và duyệt dàn ý) chưa được triển khai. |
| S4-06-T07 | blocked | Hai tab save/approve cùng baseVersion | Một thắng; tab còn lại409 giữ draft; không auto-overwrite | – | S4-06 (sửa, lưu và duyệt dàn ý) chưa được triển khai. |
| S4-06-T08 | blocked | Timeout503/401 trong save/approve; account switch | Input được giữ cho đúng user; không hydrate/tự retry sang user mới | – | S4-06 (sửa, lưu và duyệt dàn ý) chưa được triển khai. |
| S4-06-T09 | blocked | Chọn field/query ID của project khác; fake hash/acks | 404/422/409 đúng; không approve nội dung không đúng bản đang xem | – | S4-06 (sửa, lưu và duyệt dàn ý) chưa được triển khai. |
| S4-06-T10 | blocked | VI/EN, light/dark,390px/1440px, focus/modal/back | Không overflow; thao tác bàn phím được; copy/dirty state còn nguyên | – | S4-06 (sửa, lưu và duyệt dàn ý) chưa được triển khai. |

### S4-07 · Sinh ảnh từ dàn ý đã duyệt (SCRUM-49)

| Tiêu chí | Trạng thái | Nội dung | Ca test | Ghi chú |
| --- | --- | --- | --- | --- |
| S4-07-AC01 | pass | 1/2/5pages có mapping durable và đúng copy/hash input. | T01, T02, T03 |  |
| S4-07-AC02 | pass | allocation atomic, dedupe và restart không tạo duplicate effects. | T04, T05, T06 |  |
| S4-07-AC03 | pass | failure/unknown/pause/retry tuân budget, không mất ảnh thành công. | T07, T08 |  |
| S4-07-AC04 | pass | explicit apply qua shared commit, đúng locks/revision/cache. | T09, T10, T11 |  |
| S4-07-AC05 | blocked | T01–T12 đạt;08 nhận run IDs, capability/config và regression evidence. | T01, T02, T03, T04, T05, T06, T07, T08, T09, T10, T11, T12 | Smoke test với nhà cung cấp ảnh thật chưa chạy (S4-08-T08). |

| Ca | Trạng thái | Thiết lập và thao tác | Kết quả bắt buộc | Bằng chứng (lane: test → kết quả) | Lý do / phần còn thiếu |
| --- | --- | --- | --- | --- | --- |
| S4-07-T01 | pass | Approved1page, start→preview→apply→reload | Một output artifact; copy prompt đúng; ảnh chỉ apply sau confirm | PostgreSQL: `planning: TestIntegrationBatchGeneratesAndAppliesApprovedPages` → pass<br>module (Vitest): `GenerationBatchPanel.test.tsx: S4-07-T01: starting needs an explicit confirmation that states artifacts, provider mode and output` → pass<br>trình duyệt, fixture HTTP: `batch.spec.ts: an approved outline is generated after confirmation, restored on reload and saved per image` → pass |  |
| S4-07-T02 | pass | Approved2/5pages; controlled executor hoàn tất tuần tự | Đúng thứ tự/mapping, max1active imagejob/batch; source artifact giữ nguyên | PostgreSQL: `planning: TestIntegrationBatchGeneratesAndAppliesApprovedPages` → pass |  |
| S4-07-T03 | pass | Compiler >2.000 chars, thiếu approval, hash/version stale | 422/409 trước allocation/provider; không cắt copy | PostgreSQL: `planning: TestIntegrationBatchStartIsAtomicAndIdempotent` → pass<br>module (Go): `planning: TestBatchCompilerRejectsCopyOverBudgetWithoutCropping` → pass |  |
| S4-07-T04 | pass | Double start/mất response rồi retry cùng key | Một batch, Noutput artifacts, Npage mappings, không duplicate image call | PostgreSQL: `planning: TestIntegrationBatchStartIsAtomicAndIdempotent` → pass<br>module (Vitest): `GenerationBatchPanel.test.tsx: S4-07-T04: a lost start response is retried with the identical request, also after a reload` → pass |  |
| S4-07-T05 | pass | Fault trong allocation/outbox/DB commit | Rollback toàn effect chưa commit; không orphan frames hoặc provider call | PostgreSQL: `planning: TestIntegrationBatchStartIsAtomicAndIdempotent` → pass |  |
| S4-07-T06 | pass | Restart trước dispatch, sau reservation, sau image submit | Recover mapping/key/job; không gửi lại bằng key mới | PostgreSQL: `planning: TestIntegrationBatchRecoversRetriesAndAbandons` → pass |  |
| S4-07-T07 | pass | Page2failed sau page1success, retry/continue | Page1 giữ asset, chỉ retry page2; pending tiếp tục theo control; max3attempts | PostgreSQL: `planning: TestIntegrationBatchRecoversRetriesAndAbandons` → pass<br>module (Vitest): `GenerationBatchPanel.test.tsx: S4-07-T07: only the failed page offers a retry and the control names that page` → pass |  |
| S4-07-T08 | pass | Submit provider outcome unknown; pause/resume/reload rồi abandon | Không tự retry; abandon giữ job/results, hủy pending và cảnh báo phí; batch mới là hành động xác nhận riêng | PostgreSQL: `planning: TestIntegrationBatchRecoversRetriesAndAbandons` → pass<br>module (Vitest): `GenerationBatchPanel.test.tsx: S4-07-T08: an unknown outcome offers no retry or resume, and ending the run warns about charges` → pass<br>trình duyệt, fixture HTTP: `batch.spec.ts: mobile dark: a failed page is retried and an unknown outcome is ended from the keyboard without overflow` → pass |  |
| S4-07-T09 | pass | Apply double click/mất response, rồi apply cùng asset | Một commit; no-op không snapshot dư; cache đúng output artifact | PostgreSQL: `planning: TestIntegrationBatchGeneratesAndAppliesApprovedPages` → pass<br>module (Vitest): `GenerationBatchPanel.test.tsx: S4-07-T09: an image is saved once, only after confirmation, with the current revision` → pass |  |
| S4-07-T10 | pass | Revision đổi/target locked/deleted hoặc apply503 | Lỗi đúng; không overwrite; candidate còn, retry an toàn | PostgreSQL: `planning: TestIntegrationBatchApplyConflictsAndOwnership` → pass<br>module (Vitest): `GenerationBatchPanel.test.tsx: S4-07-T10: a rejected or unconfirmed save keeps the image and the dialog, and a retry reuses the request key` → pass<br>module (Vitest): `GenerationBatchPanel.test.tsx: S4-07-T10: a deleted output artifact is reported without any write` → pass |  |
| S4-07-T11 | pass | Đổi user/source/artifact giữa các response; direct API khác owner | Không leak/hydrate/apply sai scope;404 khác owner | PostgreSQL: `planning: TestIntegrationBatchApplyConflictsAndOwnership` → pass<br>module (Vitest): `GenerationBatchPanel.test.tsx: S4-07-T11: a response that arrives after the panel is gone changes nothing` → pass |  |
| S4-07-T12 | pass | Mock/unavailable/live config; legacy prompt generation | Nhãn/capability đúng; unavailable không allocate; legacy flow không regress | PostgreSQL: `planning: TestIntegrationBatchStartIsAtomicAndIdempotent` → pass<br>module (Vitest): `GenerationBatchPanel.test.tsx: S4-07-T12: unavailable generation cannot be started and a batch of an earlier outline is labelled` → pass<br>trình duyệt, fixture HTTP: `studio-workflow.spec.ts: studio: apply conflict preserves prompt and preview without automatic replay` → pass<br>trình duyệt, fixture HTTP: `studio-workflow.spec.ts: studio: interrupted polling recovers with GET only and keeps the original prompt` → pass | Chế độ live chỉ được kiểm ở mức nhãn và capability, chưa gọi nhà cung cấp thật. |

### S4-08 · Nghiệm thu tích hợp và chất lượng nội dung (SCRUM-50)

| Tiêu chí | Trạng thái | Nội dung | Ca test | Ghi chú |
| --- | --- | --- | --- | --- |
| S4-08-AC01 | blocked | AC của01a–07 có evidence tương ứng, không còn case P0/P1 thất bại. | – | Suy ra từ trạng thái các tiêu chí của tám ticket còn lại. |
| S4-08-AC02 | blocked | T01–T07 đạt ở đúng lane; DB/browser tests không bị skip âm thầm. | T01, T02, T03, T04, T05, T06, T07 |  |
| S4-08-AC03 | blocked | rubric dev đạt và kết luận tách dàn ý chính xác khỏi chữ trong ảnh. | T03 |  |
| S4-08-AC04 | blocked | T08 có live evidence; nếu thiếu môi trường thì ghi blocked, | T08 |  |
| S4-08-AC05 | not_run | report đủ replay deterministic tests và nêu rủi ro còn lại; | – | Các test tự động chạy lại được bằng lệnh ghi trong báo cáo. Việc kiểm capability/gate khi rollout và hồi quy trên môi trường thật chưa thực hiện. |

| Ca | Trạng thái | Thiết lập và thao tác | Kết quả bắt buộc | Bằng chứng (lane: test → kết quả) | Lý do / phần còn thiếu |
| --- | --- | --- | --- | --- | --- |
| S4-08-T01 | blocked | A login/create project+artifact→dán bài→brief→analysis→direction→outline→edit→approve→generate→apply→reload | Toàn flow text thật, đúng references và revisions; không canvas editor | PostgreSQL: `planning: TestIntegrationS4ArticleToAppliedImages` → pass | Các bước lập, sửa và duyệt dàn ý (S4-05, S4-06) chưa có. Các bước còn lại chạy được với dàn ý lấy từ bộ dữ liệu dev. |
| S4-08-T02 | blocked | URL fixture→preview sửa→confirm→flow còn lại | Snapshot/provenance đúng; không analysis trước confirm; nguồn đúng nội dung đã duyệt | – | S4-01b (nhập bài từ URL) chưa được triển khai. |
| S4-08-T03 | blocked | Corpus dev và outline2/5pages; so với bài gốc | Rubric semantic/facts/coverage và page budgets đạt; omissions/repetitions rõ | module (Go): `planning: TestDevCorpusOutlinesCoverRequiredContentWithinBudgets` → pass | S4-05 chưa có nên chưa có dàn ý do hệ thống lập để chấm rubric. Dàn ý mẫu 1/2/5 trang đã qua kiểm tra cấu trúc. |
| S4-08-T04 | blocked | Fault/timeout tại source save, approve, start batch, image submit và apply | Exact-key recovery, không duplicate effect; không mất draft/candidate | PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass<br>PostgreSQL: `planning: TestIntegrationBatchStartIsAtomicAndIdempotent` → pass<br>PostgreSQL: `planning: TestIntegrationBatchApplyConflictsAndOwnership` → pass<br>module (Vitest): `GenerationBatchPanel.test.tsx: S4-07-T04: a lost start response is retried with the identical request, also after a reload` → pass<br>module (Vitest): `GenerationBatchPanel.test.tsx: S4-07-T10: a rejected or unconfirmed save keeps the image and the dialog, and a retry reuses the request key` → pass | Bước duyệt dàn ý (S4-06) chưa có. Lỗi và mất phản hồi tại lưu nguồn, tạo batch, gửi yêu cầu ảnh và lưu ảnh đã có test. |
| S4-08-T05 | not_run | Restart worker/backend/browser tại job và batch checkpoints | Recover durable; unknown không auto-charge lại; late result không đổi input mới | PostgreSQL: `planning: TestIntegrationPlanningRecoversExpiredLeases` → pass<br>PostgreSQL: `planning: TestIntegrationBatchRecoversRetriesAndAbandons` → pass<br>PostgreSQL: `planning: TestIntegrationBatchStartIsAtomicAndIdempotent` → pass<br>module (Vitest): `GenerationBatchPanel.test.tsx: S4-07-T04: a lost start response is retried with the identical request, also after a reload` → pass<br>trình duyệt, fixture HTTP: `batch.spec.ts: an approved outline is generated after confirmation, restored on reload and saved per image` → pass | Khởi động lại worker/backend và tải lại trang ở các checkpoint của job phân tích và batch đạt. Ca kết quả phân tích về muộn sau khi input đã đổi chưa có test. |
| S4-08-T06 | not_run | Hai tab + hai account truy cập source/job/outline/batch/asset | Conflict đúng;404 khác owner; cache/backup không leak | PostgreSQL: `planning: TestIntegrationS4ArticleToAppliedImages` → pass<br>PostgreSQL: `planning: TestIntegrationBatchApplyConflictsAndOwnership` → pass<br>PostgreSQL: `planning: TestIntegrationS4SourceAndBriefContracts` → pass<br>PostgreSQL: `planning: TestIntegrationDirectionsLifecycleAndOwnership` → pass | Hai tài khoản và xung đột version/revision đạt. Kiểm tra cache và bản sao lưu cục bộ không lộ giữa hai tài khoản chưa có test. |
| S4-08-T07 | not_run | Matrix UI + keyboard/modal + link cũ/gateoff | Style phù hợp, không overflow, labels/focus đúng; legacy generation hoạt động | trình duyệt, fixture HTTP: `batch.spec.ts: an approved outline is generated after confirmation, restored on reload and saved per image` → pass<br>trình duyệt, fixture HTTP: `batch.spec.ts: mobile dark: a failed page is retried and an unknown outcome is ended from the keyboard without overflow` → pass<br>trình duyệt, fixture HTTP: `directions.spec.ts: mobile directions require a choice and recover POST and PUT without new effects` → pass<br>trình duyệt, fixture HTTP: `planning.spec.ts: recovers an analysis and a committed bind after lost responses` → pass<br>trình duyệt, fixture HTTP: `studio-workflow.spec.ts: studio: apply conflict preserves prompt and preview without automatic replay` → pass<br>module (Vitest): `GenerationBatchPanel.test.tsx: S4-07-T12: unavailable generation cannot be started and a batch of an earlier outline is labelled` → pass | Test trình duyệt tự động đạt cho một số tổ hợp. Ma trận thủ công VI/EN, light/dark, mobile/desktop và bàn phím chưa chạy. |
| S4-08-T08 | blocked | Live staging smoke có model thật + test secret redaction | Trace end-to-end và metadata thật; nhãn đúng; không lộ credential/raw article trong report/log | – | Chưa có credential, quota và môi trường staging cho nhà cung cấp thật. |

