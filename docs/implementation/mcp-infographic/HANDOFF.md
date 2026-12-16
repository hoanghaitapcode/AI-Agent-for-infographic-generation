# Bàn giao InfoCraft MCP

**Hiện trạng ngày 16/12/2026.** MCP-00 đến MCP-06 đã triển khai và kiểm tra. Luồng từ chat đến Editor và PNG chạy được trên môi trường cục bộ riêng. Benchmark đã dùng Gemini và GPTi2 thật. Commit triển khai `f99c219` trên `feat/mcp` đã qua cả bốn job CI. Staging HTTPS và production còn chờ nghiệm thu. [Commit triển khai](https://github.com/hoanghaitapcode/AI-Agent-for-infographic-generation/commit/f99c219b396232d9551b7522674f4000c36821bc) · [GitHub Actions](https://github.com/hoanghaitapcode/AI-Agent-for-infographic-generation/actions/runs/49755971458)

## 1. Chức năng đã bàn giao

| Mốc | Chức năng | Kết quả |
|---|---|---|
| MCP-00 | Máy chủ MCP Streamable HTTP tại `/api/mcp`, xác thực Bearer theo tài khoản, tạo dự án và tài liệu Layers, đặt job ảnh | Mỗi yêu cầu có khóa chống tạo trùng. Link Editor mở bằng phiên web của chủ sở hữu |
| MCP-01 | Codex CLI nhận yêu cầu bằng tiếng Việt, gọi tool và gửi link trong chat | Đã thử cả đăng nhập rồi quay về link gốc. Hai lượt gọi lại giữ cùng job và URL |
| MCP-02 | Gemini đề xuất bố cục, thứ tự ý và `illustrationBrief` | Backend kiểm tra kết quả, giữ nguyên từng ý và lưu kế hoạch. Khi Gemini lỗi hoặc tắt, dùng quy tắc |
| MCP-03 | GPTi2 sinh minh họa từ brief, worker lưu asset và phiên bản ảnh | Ảnh 1280 × 544 khớp khung 880 × 374. Chữ vẫn là lớp sửa được. Job ảnh lỗi vẫn mở được bản chữ |
| MCP-04 | Theo dõi ảnh trong Editor, đồng bộ vào bản nháp, lịch sử, xuất PNG | Tự nhận ảnh nếu máy chủ chỉ thêm ảnh. Bản đã sửa vẫn giữ nguyên khi có xung đột |
| MCP-05 | Kiểm thử hai tài khoản, mất kết nối, kéo lớp, giao diện sáng/tối | Chủ sở hữu chỉnh sửa và xuất PNG được. Tài khoản khác bị chặn. Đã dùng Chrome mô phỏng cảm ứng |
| MCP-06 | Kiểm thử tích hợp với `main` và benchmark 10 mẫu | Sửa trùng migration và lỗi ESLint khi quét đầu ra test. Cả bốn job CI đạt |

### Các tool đang có

| Tool | Khi dùng | Đầu ra chính |
|---|---|---|
| `create_infographic` | Tạo infographic mới từ tiêu đề và các ý | `projectId`, `artifactId`, `jobId`, `editorUrl`, trạng thái ảnh, nguồn kế hoạch và bố cục |
| `get_infographic_job` | Kiểm tra tiến độ của job đã biết | Trạng thái, mã lỗi nếu có và đường dẫn ảnh minh họa khi thành công |
| `generate_infographic` | Sinh ảnh cho dự án đã có với `projectId` và đích hợp lệ | Job sinh ảnh của dự án hiện hữu |

`create_infographic` dùng phí nền tảng. `title` nhận 1–80 ký tự, `content` nhận 1–4 ý, mỗi ý 1–90 ký tự. `layout` có `auto`, `stacked` và `columns`. Dùng lại `idempotencyKey` khi gửi lại cùng nội dung. Cùng khóa với nội dung khác trả `idempotency_conflict`. [Hợp đồng cùng ví dụ JSON](README.md#hợp-đồng-công-khai)

### Luồng dữ liệu

```mermaid
flowchart LR
    A[Chat] --> B[Go MCP API]
    B --> C[Gemini hoặc bố cục theo quy tắc]
    C --> D[PostgreSQL lưu tài liệu và kế hoạch]
    D --> E[Trả link Layers]
    D --> F[Worker gọi GPTi2]
    F --> G[Lưu ảnh và lịch sử]
    E --> H[Editor Next.js]
    G --> H
    H --> I[Lưu và xuất PNG]
```

MCP xác thực tài khoản từ Bearer. Editor xác thực lại bằng cookie web. Tài liệu 1080 × 1440 chứa lớp chữ, ảnh và đường phân cách riêng. Tài liệu chữ thường ở revision 2 khi link được trả. Worker có thể gắn ảnh và tạo revision 3 nếu tài liệu vẫn ở phiên bản dự kiến.

| Khi ảnh về | Editor xử lý |
|---|---|
| Tab sạch | Tải phiên bản có ảnh |
| Đang sửa và máy chủ chỉ thêm ảnh | Ghép ảnh vào bản nháp, giữ phần sửa. Bấm **Lưu** để tạo phiên bản tiếp theo |
| Đã lưu trước khi ảnh hoàn tất | Chọn **Thêm ảnh từ lịch sử** rồi lưu |
| Có thay đổi khác từ tab khác | Giữ bản nháp và thông báo kiểm tra lịch sử |
| Mất kết nối | Khi mạng trở lại, bấm **Kiểm tra lại** để đọc trạng thái job hiện tại |
| Job ảnh thất bại | Tiếp tục sửa, lưu và xuất bản chữ. Gửi lại cùng khóa trả job cũ |

## 2. Cách dựng và test

### Dựng môi trường

1. Dùng PostgreSQL thử riêng. Cấu hình `backend/.env` từ mẫu và chạy Goose đến `00021`. Trên nhánh ghép, `00020` thuộc BYOK Batch. Nếu DB từng ghi migration MCP cũ là `00020`, đối chiếu schema và lịch sử Goose trước khi nâng cấp. DB thử có thể dựng lại từ đầu. [Cài đặt và migration backend](../../../backend/README.md)
2. Đặt `INFOCRAFT_MCP_WEB_ORIGIN=http://localhost:3000` và cho phép origin đó trong `CORS_ALLOWED_ORIGINS`. Frontend dùng `API_INTERNAL_URL=http://127.0.0.1:18080`. Chạy từ root ở hai terminal bằng `go -C backend run ./cmd/api` và `npm --prefix frontend run dev` sau khi đã cài dependencies.
3. Tạo tài khoản A và B. Tạo token riêng, có hạn dùng cho A. Cấu hình `INFOCRAFT_MCP_TOKENS` với UUID tài khoản, SHA-256 của token và `expiresAt`. Nhập token gốc vào phần bí mật của client. [Cấu hình token](../../../backend/README.md#thử-mcp-trên-staging) · [Cấu hình VS Code mẫu](mcp.json)
4. Kết nối MCP client tới `http://127.0.0.1:18080/api/mcp`, chạy `tools/list` và đối chiếu ba tool ở trên. Bắt đầu bằng `USE_MOCK_IMAGE_ADAPTER=true` và `INFOCRAFT_MCP_GEMINI_PLANNING=false`. Để thử ảnh thật, chuyển mock sang `false` và cấu hình khóa GPTi2, model `gpt-image-2`, quality `low`. Để thử planner thật, bật Gemini và cấu hình khóa tương ứng. Hai dịch vụ tính phí riêng.

### Kịch bản nghiệm thu thủ công

| Ca test | Thao tác | Kết quả cần thấy |
|---|---|---|
| Tạo từ chat | Yêu cầu infographic “Đọc sách 7 ngày”, hai ý “Mỗi ngày đọc 15 phút” và “Ghi lại 1 ý chính”, bố cục dọc | Chat gửi nguyên link Layers và báo trạng thái ảnh |
| Gửi lại | Gọi lại với cùng payload và khóa. Sau đó đổi một ý nhưng giữ khóa | Lượt đầu trả cùng dự án, tài liệu, job và link. Lượt sau trả `idempotency_conflict` |
| Đăng nhập và phân quyền | Mở link khi chưa login, đăng nhập A. Mở cùng link trong cửa sổ khác bằng B | A quay lại đúng Editor. B nhận 404 khi đọc tài liệu, lịch sử và job |
| Ảnh về trong lúc sửa | Mở link khi job đang chạy, đổi tiêu đề thành “Đọc sách 9 ngày” | Ảnh xuất hiện và tiêu đề mới vẫn ở bản nháp |
| Lưu trước khi có ảnh | Lưu chữ khi job còn chạy. Khi ảnh hoàn tất, chọn **Thêm ảnh từ lịch sử** | Tiêu đề đã lưu được giữ. Bấm **Lưu** thêm một lần để giữ ảnh |
| Mất kết nối | Chặn yêu cầu đọc trạng thái job khi đang sửa. Bỏ chặn rồi bấm **Kiểm tra lại** | Nội dung đang sửa vẫn còn. Tiếp tục theo dõi đúng job |
| Mobile, dark mode và PNG | Kiểm tra ở 320, 390 và 1440 px. Chọn lớp, kéo viền, lưu, mở **Lịch sử & Xuất**, tải PNG | PNG 1080 × 1440 khớp ảnh, chữ và vị trí lớp trong snapshot đã lưu |

Để tái hiện các ca mở sớm và mất kết nối một cách ổn định, dùng fixture hoặc provider cục bộ trả chậm. Khi dùng mock mặc định, ảnh có thể hoàn tất trước khi mở được Editor.

### Chạy test tự động

Chạy từ root với Go và Node theo phiên bản repo. Với kiểm thử tích hợp MCP, đặt `TEST_DATABASE_URL` trỏ PostgreSQL thử đã migrate. Lệnh `--provision --required` cần Docker, Goose đúng phiên bản và quyền tạo DB thử.

```powershell
go -C backend test ./internal/mcp -count=1
go -C backend test ./internal/platform/httpserver -run '^TestMCPPostgreSQLIntegration$' -count=1 -v
node scripts/verification/fast.mjs backend
node scripts/verification/fast.mjs frontend
node scripts/verification/database.mjs --provision --required
node --test scripts/verification/browser.test.mjs
```

Browser gate dùng bản build production, fixture HTTP và Chromium của Playwright. [Workflow CI](../../../.github/workflows/ci.yml) · [Playwright cho Layers và PNG](../../../frontend/tests/generation/text-layers.spec.ts) · [Kiểm thử tích hợp MCP](../../../backend/internal/platform/httpserver/mcp_integration_test.go)

## 3. Kết quả nghiệm thu đã có

- Bốn job GitHub Actions đạt trên `f99c219`. Bộ production browser chạy tại máy đạt 81/81.
- MCP-05 kiểm tra chat thật và API Go/PostgreSQL thật trên máy. Nhà cung cấp giả lập trả ảnh GPTi2 đã sinh từ MCP-03 để kiểm soát thời điểm ảnh xuất hiện.
- MCP-06 chạy 5 mẫu Việt và 5 mẫu Anh với Gemini thật và GPTi2 thật. **10/10** giữ nội dung và gắn đúng ảnh. **8/10** dùng kế hoạch Gemini và **2/10** dùng bố cục dự phòng. Phép đo trong Chrome không phát hiện chữ tràn. Quan sát ảnh không thấy chữ hoặc số đọc được.
- Thời gian trả link **2,53–7,39 giây**. Thời gian ảnh sẵn sàng **48,07–231,33 giây**, gồm thời gian xếp hàng của một worker và khoảng kiểm tra trạng thái. GPTi2 báo **500 đồng cho 10 ảnh low**. Phí Gemini chưa được đối soát.

## 4. Phần còn thiếu và bàn giao tiếp

| Ưu tiên | Phần còn thiếu | Người tiếp nhận và điều kiện nghiệm thu |
|---|---|---|
| Trước khi đưa lên staging | Endpoint HTTPS, cấu hình origin và token, vận hành worker và lưu trữ | TV1 + TV3. Chạy lại chat → đăng nhập → Editor → ảnh → PNG trên staging, kiểm tra cả tài khoản A/B và token hết hạn |
| Trước khi mở cho người dùng ngoài nhóm | Cấp và thu hồi quyền truy cập qua cơ chế phù hợp cho triển khai từ xa | TV1. Hiện dùng Bearer cấu hình theo tài khoản. Tích hợp OAuth cho MCP từ xa và quy trình vòng đời token còn thiếu |
| Trước khi chốt trải nghiệm mobile | Thử trên thiết bị cảm ứng thật | TV4. Đã kiểm tra bằng Chrome mô phỏng. Cần thử cuộn trang, kéo khung và tải PNG trên thiết bị mục tiêu |
| Khi mở rộng tải | Đo thời gian chờ, số lỗi, chi phí và hành vi khi có nhiều replica | TV2 + TV3. Một yêu cầu có thể gọi Gemini hơn một lần giữa các replica trước khi một kế hoạch được lưu. Benchmark hiện có 10 mẫu và một worker |
| Khi mở rộng chất lượng thiết kế | Hỗ trợ nhiều kiểu bố cục, nội dung dài và kiểm tra chữ AI vẽ trong ảnh | TV2 + TV4. Hiện có dọc và hai cột cho tối đa bốn ý. Chữ dài sau chỉnh sửa cần soát preview trước khi xuất. Kết quả ảnh sạch chữ dựa trên quan sát 10 mẫu |
| Theo phạm vi sản phẩm | BYOK cho `create_infographic`, RAG cá nhân hóa, fine-tuning hoặc xử lý watermark chuyên biệt | Chủ sản phẩm chốt phạm vi. Prompt ảnh hiện yêu cầu tránh watermark. Những chức năng này chưa được nghiệm thu trong MCP-00 đến MCP-06 |

### Điểm vào mã nguồn

- Tool, xác thực và giao dịch tạo thiết kế. [server.go](../../../backend/internal/mcp/server.go) · [auth.go](../../../backend/internal/mcp/auth.go) · [create.go](../../../backend/internal/mcp/create.go)
- Kế hoạch, bố cục, worker và adapter ảnh. [planner.go](../../../backend/internal/mcp/planner.go) · [design.go](../../../backend/internal/mcp/design.go) · [worker.go](../../../backend/internal/images/worker.go) · [gpti2.go](../../../backend/internal/images/provider/gpti2.go)
- Đồng bộ Editor, kéo khung và PNG. [IllustrationSync.tsx](../../../frontend/src/features/editor/components/IllustrationSync.tsx) · [persistence.ts](../../../frontend/src/features/editor/persistence.ts) · [PlaceholderCanvas.tsx](../../../frontend/src/features/editor/canvas/PlaceholderCanvas.tsx) · [exportPng.ts](../../../frontend/src/features/data-versions/export/exportPng.ts)
