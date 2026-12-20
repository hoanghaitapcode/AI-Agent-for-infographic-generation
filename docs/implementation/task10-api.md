# Task 10 · API

**19 PASS · 3 PARTIAL · 0 FAIL** trên 22 ca. Mã sản phẩm `20c7cd1`, kiểm thử bổ sung `7743038` và `c28083c`. PASS áp dụng cho yêu cầu ở lớp API trong [ma trận](content-first-regression-matrix.md). PARTIAL ghi rõ đoạn chưa nối được. Không dùng kết quả này để kết luận về UI, chữ trên ảnh hoặc tiền đã trừ.

Go 1.27.1, PostgreSQL 17 riêng trên loopback, `TEST_DATABASE_URL` trỏ DB test, Goose 28 và seed. Handler HTTP chạy trong tiến trình Go, provider phân tích và tạo ảnh giả lập. Lượt khởi tạo thiếu schema bị loại. Sau migration, `go test -p=1 -count=1 -v ./...` và `go vet ./...` từ backend đều trả 0. Chỉ `TestEditorBrowserIntegration` bỏ qua vì chưa bật RUN_BROWSER_TESTS. Sau khi thêm assertion, đã chạy lại các test thay đổi và vet. Không đưa log thô vào repo.

## Guided và Quick

Tên test trong bảng bỏ tiền tố `Test`. [Guided](../../backend/internal/planning/guided_generation_test.go) chạy qua Analyse, lưu workspace, tạo và đọc Outline. [StructuredLifecycle](../../backend/internal/planning/structured_api_test.go) kiểm tra bằng chứng và chỉnh sửa. [Quick HTTP](../../backend/internal/images/design_http_postgres_test.go) là `IntegrationStudioDesignSuggestAndPrivateGenerate`. Mỗi lượt Quick bắt đầu với project mới. Dấu gạch chéo giữa các số biểu thị **text / image / image job** khi có đủ ba bộ đếm.

| Ca | Cần xác minh | Kết quả và bằng chứng |
|---|---|---|
| RM-01 | Auto và Source-only phân biệt ý AI và nguồn | PASS · GuidedEvaluationAndSource với “Câu lạc bộ Real Madrid”. Auto có 1 ý nguồn và 1 AI không số, không Evidence. Source-only chỉ 1 ý nguồn. Mỗi Analyse 1/0/0. |
| RM-02 | Bốn ý, hai Must-Keep, sửa rồi duyệt | PASS · GuidedFourReviewedIdeas. Một trang standard, Madrid, Santiago Bernabéu, Năm 1902 và “Real Madrid: Màu áo trắng.” sau reload và Approve. Hai ý giữa có MustKeepIndexes, Quote và SourceID đúng. |
| RM-03 | Cùng Snapshot, đổi riêng Style | PASS · GuidedStyleAfterRemovingAI, platform mock, Bento Grid mặc định 1:1, 1k low. Hai request giữ ID, hash, version 3, `_page-1`, Text Placement một lần, toàn bộ nội dung ngoài Style giống nhau. Mock chỉ có một nhãn Real Madrid. Cặp ảnh thật dùng fixture bốn ý riêng. |
| RM-04 | Chuyển Section sang trang lịch sử rồi reload | PASS · GuidedSplitAndReload. Auto có lý do, 4 Section. Chuyển hai ý cuối sang trang history, lưu và GET giữ hai Page ID, thứ tự và nội dung. |
| RM-05 | Không xác nhận số liệu thiếu nguồn | PASS · StructuredLifecycle. Thay nội dung bằng “Sửa tay”, yêu cầu “99 danh hiệu”. Cả missing_source và missing_coverage còn sau xác nhận, Approve bị chặn 422. |
| RM-06 | Loại trùng và ý bỏ qua | PASS · StructuredLifecycle. Preview báo trùng “Sân nhà Santiago Bernabéu.”, lưu Evidence của Source bổ sung. Sau duyệt, mock platform 1:1 1k low nhận đúng một Santiago Bernabéu trong TEXT LABELS, toàn prompt không có “Ý khác”. |
| FG-01 | Audience, Goal và ghi đè muộn | PARTIAL · ContentAnalysisGuidedLifecycle trả Chuyên gia thay học sinh, Goal guide. StructuredLifecycle lưu Goal, Audience và chữ sửa. Chưa gửi response trễ trên cùng Draft. |
| FG-02 | Style giữ duyệt, Title làm mất duyệt | PASS · GuidedStyleAfterRemovingAI đổi Title thành “Real Madrid cập nhật”. Mất ApprovedOutlineID, version cũ trả 409 workspace_conflict, vẫn 2 job. GuidedGeneration còn kiểm tra hash cũ 409 approval_stale. |
| FG-03 | Suggest hợp lệ, thiếu và lỗi, không tạo ảnh | PASS · [IntegrationContentDraftLifecycle](../../backend/internal/planning/content_draft_integration_test.go) trả 3 lựa chọn khác nhau có Reason, sai catalog/hash trả 409, 0 job. GuidedDesignCountsAndRanking kiểm tra hàm xếp hạng 0/1/2/3. Manual sau lỗi thuộc Studio. |
| FG-04 | Quick độc lập với Guided | PASS · QuickWithGuidedDraft với BYOK OpenAI giữ nguyên Draft và workspace sau worker, 1 lần gửi, 1 job, 0 Batch. Quick HTTP không đăng ký Planning cũng 1 job, 0 Outline và Batch. |
| FG-05 | Payer, settings, replay và retry | PASS · Xem bảng dispatch bên dưới. Các lỗi được tiêm ở test riêng, không lặp mọi lỗi trên mọi tổ hợp. |
| FG-06 | Outline cũ, đang chạy và Analyse lỗi | PASS · IntegrationContentDraftMigration và StructuredLegacyRead kiểm tra dữ liệu cũ. GuidedProviderAndPageMapping đọc lại Batch khi chạy. IntegrationContentDraftRecovery tiêm provider_unavailable khi Analyse với Draft đã lưu, 1 text, 0 job ảnh. Reload giữ Draft và workspace. Ba fixture riêng, không mô phỏng polling của trình duyệt. |
| 82.1 | Chặn Batch từ Draft | PASS · GuidedProviderAndPageMapping 2 trang trả 422 outline_not_approved, DB 0 Batch và 0 job. |
| 82.2 | Hai job, Apply tách biệt | PASS · [StyleBatch82](../../backend/internal/planning/style_batch_test.go) reload Batch `933a7218-c975-4054-adfd-74f7fdd39620`, job `be2653a8-eefd-4374-ad72-8c9b351e9090` và `3cefe9c9-153f-42f5-910a-f778e40d7365`. Trước Apply chưa gắn ảnh. Sau mỗi Apply chỉ trang đích đổi, nguồn giữ nguyên. ID của DB tạm. |
| 82.3 | Giữ Page ID và kiểm tra chủ sở hữu | PASS · StyleBatch82 và GuidedProviderAndPageMapping. Apply được `_page-1`, `-page-2`, GET của tài khoản khác trả 404. |
| WF-01 | Proceed, Enrich, Clarify | PASS · GuidedEvaluationAndSource. Rửa tay, Lau khô, Đeo găng giữ 3 bước, 0 AI. Topic như RM-01. “Bóng đá” trả Clarify giữ input. Mỗi Analyse 1/0/0, không lặp Analysis lúc tạo Outline. |
| WF-02 | Preview không gọi provider, tạo cuối gửi một lần | PARTIAL · Quick HTTP Suggest chưa gửi ảnh, sau worker 1 request. SVG 9 × 4 × 2 (N/A với API) do Studio vẽ, API không thấy đổi mode hay thao tác xem trước nên không xác minh được request vắng mặt trong trace trình duyệt. |
| WF-03 | Xóa AI rồi đổi Style | PASS · GuidedStyleAfterRemovingAI. Sau Analyse 1/0/0, bỏ Section AI, duyệt, hai lần Generate mỗi lần thêm 0/1/1. Cả hai giữ title Real Madrid và duy nhất s-label-1 “Real Madrid”, không khôi phục ý AI. |
| WF-04 | PATCH/ACK khi Undo và retry | PARTIAL · [ArtifactAPIIntegration](../../backend/internal/artifacts/service_integration_test.go) PATCH prompt và style trả 200, không đổi Document hoặc tạo version. Undo thuộc Studio (N/A với API). Chưa nối A → B → A, ACK chậm, lỗi mạng và Generate vào cùng phiên HTTP. |
| QG-01 | Tắt text, tạo “Bóng đá” | PASS · Quick HTTP manual-gemini, không gắn cache text hay Planning, BYOK Gemini Image, dashboard và craft-handmade. POST 202, retry sau khởi tạo lại trả cùng job, worker 0/1/1, prompt giữ nguyên input và Text Placement, platform 0, Outline/Batch 0. Guided cùng input trả Clarify. |
| QG-02 | Cache và Suggest muộn không sửa prompt | PASS · Quick HTTP Gemini và OpenAI. Miss + hit cùng input tổng 1/0/0. Suggest khác đang chờ, Generate trả 202 trước khi timeout giả lập trả 503. Thêm Suggest “Bản thay thế” trước replay. Tổng 3 text cho 3 cache miss, 0 cho Generate và retry, 1 ảnh và 1 job. Prompt giữ câu 120 hộ và 3 điểm thu gom cùng Dashboard, không chứa câu muộn hay ID phân tích. Gemini bỏ analysisId, OpenAI thử tương thích ID cũ. QuickPlatformAfterSuggestionFailure kiểm tra fallback riêng. |
| QG-03 | Enhance, Undo, giới hạn và retry | PASS · Quick HTTP manual-gemini và enhanced-gemini nhận riêng “Bóng đá” và “Bóng đá trên sân cỏ” từ biên Studio giả lập. Mỗi bản POST và retry cùng key sau restart 0/1/1, kiểm tra câu gửi đến worker. Không gọi dịch vụ Enhance thật. [QuickRawPromptContract](../../backend/internal/promptpipeline/quick_test.go) nhận 10.000 ký tự và chặn 10.001. |

Decision chỉ áp dụng cho Guided. SVG và thao tác Undo không có endpoint riêng. Các ca Guided trên lưu bằng POST/PUT và chờ phản hồi trước khi gọi tiếp, không đi qua PATCH của Studio. Bộ đếm Analysis đo Complete của mock phân tích, không đo thời gian xử lý Outline hoặc số token thật.

## Dispatch và compiler

GuidedGeneration và GuidedProviderAndPageMapping dùng Bento Grid. Mỗi trang có job riêng, replay 202 giữ Batch ID, GET giữ settings và Page ID. Credential không được chọn không nhận request.

| Luồng | Platform | BYOK |
|---|---|---|
| Single | 1:1, 1k high → 1024×1024 high, 1 lần. 4k sai trả 400, providerMode sai trả 409. | OpenAI 2:3, 1k low → 1024×1536 low, 1 lần. |
| Batch | 2 và 5 trang 2:3, 1k low → 1024×1536 low, 2 và 5 lần. | Gemini 2 trang 2:3 auto/auto, không ép size/quality, 2 lần. GPTi2 5 trang 2:3, 1k low, 5 lần. |

[IntegrationBatchBYOK](../../backend/internal/planning/batch_billing_test.go) giữ payer khi retry, unknown trả 409 sau một submit. [IntegrationBatchRecoversRetriesAndAbandons](../../backend/internal/planning/batch_integration_test.go) không submit lại khi chưa rõ kết quả. StylePersonalBatch giữ Text Placement và Typography đúng một lần qua restart.

[TestCompilerMatrix](../../backend/internal/promptpipeline/compiler_test.go) **PASS 770 × 3 = 2.310** prompt 16:9 với 30, 2.000 và 10.000 ký tự “ắ”. Kiểm tra UTF-8, marker, nội dung, số và đơn vị xuất hiện một lần, có hướng dẫn theo lựa chọn. [TestGuidedCatalogPreservesReviewedPage](../../backend/internal/planning/guided_compiler_test.go) **PASS** riêng ở 2:3 qua từng Layout, Variant kể cả mặc định và Style trong catalog. Không cộng vào 22 ca hay số ảnh.
