# Coding conventions — InfoCraft VI

Cập nhật: 22/09/2026. Áp dụng cho cả TV1–TV4, backend Go và frontend Next.js/React.
Đây là quy ước cho code mới và phần code được sửa; không yêu cầu đổi tên hoặc
format lại toàn repo trong một PR tính năng.

**Bắt buộc** là tiêu chí review. **Ưu tiên** cho phép cách khác khi PR giải thích
được lý do. Contract API/schema hiện có phải được giữ tương thích; muốn thay đổi
phải sửa contract, bên gọi và tests cùng đợt, không tự đổi theo sở thích cá nhân.

## 1. Nguyên tắc chung

- Tên file, biến, hàm, type, SQL và mã lỗi dùng tiếng Anh. UI hướng tới người dùng
  dùng tiếng Việt. Tài liệu/comment có thể dùng tiếng Việt có dấu, viết rõ lý do.
- Một hàm/component có một trách nhiệm chính. Ưu tiên tên rõ nghĩa, early return
  và composition; tránh lồng điều kiện sâu hoặc abstraction chưa có nhu cầu.
- Không để magic value nghiệp vụ rải rác. Đặt tên cho giới hạn và enum dùng chung;
  giá trị cấu hình môi trường đọc ở đầu ứng dụng, không đọc lại trong từng handler.
- Không để code chết, debug log, secret hoặc TODO không có ngữ cảnh. TODO cần nêu
  việc còn thiếu và ticket liên quan nếu đã có.
- Thêm dependency khi giải quyết nhu cầu cụ thể; kiểm tra thư viện đã có trước.
  Cập nhật lockfile tương ứng và giải thích dependency trong PR.
- Không tự đổi framework hoặc thêm công cụ bắt buộc cho cả nhóm trong PR tính năng.
  Phiên bản chuẩn lấy từ go.mod, package.json và lockfile, không cài latest tùy ý.

## 2. Kiến trúc và vị trí code

```text
backend/
  cmd/api/                     # Config, khởi tạo dependency, chạy server
  internal/<feature>/          # Handler, service, validator theo nghiệp vụ
  internal/platform/           # Database, HTTP helpers, identity, provider chung
  internal/platform/dbgen/      # sqlc generated — không sửa tay
  internal/testutil/            # Hỗ trợ test, không dùng trong runtime
  db/queries/                  # Nguồn SQL cho sqlc
  db/migrations/               # Goose migrations
frontend/
  src/app/                     # Route, layout và composition của Next.js
  src/features/<feature>/
    api/                       # Gọi API và chuyển lỗi về kiểu dùng trong FE
    components/                # UI của feature
    hooks/                     # Logic React dùng lại
    types.ts                   # Types của feature
  src/components/              # UI dùng chung nhiều feature
  src/lib/                     # Hạ tầng FE dùng chung
docs/contracts/                # API, JSON Schema, fixture và invariant
task/task-<name>/              # Ghi chú task local; hiện đang bị gitignore
```

Chỉ tạo thư mục khi có code cần đặt vào đó. Không tạo đủ các tầng rỗng cho mọi feature.
Spec dùng chung phải nằm trong docs hoặc ticket được chia sẻ, không chỉ ở task/.

Luồng BE: `handler → service → sqlc → PostgreSQL`. Handler xử lý HTTP; service
quản lý nghiệp vụ/transaction; query xử lý truy cập dữ liệu. Không tạo repository
chỉ để lặp lại từng hàm sqlc. Repository đọc snapshot hoặc một abstraction có
trách nhiệm rõ vẫn phù hợp, như module versions hiện tại.

Luồng FE: `page/component → hook/state → API client → Go`. Không gọi database hoặc
provider AI trực tiếp từ browser; không chuyển logic nghiệp vụ sang Next route
handler chỉ để tránh viết Go API.

## 3. Naming

| Thành phần | Quy ước | Ví dụ |
|---|---|---|
| Go package | chữ thường, ngắn, không dấu gạch dưới | editing, projects |
| Go file | snake_case.go | service_integration_test.go |
| Go exported type/function | PascalCase, giữ acronym chuẩn | SaveDocument, UserID |
| Go unexported variable/function | camelCase | projectID, baseRevision |
| React component/file mới | PascalCase.tsx | SaveDocumentButton.tsx |
| React hook/file | use + PascalCase | useDocumentPersistence.ts |
| TS utility/API file | camelCase; một từ nếu đủ rõ | documents.ts, persistence.ts |
| TS type/interface | PascalCase, không tiền tố I | DocumentSpec, Project |
| TS variable/function/prop | camelCase | projectId, onSave, isSaving |
| Folder FE mới | chữ thường/kebab-case | data-versions, components |
| Table/column/index SQL | snake_case; table số nhiều | document_versions, owner_id |
| JSON field | camelCase | documentId, createdAt |
| API path | danh từ số nhiều; segment chữ thường/kebab-case | /projects/{id}/versions |
| Error code | snake_case tiếng Anh | revision_conflict |
| Biến môi trường | UPPER_SNAKE_CASE | DATABASE_URL |

File theo quy ước của framework giữ tên bắt buộc như page.tsx, layout.tsx,
route.ts. File cũ khác naming được giữ nếu không thuộc phạm vi thay đổi.

## 4. Backend Go

### Format, dependency và context

- Bắt buộc chạy gofmt; không căn lề thủ công. Import nhóm standard library,
  third-party và internal để dễ đọc, giữ nhất quán trong file.
- Khởi tạo dependency ở cmd hoặc constructor NewService/NewHandler; truyền qua
  constructor. Không dùng mutable global cho pool, user hiện tại hoặc request state.
- Interface nhỏ, đặt gần nơi tiêu thụ khi cần thay thế/test; không tạo interface
  cho mọi struct một cách máy móc.
- Hàm I/O nhận context.Context ở tham số đầu. Truyền request context xuống DB/
  provider, đặt timeout phù hợp. Không dùng context.Background để bỏ qua cancel;
  cleanup độc lập chỉ dùng context có giới hạn thời gian khi cần.
- Kiểm tra lỗi, đóng resource. Không dùng panic cho lỗi request/DB/provider bình
  thường. Panic chỉ dành cho invariant khởi tạo không thể tiếp tục an toàn.

### Handler và DTO

- Handler parse path/query/body, giới hạn payload, lấy identity, gọi service và
  map kết quả HTTP. Không nhúng SQL hoặc gọi provider trực tiếp trong handler.
- Dùng httpapi helpers hiện có. JSON request phải có đúng shape, không chấp nhận
  nhiều JSON value hoặc field lạ khi contract không cho phép.
- Phân biệt request DTO, response DTO và DB model. Không trả thẳng dbgen.User
  hoặc struct chứa password_hash, provider credential hay field nội bộ.
- Kiểm tra cú pháp ở handler; invariant nghiệp vụ phải nằm trong service để cả
  HTTP, worker và đường gọi khác đều được bảo vệ.

### Error và log

- Dùng errors.Is/errors.As với sentinel/typed error để phân loại; không so sánh
  chuỗi err.Error trong runtime. Wrap bằng `%w` khi cần giữ ý nghĩa lỗi bên dưới.
- Chuyển lỗi nghiệp vụ thành code ổn định tại biên HTTP. Không expose SQL,
  connection string hoặc stack trace cho client.
- Log bằng slog hoặc hạ tầng logger chung, kèm requestId/projectId khi phù hợp.
  Không log password, token, cookie, DATABASE_URL hoặc toàn bộ body mặc định.
- Tránh log cùng một lỗi ở mọi tầng; tầng thấp trả thêm context, tầng biên ghi log.

## 5. Database, migration và quyền

- Supabase **chỉ host PostgreSQL**. Auth ứng dụng do Go xử lý với public.users;
  không dùng Supabase Auth. Bytes ảnh nằm ở kho file của module images.
- Mọi truy vấn tài nguyên riêng phải kiểm tra owner từ verified identity context.
  Không tin ownerId hoặc X-User-ID do client gửi. Tài nguyên không tồn tại hoặc
  thuộc người khác trả cùng 404; chưa xác thực trả 401.
- SQL có tham số; không nối trực tiếp input vào câu SQL. Tên cột/sort động phải
  chọn từ allowlist. Query list có phân trang và thứ tự ổn định.
- SQL nguồn đặt trong db/queries; chạy sqlc generate và commit code sinh cùng
  query. Không sửa tay dbgen hoặc để generated code lệch nguồn.
- Migration mới dùng số tiếp theo chưa có trên main: `<number>_<description>.sql`.
  Không sửa migration đã chạy ở môi trường dùng chung. Có Up/Down phù hợp; thay
  đổi phá dữ liệu phải nêu rõ cách chuyển dữ liệu và rollback trong PR.
- Seed tách migration; chạy lại không ghi đè dữ liệu đã sửa. Không seed account
  có mật khẩu cố định vào môi trường thật.
- Constraint/FK/index dùng để bảo vệ dữ liệu. Validation Go bổ sung invariant
  nằm trong JSONB hoặc phụ thuộc quyền, không thay thế constraint DB.
- Transaction dùng cùng tx qua Queries.WithTx; không gọi query qua pool giữa
  một chuỗi thao tác phải nguyên tử. Rollback khi lỗi; báo thành công sau commit.
- Không chạy down/truncate trên DB dev chung để thử migration. Dùng DB test riêng
  và cleanup đúng fixture của test, không xóa dữ liệu của thành viên khác.

## 6. Frontend TypeScript/React/Next.js

### Type và component

- TypeScript strict; tránh any. Dữ liệu chưa biết dùng unknown rồi validate/narrow.
  Type assertion không thay thế validation response hoặc validation ở backend.
- Props và return type công khai phải dễ hiểu. Ưu tiên named export; dùng default
  export ở file Next.js yêu cầu hoặc khi convention của framework cần.
- Component nhận props và phát callback rõ nghĩa như onSave/onSelectionChange.
  Không gọi API, validate phức tạp và render toàn feature trong một component lớn.
- Không mutate props/state. Key của list dùng ID ổn định, không dùng index cho
  danh sách có thể thêm/xóa/sắp xếp.
- Ưu tiên 2 spaces, dấu nháy kép và semicolon theo code hiện có. ESLint/TypeScript
  config là kiểm tra tự động hiện hành; repo chưa có quy định chạy Prettier bắt buộc.

### Next.js và effect

- Đọc frontend/AGENTS.md và tài liệu Next được chỉ định trước khi sửa FE.
- Giữ Server Component khi không cần browser/state/event; đặt `"use client"` tại
  ranh giới tương tác. Canvas/browser API chỉ chạy phía client theo hướng dẫn Next
  của phiên bản trong repo, không truy cập window/document khi module SSR được load.
- useEffect chỉ để đồng bộ external system hoặc lifecycle, không để duy trì hai
  bản sao state hoặc tính dữ liệu có thể derive trong render.
- Request/polling/listener phải cleanup khi unmount hoặc đổi project. Abort và
  kiểm tra request identity để response cũ không ghi vào màn hình mới.
- Không bỏ qua dependency hook hoặc tắt ESLint rule chỉ để che lỗi lifecycle.
  Ngoại lệ phải có lý do tại chỗ và được review.

### State và API client

- UI state, server data và draft đang sửa có trách nhiệm riêng; mỗi loại có một
  nguồn dữ liệu rõ. Không tự thêm Zustand/TanStack Query store song song với store
  đang dùng. Nếu chuyển công cụ, nêu kế hoạch chuyển state và test tránh mất draft.
- Hàm gọi API nằm ở feature/api hoặc shared client; component không rải fetch
  và logic gắn auth header. TV1 cung cấp auth transport chung; feature inject/reuse.
- Gọi URL tương đối `/api/v1/...`; cấu hình backend origin nằm ở môi trường/rewrite.
  Không hardcode host dev hoặc đọc secret DB/provider từ FE.
- Xử lý response.ok và body theo contract. Branch logic theo status/error.code,
  không so sánh message vì message có thể đổi/ngôn ngữ khác.
- Không tự retry mutation khi chưa rõ kết quả; chỉ retry theo cơ chế idempotency
  hoặc revision đã được contract quy định.

### UI, CSS và accessibility

- Mỗi thao tác async có loading/success/error; list có empty state. Chặn double
  submit khi đang gửi, không báo thành công trước response đã xác nhận.
- Ưu tiên Tailwind và component dùng chung. Tránh global CSS cho một màn hình
  riêng, inline style chỉ dùng khi giá trị động hoặc có lý do rõ.
- Dùng button thật với type, label liên kết input, focus nhìn thấy được và thao
  tác bàn phím. Dialog phải có tên, quản lý focus phù hợp; trạng thái/lỗi có
  role/aria-live để được thông báo. Không chỉ dùng màu để diễn đạt lỗi.
- Xác nhận trước khi bỏ draft hoặc xóa dữ liệu. Khi lỗi vẫn giữ input người dùng;
  đặc biệt không để refresh query thay bản nháp chưa lưu.

## 7. Contract FE ↔ BE

Nguồn chuẩn: [Project API](contracts/project-api.md),
[Editing](contracts/editing-contract.md), [Version API](contracts/version-api.md)
và [DocumentSpec schema](contracts/schemas/document-spec.schema.json).

- API nghiệp vụ dưới /api/v1; health hiện có giữ /api/healthz.
- JSON camelCase; UUID cho ID nghiệp vụ, số nguyên cho revision, thời gian RFC3339
  UTC. Element ID theo schema riêng, không tự đổi thành UUID bắt buộc.
- Không tự bọc mọi response bằng `{data:...}`: giữ envelope đã định nghĩa theo
  endpoint. List dùng `{items:[],limit,offset}`; document GET/PUT trả DocumentSpec.
- Body/độ dài/range do contract quy định. JSON document hiện tối đa1MiB; upload
  có giới hạn riêng được chốt trong module, không dùng chung limit một cách ngầm định.

| HTTP | Cách dùng |
|---|---|
| 200 / 201 / 204 | Đọc/cập nhật; tạo mới; thành công không body |
| 202 | Đã nhận job bất đồng bộ, chưa phải hoàn tất xử lý |
| 400 | JSON/path/query/request sai định dạng |
| 401 | Thiếu hoặc không còn xác thực hợp lệ |
| 403 | Bị chặn bởi chính sách như Origin/CSRF; resource của người khác vẫn dùng404 |
| 404 | Không thấy hoặc không sở hữu tài nguyên |
| 409 | Revision/idempotency conflict theo contract |
| 413 / 422 | Payload quá lớn / dữ liệu nghiệp vụ không hợp lệ |
| 500 | Lỗi nội bộ; message an toàn cho client |

```json
{
  "error": {
    "code": "revision_conflict",
    "message": "Document has changed in another session.",
    "currentRevision": 3
  }
}
```

FE có thể map code thành thông báo tiếng Việt. Endpoint mới phải có ví dụ success,
invalid input, unauthorized/not-found và conflict nếu có. Thay đổi không tương
thích phải có kế hoạch version/migration và cập nhật tất cả bên sử dụng.

## 8. Invariant đặc thù document, asset và AI

- Mỗi project một document; server quản lý documentId/revision. Create sinh r1
  và snapshot r1 cùng transaction.
- Save gửi baseRevision và spec.revision bằng nhau. Server so với DB, tăng đúng1,
  ghi document + snapshot + project.updated_at cùng transaction.
- Sửa tay, edit operation, generate, apply image và restore dùng đường ghi chung
  của editing service. Không module nào tự UPDATE JSONB để bỏ qua revision/locks.
- Locks lấy từ bản đã lưu. Mở khóa và sửa thuộc tính được bảo vệ là hai lần save
  riêng theo contract hiện tại. Snapshot cũ bất biến.
- FE giữ draft khi401/409/network error; không lấy revision mới rồi tự gửi lại
  toàn bộ bản cũ. Khi save đang chạy, canvas tôn trọng readOnly.
- Asset phải tồn tại và thuộc project; bytes đang được snapshot tham chiếu không
  bị ghi đè/xóa tùy tiện. Worker trả kết quả, không tự áp dụng job cũ vào bản mới.
- Jobs dùng trạng thái/schema chung và idempotency theo project. Memory mock chỉ
  phục vụ test/spike; không ghi rằng đã có persistence/recovery khi chưa chứng minh.
- Provider AI chỉ gọi ở backend qua adapter chung. Validate output theo schema
  và nghiệp vụ; không coi output AI là lệnh được tin cậy. Ghi rõ mock/real trong demo.

## 9. Testing và kiểm tra trước PR

Test hành vi quan trọng và trường hợp lỗi; không viết test chỉ lặp lại implementation.
Go: file *_test.go, tên Test<Action><Scenario>; dùng table-driven tests khi các case
cùng cấu trúc. FE: *.test.ts/*.test.tsx; browser: *.spec.ts. Ưu tiên tìm UI theo
role/label và hành vi người dùng, không theo CSS class hoặc chi tiết nội bộ component.

| Thay đổi | Kiểm tra cần có |
|---|---|
| Service/API/DB | Unit + PostgreSQL integration đúng invariant: owner, transaction, conflict |
| Query/migration | Generate/vet; constraints, data migration và up/down trên DB test riêng |
| FE async/state | Loading, success, error, cancel, stale response và giữ draft |
| Luồng người dùng xuyên FE/BE | Browser test với API thật; phân biệt test identity với auth thật |
| Chỉ tài liệu | Rà nội dung, link và contract; không chạy lại toàn bộ test nếu không cần |

Từ backend, với toolchain đã cài theo hướng dẫn repo:

```sh
go fmt ./...
go test ./...
go vet ./...
# Khi sửa SQL/schema hoặc cấu hình sqlc:
sqlc generate
sqlc vet
```

Rà diff generated code sau generate. Integration tests cần TEST_DATABASE_URL;
test bị skip vì chưa có DB không phải bằng chứng integration pass. Browser harness
hiện có cần RUN_BROWSER_TESTS=1 và cấu hình browser theo test; không bật identity
giả trong server chạy thật.

Từ frontend:

```sh
npm ci
npm run lint
npm run typecheck
npm run test
npm run build
```

`npm ci` dùng cho checkout sạch/cài dependency theo lockfile; không cần chạy lại
mỗi lần sửa code. Trên Windows có thể dùng npm.cmd. Script test và browser harness
hiện thuộc task editor-save chưa merge; branch chưa nhận task này phải ghi rõ
check chưa có, không báo đã chạy. Khi task được merge, dùng script thống nhất.

## 10. Git, ticket và review

- Mỗi ticket một branch: feat/tvN-<task>, fix/tvN-<task>, docs/<task>.
  Tạo từ main mới nhất sau khi dependency đã merge; tránh branch chứa task không liên quan.
- Commit message: `<type>(<scope>): <mô tả ngắn>`; type phổ biến feat, fix, refactor,
  test, docs, chore. Ví dụ `feat(editing): validate scoped text operations`.
- Stage file cụ thể và xem git diff --cached. Không commit .env, secret, node_modules,
  .tools, build, output test hoặc thay đổi của người khác ngoài ticket.
- Commit/merge local không tự lên GitHub. Push branch task và mở PR để review;
  không dùng push --all hoặc force push branch dùng chung theo thói quen.
- PR nêu vấn đề, hành vi sau sửa, contract/migration ảnh hưởng, test đã chạy,
  phần chưa kiểm chứng và ảnh UI nếu hữu ích. Không ghi pass cho test bị skip.
- Ít nhất một người review trước merge theo [workflow nhóm](TEAM_WORKFLOW.md).
  Task đang được yêu cầu giữ chưa merge phải tiếp tục giữ cho đến chỉ dẫn mới.

## 11. Checklist review chung

- [ ] Đúng ticket và đúng vị trí module; không viết lại chức năng chung đã có.
- [ ] Naming/format nhất quán; type/error rõ; không any/panic/debug log tùy tiện.
- [ ] API/DTO/schema/fixture đồng bộ; không expose field DB hoặc secret.
- [ ] Auth/owner được kiểm tra; validation nghiệp vụ nằm ở backend.
- [ ] Revision/locks/transaction/snapshot giữ invariant khi có mutation document.
- [ ] FE xử lý loading/error/conflict và bảo toàn draft; cleanup async đúng.
- [ ] Test đúng phạm vi đã chạy, skip/hạn chế được ghi rõ; generated code cập nhật.
- [ ] Dependency/config/migration và docs cần thiết đi cùng PR; diff không có file thừa.
- [ ] Branch đã push, PR được review; không nhầm hoàn tất local với hoàn tất tích hợp.
