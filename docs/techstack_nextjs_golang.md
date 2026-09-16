# TECH STACK ĐỀ XUẤT — INFOCRAFT VI

Cập nhật 14/09/2026. FE theo yêu cầu: Next.js/React. Backend nghiệp vụ: Go. Đây là lựa chọn kiến trúc đề xuất; chưa cài đặt hay kiểm thử tương thích trong dự án. Chốt phiên bản cụ thể sau một thử nghiệm nhỏ đầu tuần 1 và lưu lockfile/go.mod.

## 1. Lựa chọn chính

| Lớp | Công nghệ đề xuất | Dùng cho việc gì | Thời điểm |
|---|---|---|---|
| FE | Next.js App Router + React + TypeScript | Routing, trang dự án, giao diện editor | Ngày đầu |
| UI | Tailwind CSS + shadcn/ui | Form, dialog, tabs, menu và bảng thuộc tính | Ngày đầu; chỉ thêm component cần dùng |
| Editor | Fabric.js | Text, shape, image, chọn/kéo/resize và adapter canvas | Tuần 1 |
| State cục bộ | Zustand | Document đang sửa, đối tượng chọn, zoom và trạng thái editor | Tuần 1 |
| Dữ liệu từ API | TanStack Query | Fetch/mutation, cache dự án, lịch sử và polling job | Tuần 1–2 |
| Backend HTTP | Go + chi + net/http | REST API, middleware, handler theo tính năng | Ngày đầu |
| Database | PostgreSQL | Người dùng/quyền, dự án, dữ liệu biểu đồ, revision và job | Ngày đầu |
| SQL | pgx + sqlc | Kết nối DB và Go code có kiểu từ câu SQL | Tuần 1; bắt đầu vài truy vấn đơn giản |
| Migration | Goose với migration SQL | Quản lý thay đổi schema theo phiên bản | Tuần 1 |
| Background jobs | River bản mã nguồn mở + PostgreSQL | Tác vụ sinh ảnh, retry và tiếp tục xử lý sau restart | Tuần 2–3 |
| Lưu ảnh | AssetStore interface; thư mục có volume ở local, kho tương thích S3 khi host | Lưu bytes ảnh bền vững, trả assetId | Tuần 1–3 |
| AI | Text LLM có JSON/structured output + GPTi2 Store | Phân tích nội dung/lệnh và sinh/sửa minh họa | Tuần 1 kiểm chứng |
| Chart | SVG sinh từ dữ liệu bằng bộ dựng giới hạn của ứng dụng | Bar chart và ô số liệu cho MVP | Tuần 4 trở đi |
| API contract | OpenAPI + JSON Schema | HTTP contract, payload document và phản hồi AI | Tuần 1 |
| Kiểm tra | Go testing/httptest, Vitest, Playwright | Logic/handler, TS thuần và các luồng E2E quan trọng | Bổ sung cùng tính năng |
| Vận hành | Docker Compose + reverse proxy Caddy; GitHub Actions nếu repo dùng GitHub | Chạy FE/API/worker/DB, HTTPS khi host, build/test | Local tuần 1, CI tuần 1–2, host trước demo cuối |

Chọn chi vì gần với net/http và đủ cho REST module nhỏ; không cần học đồng thời Gin/Fiber/chi. SQL viết rõ giúp các thành viên học chung mô hình dữ liệu; sqlc giảm việc tự viết lớp truy vấn lặp lại. Các nhận định về độ phù hợp là lựa chọn thiết kế của proposal. Xem [chi](https://github.com/go-chi/chi) và [sqlc](https://sqlc.dev/).

## 2. Next.js và React sử dụng cùng nhau

Next.js là framework dùng React; nhóm làm một ứng dụng Next.js chứa các component React. Không tạo thêm một dự án React SPA chỉ để chứa editor.

Các màn hình cần state, event và browser API dùng Client Components. Canvas là một phần như vậy: đặt ranh giới client rõ và nạp thư viện phụ thuộc DOM trong ngữ cảnh trình duyệt; không giả định chỉ thêm `use client` sẽ làm mọi thư viện chỉ chạy ở browser. Cần thử server rendering, import và hydration sớm. Trang ít tương tác có thể dùng Server Components. [Tài liệu Next.js](https://nextjs.org/docs/app/getting-started/server-and-client-components)

Phân vai trong ứng dụng: Next.js trình bày; Go chịu trách nhiệm quyền, validation, lưu trữ, orchestration, LLM và GPTi2. Không nhân đôi nghiệp vụ bằng Server Actions và Go handlers. Nếu Next server cần lấy dữ liệu thì gọi API Go, không truy cập DB trực tiếp.

## 3. Canvas, state và export

DocumentSpec là dữ liệu chuẩn; Fabric là adapter render/tương tác. Mọi phần tử có ID ổn định. Thao tác canvas biến thành operation, đi qua logic client để phản hồi nhanh và validation backend trước khi lưu.

Zustand quản lý bản nháp hiện tại, selection và công cụ. TanStack Query quản lý dữ liệu server, mutation và job polling; refetch không được tự ghi đè document đang chỉnh sửa. Hai thư viện có trách nhiệm khác nhau, không lưu hai bản document cùng có quyền cập nhật. [TanStack Query](https://tanstack.com/query/latest/docs/framework/react/overview), [Zustand](https://github.com/pmndrs/zustand)

Với Fabric cần thử text tiếng Việt, font, image alpha, chọn layer, export và load lại tài liệu trước khi chốt phiên bản. [Fabric.js](https://www.fabricjs.com/docs/)

MVP dùng bar chart/ô chỉ số dựng từ dữ liệu bằng các phần tử SVG hoặc canvas theo bộ dựng giới hạn. Không để mô hình ảnh vẽ số liệu. Nếu cần nhiều loại biểu đồ sau MVP, cân nhắc adapter Vega-Lite; không thêm ngay cả hai bộ dựng. [Vega-Lite](https://vega.github.io/vega-lite/)

PNG xuất từ cùng renderer và snapshot đã duyệt; chờ font/asset sẵn sàng. PDF giai đoạn đầu có thể chứa ảnh PNG chất lượng phù hợp, phải ghi rõ đây là PDF raster, chữ không tự trở thành vector/editable. Nếu cần PDF vector hoặc chữ chọn được, đó là yêu cầu bổ sung cần thử riêng. Không hứa PDF vector chỉ vì editor có text layer.

## 4. Backend và dữ liệu

Một repo, một backend Go chia module nghiệp vụ: projects, generation, editing, images, datasets, versions. API và worker có thể là hai tiến trình từ cùng codebase. Lớp handler nhận HTTP, service xử lý nghiệp vụ, repository truy cập DB; không cần nhiều tầng abstraction chỉ để tăng số file.

PostgreSQL: bảng quan hệ cho chủ sở hữu, quyền, revision, assets, jobs, usage; JSONB cho snapshot có cấu trúc. Revision, foreign key và transaction vẫn được kiểm tra rõ, không nhét mọi dữ liệu vào một JSON lớn. JSONB không giữ thứ tự key và khoảng trắng như JSON text, nên diff so theo trường/ngữ nghĩa; nếu cần hash phải chuẩn hóa biểu diễn trước. [PostgreSQL JSON types](https://www.postgresql.org/docs/current/datatype-json.html)

pgx thực hiện truy cập PostgreSQL; sqlc sinh lớp truy vấn từ SQL; Goose chạy migration. Schema/migration là tài sản chung; tránh hai người sửa cùng migration đã áp dụng. Mọi thay đổi mới dùng migration mới theo quy ước nhóm. [pgx](https://github.com/jackc/pgx), [Goose](https://github.com/pressly/goose)

Go dùng cookie session có trạng thái lưu server cho web nếu nhóm cần tài khoản. Session ID phải ngẫu nhiên, cookie có HttpOnly/Secure khi dùng HTTPS và chính sách SameSite thích hợp; kiểm tra quyền trên mỗi API và chống CSRF cho mutation. Demo đầu tiên có thể dùng user seed trong môi trường local, không biến cơ chế đó thành xác thực cho website công khai.

## 5. Jobs và asset

Đề xuất River dùng PostgreSQL, giúp nhóm tập trung vào workflow thay vì tự xây toàn bộ hàng đợi. Job có thể được thử lại nên tác vụ vẫn cần idempotency; hàng đợi không tự bảo đảm mỗi lệnh HTTP ra GPTi2 chỉ xảy ra một lần. [River docs](https://riverqueue.com/docs)

Lưu một generation record của ứng dụng: logical request ID, idempotency key, provider job ID, trạng thái, targetId và baseRevision. River điều phối chạy/tiếp tục công việc; record này theo dõi nghiệp vụ và đối soát chi phí. Không duy trì hai hàng đợi cạnh tranh nhau.

Submit một lần theo idempotency key đã lưu, rồi poll bằng job ID; tác vụ poll có thể lên lịch lại thay vì giữ HTTP request người dùng. Worker retry dùng lại thông tin cũ. Cần tải ảnh về AssetStore trước khi báo asset sẵn sàng. Bytes bất biến và version tham chiếu asset cũ; không ghi đè ảnh để tiết kiệm đường dẫn.

Local dùng thư mục có Docker volume và API asset được kiểm soát quyền. Khi triển khai, có thể dùng kho S3-compatible qua cùng interface; chọn nhà cung cấp theo điều kiện nhóm ở thời điểm host. Cần kiểm tra URL truy cập, CORS nếu tải ảnh từ origin khác và quyền tải để export canvas không bị lỗi.

MVP dùng polling API nội bộ cho trạng thái job. Chỉ thêm SSE khi polling gây vấn đề đo được. Không cần Redis riêng nếu River/PostgreSQL đã đủ cho tải demo; cũng chưa cần Kafka hoặc Kubernetes.

## 6. AI và kiểm chứng

Một text provider adapter dùng chung cho ContentSpec, EditOperation và gợi ý chart. Chọn model bằng tập development nhỏ đo tiếng Việt, JSON hợp lệ, độ trễ và giá; không khóa model dựa trên tên quảng cáo. Phản hồi JSON đúng schema vẫn phải kiểm tra nội dung, nguồn, target, quyền và scope.

Một image provider adapter dùng GPTi2. Tài liệu người dùng cung cấp là cơ sở ban đầu; request shape, transparent, idempotency và async cần kiểm chứng thực tế. Provider keys chỉ ở Go/worker, không có trong browser bundle.

Không cần LangChain, hệ nhiều agent, Python service hoặc vector DB để hoàn thành MVP hiện tại. Go có thể gọi HTTP tới các provider; thêm công nghệ mới chỉ khi có yêu cầu hoặc kết quả đo chứng minh cần thiết.

## 7. Repository và cách chia file

```text
frontend/
  src/app/
  src/features/projects/
  src/features/generation/
  src/features/editor/
  src/features/images/
  src/features/data-versions/
  src/components/ui/
  src/lib/api/
  src/lib/document/
backend/
  cmd/api/
  cmd/worker/
  internal/projects/
  internal/generation/
  internal/editing/
  internal/images/
  internal/datasets/
  internal/versions/
  internal/platform/
  db/migrations/
  db/queries/
contracts/
  openapi.yaml
  schemas/
  fixtures/
deploy/
docs/
```

Cấu trúc trên là đề xuất, chưa được tạo. Mỗi thành viên sửa feature của mình ở cả FE và BE. Module chung được review theo ảnh hưởng; không sao chép provider client hoặc validator vào từng feature.

## 8. Kiểm tra, môi trường và tiêu chí chốt stack

Go test/httptest cho handler, quyền, operation, locks, revision và worker orchestration; Vitest cho logic TS có giá trị như chuyển đổi document hoặc tính layout; Playwright cho luồng tạo/sửa/restore/export. Không dùng unit test đơn thuần để kết luận toàn bộ Server Components hoạt động; kiểm tra bằng build và luồng trình duyệt phù hợp. [Playwright](https://playwright.dev/docs/intro)

CI tối thiểu: kiểm tra kiểu/build FE, Go build/test, test TS phù hợp và migration trên DB tạm khi có thay đổi schema. Dùng provider giả lập ở CI để ổn định; API smoke test thật thực hiện có chủ đích với ngân sách riêng. Phân biệt rõ kết quả hai loại test.

Local chạy bằng Docker Compose hoặc FE/Go trên máy và DB trong Docker. Host demo chạy reverse proxy, Next, Go API, Go worker và PostgreSQL; lưu volume/asset và cấu hình backup. Chốt image/dependency version, không dùng tag tự thay đổi cho buổi bảo vệ. [Docker Compose](https://docs.docker.com/compose/), [Caddy reverse proxy](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy)

Trong tuần 1 phải kiểm chứng: Next import canvas không lỗi SSR/hydration; font tiếng Việt render/export đúng; một request FE → Go → PostgreSQL; một migration; tạo/poll job River; gọi text LLM và GPTi2 khi có key; chạy lại môi trường theo README. Những mục chưa đạt được ghi thành blocker kỹ thuật và có người phụ trách.

## 9. Nguồn tài liệu bổ sung

- [shadcn/ui](https://ui.shadcn.com/docs): nền tảng component UI được đề xuất.
- [Tailwind CSS](https://tailwindcss.com/docs/installation/framework-guides/nextjs): tích hợp styling vào Next.js.
- [OpenAPI specification](https://spec.openapis.org/oas/latest.html): hợp đồng API.
- [Vitest](https://vitest.dev/guide/): kiểm tra logic TypeScript.

Không cần học tất cả thư viện trước khi bắt đầu. Làm một luồng nhỏ với Next.js, Go và PostgreSQL trước, sau đó thêm canvas, AI, job và test theo từng ticket. Mỗi thành viên trực tiếp làm đủ các lớp trong tính năng được giao.

