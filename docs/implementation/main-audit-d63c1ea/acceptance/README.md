# R09 / R10 / R16 — Nghiệm thu và chiến lược branch

Ngày nghiệm thu: 22/10/2026. Spec/shared contract revision: 1.
Baseline: `d63c1ea45243b40312e16366c9594a70379665ec` (`main`).
Kết luận: hoàn tất ba task trong phạm vi frontend đã chốt; không tuyên bố toàn
bộ frontend/backlog hoặc provider/PostgreSQL integration đã đạt.

## Kết quả và branch

| Task / branch local | Base | Commit | Báo cáo |
|---|---|---|---|
| R10 — Fix/r10-session-cache | main d63c1ea | 4cf424e | [R10: session/cache/history](R10.md) |
| R09 — Fix/r09-image-request-lifecycle | R10 4cf424e | bb6ebf4 | [R09: image lifecycle](R09.md) |
| R16 — Fix/r16-landing-overflow | main d63c1ea | 2fc41b7 + ec5bbe1 | [R16: responsive gallery](R16.md) |
| integration/r09-r10-r16 | R09 + merge R16 | 7786600 (merge code) | Báo cáo tổng này |

R16 độc lập; R09 là stacked branch dựa trên identity/epoch của R10. Khi tạo PR:
R10 vào main trước, R09 so với branch R10 (đổi base khi R10 merge), R16 có PR
độc lập. Branch tích hợp dùng để nghiệm thu chung; không merge vào main.
Các branch task vẫn giữ nguyên commit riêng. Đã push và mở PR ngày 22/10/2026;
chưa merge hoặc sửa Jira.

## PR đã công bố

| Task | PR | Base |
|---|---|---|
| R10 | [#29](https://github.com/hoanghaitapcode/AI-Agent-for-infographic-generation/pull/29) | main |
| R09 | [#31](https://github.com/hoanghaitapcode/AI-Agent-for-infographic-generation/pull/31) | Fix/r10-session-cache (#29) |
| R16 | [#30](https://github.com/hoanghaitapcode/AI-Agent-for-infographic-generation/pull/30) | main |

Cả ba PR đang open, không draft, không tự merge. Branch tích hợp cũng đã push để
chia sẻ báo cáo, không mở PR thứ tư trùng code.

Remote main lúc publish là `0274769` (mới hơn baseline nghiệm thu `d63c1ea`).
Merge-tree và GitHub xác nhận PR R10/R16 không conflict với main, PR R09 không
conflict với base R10 hiện tại. Tuy nhiên, tích hợp R09 vào main mới sẽ conflict
ở `frontend/src/features/images/api.ts`: cần giữ cả providerMode/capabilities
của main và optional job fields của R09, rồi chạy lại tests trước merge.
Chưa tự resolve/rebase hoặc tuyên bố nghiệm thu trên main mới; kết quả bên dưới
là local acceptance đã ghi nhận, không phải lời khẳng định CI GitHub đã xanh.

R09: bounded requests, frozen retry, manual status recovery và atomic Apply.
R10: actual identity, epoch fencing, TTL/LRU và commit invalidation đúng artifact.
R16: sửa sizing poster, giữ nội dung/focus/CTA trên landing và embedded templates.

## Verification chung trên production build tích hợp

| Gate | Kết quả thực thi cuối |
|---|---|
| npm.cmd run build | PASS, fresh Next production build + TypeScript |
| npm.cmd run typecheck | PASS, explicit route typegen + tsc |
| npm.cmd run lint | PASS, exit 0 |
| npm.cmd test | PASS, 27 files / 203 tests |
| generation Playwright suite | PASS, 16/16 |
| gallery-responsive Playwright suite | PASS, 10/10; 88 layout combinations + 16 focus flows |
| Existing responsive auth/i18n case | PASS, trong full auth suite bên dưới |
| Full existing auth/i18n suite | 10 PASS / 8 FAIL ngoài scope, không bỏ/skip |
| Existing landing.spec.ts | 1 PASS / 2 FAIL copy cũ, không bỏ/skip |

Commands chạy từ `frontend`, server cục bộ `http://127.0.0.1:18083`:

```powershell
npm.cmd test
npm.cmd run lint
npm.cmd run typecheck
npm.cmd run build
npm.cmd run start -- --hostname 127.0.0.1 --port 18083

$env:GENERATION_BASE_URL='http://127.0.0.1:18083'
npx.cmd playwright test --config tests/generation/playwright.config.mts --output=test-results/acceptance-generation
$env:LANDING_BASE_URL='http://127.0.0.1:18083'
npx.cmd playwright test --config tests/landing/playwright.config.mts gallery-responsive.spec.ts --output=test-results/acceptance-gallery
$env:AUTH_BASE_URL='http://127.0.0.1:18083'
npx.cmd playwright test --config tests/auth/playwright.config.mts --output=test-results/acceptance-auth
npx.cmd playwright test --config tests/landing/playwright.config.mts landing.spec.ts --output=test-results/acceptance-old-landing
```

Chrome/Windows, HTTP fixtures với UUID/data giả, không gọi upstream trả phí.
Build/server/typecheck cần escalation cho native SWC cache ownership; không đổi
dependency/config để che lỗi môi trường. Backend Go/DB/provider: not_run vì
không thuộc ba patch frontend này.

Screenshots success/recovery, mobile/desktop focus và traces lỗi cũ nằm trong
các output directories trên; đã kiểm tra trực quan success/recovery editor và
focus 390/1440. Generated PNG/trace không commit; commands tái tạo được.

## Acceptance audit theo spec

- R09-AC01: T01–T06 PASS qua panel + real HTTP adapters/fake timers: deadlines
  15/30/10s, poll settlement1.5s/budget180s, synchronous double-submit fence,
  frozen retry, scope/session change và unmount/late responses.
- R09-AC02: T07/T08 PASS: 409/locked/deleted/dirty/revision changed giữ draft;
  enhance/upload401/503/422 giữ input, safe errors và không automatic POST retry.
  AC03: T09 PASS trên artifact editor thật vi/en, một scoped PUT, saved2/historyr2.
- R10-AC01: T01–T04 PASS: user/artifact/legacy isolation, JSON tuple, 30s TTL,
  32-scope/8-snapshot LRU, logout/account-switch epoch chống rehydrate.
- R10-AC02: T05/T06 PASS: save/apply/restore invalidation không rollback commit
  khi history503; immutable preview tách draft. Restore ở history seam, không
  tuyên bố đã sửa ownership R01. AC03: T07/T08 PASS trên actual session/routes.
- R16-AC01: T01 từ root466/viewport390 trước patch thành390 sau patch, không mask root.
  AC02: T02–T06 PASS ở 11 widths × vi/en × light/dark × 2 routes, poster/text
  bounds, preferred desktop aspect và keyboard focus 390/1440; normal motion có
  case riêng. AC03: T07 existing responsive assertion PASS, không skip/soften.

Các bảng Tnn và root cause/red→green riêng nằm trong ba báo cáo task. Gallery
cards là preview tĩnh; action tương tác được kiểm là filter và link demo, không
tuyên bố card có một CTA tương tác mà markup không cung cấp.

## Lỗi ngoài scope còn lại

Existing tests giữ nguyên so với baseline (`git diff d63c1ea -- frontend/tests/auth
frontend/tests/landing/landing.spec.ts` rỗng). Kết quả cuối không được che:

- 2 auth logout cases tìm nút Đăng xuất trực tiếp nhưng UI đặt trong account dialog.
  Luồng AccountDialog thật được regression R10 mới mở dialog rồi logout/login, PASS.
- 4 auth failure cases dùng role=alert quá rộng, khớp toast lẫn Next route announcer.
- 1 English auth case tìm alert trong form nhưng lỗi hiện bằng toast.
- 1 language/gallery case chờ heading `Numbers that tell a story` đã đổi.
- 2 landing cases chờ copy `Ý tưởng của bạn` / `Những con số biết kể chuyện` đã đổi.
- Các browser cases cũ/layout-only không fixture mọi endpoint; server log có GET
  project/auth tới backend local không chạy và ECONNREFUSED. Không coi chúng là
  bằng chứng E2E với backend/DB; các regression generation/session dùng HTTP fixtures.
- R01 restore callback baseline còn updateDraft/save; R12 sidebar còn copy hardcoded;
  R13 transport orchestration và R03/R04 backend guarantees không triển khai ở đây.
- Frozen panel attempt nằm trong memory lifetime; không claim resume sau browser reload.
  Abort/Stop tracking không đồng nghĩa server cancellation.

## Skill và git audit

Người dùng đã xác nhận seams theo spec. Matt `diagnosing-bugs` dùng cho red-capable
repro/hypotheses, `codebase-design` cho scope/lifetime seam và `tdd` cho từng
vertical red→green slice. Không tạo framework hoặc refactor transport rộng.

Chỉ commit frontend code/messages/tests và acceptance reports cần thiết. Audit:
`git diff --name-only d63c1ea HEAD`, staged diff/check và git log từng commit.
`main` local vẫn d63c1ea; remote main được đọc, không bị sửa. Không stage hoặc chỉnh thêm các file dirty có sẵn:
.gitignore, frontend/AGENTS.md, backend/AGENTS.md, SCRUM-R01-R16-upload.zip,
_upload, backlog/spec còn untracked. Không dùng add . / add -A / stash / reset.

Hash SHA256 trước/sau của hai tracked dirty files không đổi:

- .gitignore: F8B89D4D555462CF4257349FA2F12133D089217BB8618F29D97E89D7B294B704
- frontend/AGENTS.md: D567C1C5AFE3915D8A0E6DF3FA00502A745E3205240BEC4922152F09C7D267C8
