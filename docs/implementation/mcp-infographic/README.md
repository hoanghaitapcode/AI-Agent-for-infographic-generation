# InfoCraft MCP · Từ yêu cầu trong chat đến infographic chỉnh sửa được

## Mốc demo

Người dùng gửi tiêu đề và các ý chính trong chat. Agent gọi `create_infographic` một lần, nhận đường dẫn riêng tư và gửi lại cho người dùng. Khi mở link bằng tài khoản InfoCraft tương ứng, người dùng thấy tiêu đề và từng ý độc lập, có thể sửa chữ, di chuyển khung, lưu và xuất PNG trên web.

**Phạm vi đã triển khai trong backend** gồm tạo dự án mới, artifact, bản ghi phiên bản, các lớp, job ảnh và link Layers. Worker thực hiện sinh ảnh bất đồng bộ. Bố cục hiện theo quy tắc. Phần Gemini, chất lượng ảnh GPTi2 thật và trải nghiệm mở web khi job đang chạy thuộc các task tiếp theo. Skill hướng dẫn agent là tùy chọn.

## Chia việc cho nhóm 4 người

Ước lượng theo ngày công, giả định mỗi thành viên phụ trách một phần. Các mã dưới đây dùng để chia ticket và đặt tên PR.

| Mã | Phụ trách | Ưu tiên, công | Việc cần bàn giao | Điều kiện nghiệm thu |
|---|---|---|---|---|
| MCP-00 | Chung | P0 · đã nghiệm thu backend | Tool mới, xác thực, lưu lớp, job, link, chống tạo trùng | Test SDK qua HTTP và PostgreSQL đạt với ảnh fixture |
| MCP-01 | TV1 · MCP và backend | P0 · 0,5 ngày | Kết nối một MCP client thật, cấu hình origin web và Bearer staging, xác nhận cách agent chọn tool | Từ chat chưa có projectId, agent trả đúng editorUrl, hai lần gửi lại cùng key chỉ có một project và một job |
| MCP-02 | TV2 · Gemini | P0 · 1,5 ngày | Từ nội dung đề xuất thứ tự, bố cục và mô tả ảnh. Validate JSON và dùng bố cục theo quy tắc khi lỗi | Mỗi ý xuất hiện một lần, giữ số và đơn vị, bản kế hoạch đã chọn được lưu để retry nhất quán |
| MCP-03 | TV3 · GPTi2 và worker | P0 · 1 ngày | Thử minh họa thật cho khung ngang, tinh chỉnh prompt, tỷ lệ và xử lý lỗi | Ảnh đúng chủ đề, không có chữ vẽ sẵn, vừa khung. Lỗi provider vẫn mở được bản chữ và không tự gọi lại có tính phí |
| MCP-04 | TV4 · Editor | P0 · 1,5 ngày | Mở link khi chưa login, quay lại đúng artifact, hiển thị trạng thái và đồng bộ khi ảnh đến | Tab sạch nhận ảnh mới. Tab đang sửa giữ bản nháp, có hành động chọn ảnh từ lịch sử. Xuất PNG đúng bản vừa lưu |
| MCP-05 | TV1 + TV4 | P1 · 0,5 ngày | Kiểm thử hai tài khoản, mất kết nối, mở link sớm, màn hình nhỏ, dark mode | Có video toàn luồng, PNG, kết quả test, mã lỗi và cách demo dự phòng |
| MCP-06 | TV2 + TV3 | P1 · 0,5 ngày | Chạy bộ 10 đầu vào Việt/Anh đã chốt, ghi thời gian và chi phí thật | Báo số mẫu giữ đủ dữ kiện, tràn chữ, ảnh chứa chữ, thời gian tạo link và thời gian ảnh sẵn sàng |

**Thứ tự tích hợp.** Sau MCP-00, bốn người chạy MCP-01 đến MCP-04 song song. TV2 và TV3 thống nhất mô tả ảnh trước khi dùng provider thật. TV4 dùng fixture ngay. TV1 tích hợp lần lượt planner, ảnh thật và editor rồi chạy MCP-05. Chỉ chốt số liệu sau MCP-06.

## Hợp đồng công khai

Endpoint Streamable HTTP tại `/api/mcp`. Tool mới dùng phí nền tảng. Hai tool cũ vẫn phục vụ tạo ảnh trong dự án có sẵn và tra cứu job. Agent chỉ cần công cụ mới để trả link.

```json
{
  "title": "Thử thách đọc sách trong 7 ngày",
  "content": ["Mỗi ngày đọc 15 phút", "Ghi lại 1 ý chính", "Ngày thứ 7 chia sẻ với nhóm"],
  "layout": "stacked",
  "idempotencyKey": "demo-reading-001"
}
```

- `title` từ 1 đến 80 ký tự. `content` gồm 1–4 dòng độc lập, mỗi ý 1–90 ký tự. Agent cần hỏi lại khi nội dung vượt giới hạn hoặc cần bỏ dữ kiện.
- `layout` mặc định là `stacked`. Chọn `columns` cho hai cột, ví dụ so sánh hai phương án. Một ý luôn chiếm một cột rộng.
- `idempotencyKey` do client hoặc agent tạo, 1–200 byte, dùng lại khi gửi lại cùng yêu cầu. Đổi key khi người dùng muốn tạo bản mới. Chủ sở hữu lấy từ Bearer.
- Phản hồi mẫu bên dưới dùng ID minh họa. Agent gửi nguyên `editorUrl` và nói rõ ảnh đang xử lý nếu job còn chờ. Link yêu cầu phiên đăng nhập web đúng tài khoản. `assetPath` của job là ảnh minh họa riêng lẻ.

```json
{
  "projectId": "11cb03c5-ff60-41af-b398-d7d99c3f518a",
  "artifactId": "cfa4f328-61eb-4353-8640-3093c474e791",
  "jobId": "0334b2a3-aa63-49a2-9392-02e0602a30a1",
  "status": "queued",
  "executionPhase": "reserved",
  "retryable": false,
  "editorUrl": "http://localhost:3000/projects/11cb03c5-ff60-41af-b398-d7d99c3f518a/artifacts/cfa4f328-61eb-4353-8640-3093c474e791?mode=layers"
}
```

| Tình huống | Cách xử lý |
|---|---|
| HTTP 401 hoặc 403 | Kiểm tra bearer, hạn dùng, chủ tài khoản và Origin của client |
| `invalid_request` | Sửa phần đầu vào được nêu trong thông báo |
| `idempotency_conflict` | Khôi phục đúng payload ban đầu khi retry. Dùng key mới cho yêu cầu mới |
| `provider_unavailable` | Kiểm tra cấu hình adapter, rồi gửi lại cùng key |
| Mất phản hồi sau tạo | Gửi lại nguyên input và key. Khi đã có jobId có thể gọi `get_infographic_job` |
| Job thất bại sau khi nhận link | Báo mã lỗi, giữ link bản chữ, kiểm tra lịch sử trước khi tạo yêu cầu trả phí mới |

## Luồng xử lý và nơi sửa code

```mermaid
sequenceDiagram
    participant C as Chat / MCP client
    participant M as InfoCraft MCP
    participant D as PostgreSQL
    participant W as Image worker
    participant E as Editor Layers
    C->>M: create_infographic
    M->>M: Xác thực chủ tài khoản và kiểm tra input
    M->>D: Tìm yêu cầu cũ hoặc tạo project, artifact, lớp và mcp_request
    M->>D: Tìm hoặc đặt job theo mã yêu cầu
    M-->>C: editorUrl, jobId, status
    C-->>E: Người dùng mở link
    E->>D: Đọc DocumentSpec qua API có phiên web
    W->>W: Tạo minh họa qua adapter
    W->>D: Lưu asset và phiên bản ảnh
    alt Tài liệu còn ở revision lúc tạo
        W->>D: Gắn assetId vào khung, tăng revision và lưu snapshot
    else Người dùng đã lưu thay đổi
        W->>D: Giữ bản chỉnh sửa, ảnh có trong lịch sử
    end
```

- TV1 phụ trách [đăng ký và dispatch](../../../backend/internal/mcp/server.go), [tạo dự án](../../../backend/internal/mcp/create.go) và [router](../../../backend/internal/platform/httpserver/router.go). Giao dịch cấp phát khóa theo chủ tài khoản vì lúc bắt đầu chưa có project. Yêu cầu trùng trả cùng tài liệu. Sau commit, job dùng khóa `mcp:<request-id>`. Nếu API dừng giữa hai bước, gửi lại cùng key để tiếp tục.
- TV2 phụ trách [dựng lớp](../../../backend/internal/mcp/design.go). Canvas 1080 × 1440, tiêu đề `title`, các ý `point-1` đến `point-4`, khung `mcp-illustration` tại (64, 300), rộng 952 và cao 368. JSON đề xuất cho Gemini là `{"layout":"columns","order":[0,1],"illustrationBrief":"…"}`. Chỉ nhận hoán vị đầy đủ của chỉ số nguồn. Backend tự tính tọa độ và lấy chữ gốc theo chỉ số. Gọi model ngoài transaction, lưu kế hoạch đã chọn trước dispatch. Với layout người dùng chọn rõ ràng, ưu tiên lựa chọn đó.
- TV3 phụ trách [worker](../../../backend/internal/images/worker.go) và adapter. Minh họa nằm trong khung riêng để tránh chữ AI chồng lên chữ canvas. Job thành công cùng lần ghi với việc gắn ảnh qua `editing.CommitTx`. Dùng ảnh fixture cho kiểm thử tự động. Khi đo thật ghi provider, model, kích thước, chi phí và lỗi theo jobId.
- TV4 phụ trách [workspace](../../../frontend/src/features/artifacts/ProjectWorkspace.tsx) và [nạp, lưu bản nháp](../../../frontend/src/features/editor/hooks/useDocumentPersistence.ts). Kiểm tra cả khi revision server tăng lúc bản nháp chưa lưu. Cần phân biệt phiên bản ảnh với snapshot toàn tài liệu. Khi xem kết quả hiện tại nên mở link sau khi job thành công hoặc tải lại tab sạch để nhận ảnh.

## Chạy thử

1. Cấu hình database dev và áp dụng đầy đủ migration theo [hướng dẫn backend](../../../backend/README.md). Dùng một user active. Đặt origin web đầu tiên trong `CORS_ALLOWED_ORIGINS`, ví dụ `http://localhost:3000`. Đây là địa chỉ tạo link trả về chat.
2. Tạo binding `INFOCRAFT_MCP_TOKENS` theo mục “Thử MCP trên staging” trong README backend. Đặt `USE_MOCK_IMAGE_ADAPTER=true` cho demo fixture. API bật route khi có pool và token hợp lệ hoặc bộ xác minh Bearer.
3. Từ root chạy `go -C backend run ./cmd/api` và `npm --prefix frontend run dev` ở hai terminal. Kết nối MCP client hỗ trợ HTTP Bearer tới `http://127.0.0.1:18080/api/mcp`. Dùng token gốc trong secret input của client. Kiểm tra `tools/list` có `create_infographic`.
4. Gửi câu “Tạo infographic Thử thách đọc sách trong 7 ngày. Mỗi ngày đọc 15 phút, ghi 1 ý chính, ngày thứ 7 chia sẻ với nhóm. Dàn dọc và gửi mình link sửa chữ.” Đối chiếu 15, 1 và 7 trên canvas. Sửa 15 thành 20, kéo một khung, lưu, mở lại và xuất PNG. Chụp ảnh canvas và PNG để so sánh.
5. Test tự động từ root với `TEST_DATABASE_URL` trỏ DB test riêng đã migrate. Test SDK dùng hai user tạm và ảnh fixture.

```powershell
go -C backend test ./internal/mcp -count=1
go -C backend test ./internal/platform/httpserver -run '^TestMCPPostgreSQLIntegration$' -count=1 -v
```

### Tiêu chí hoàn thành demo

- [x] Client SDK tạo được bản có lớp chữ, trả URL đúng route, hai yêu cầu đồng thời tạo cùng job.
- [x] API web trả bản chữ ở revision 2 cho chủ sở hữu và trả HTTP 404 khi tài khoản khác đọc cùng artifact.
- [x] Worker gắn ảnh fixture vào đúng tài liệu ở revision 3. API web trả đúng asset của job và giữ nguyên chữ, số liệu, đơn vị.
- [x] Gửi lại đúng yêu cầu sau khi hoàn tất trả cùng job, link, trạng thái thành công và mã phiên bản ảnh. Đổi nội dung với cùng key trả `idempotency_conflict`.
- [x] Nếu người dùng đã lưu thay đổi khi chờ ảnh, worker giữ bản đã sửa và lưu ảnh vào lịch sử.
- [ ] Một phiên chat thật trả link mở đúng dự án, kể cả sau đăng nhập lại.
- [ ] Gemini chọn bố cục, GPTi2 tạo ảnh thật, có kết quả kiểm tra chữ và số liệu.
- [ ] Mở link trong lúc chạy, nhận ảnh và xử lý xung đột trên web. Xác minh sửa chữ, kéo khung, lịch sử và PNG cả mobile lẫn dark mode.
