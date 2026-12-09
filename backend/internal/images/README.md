# Bàn giao TV3 · Lịch sử phiên bản ảnh

Migration `00012_image_versions.sql` chạy backfill trong cùng giao dịch với việc bật ghi phiên bản mới. PostgreSQL báo số job chuyển được và số job thành công bị bỏ qua do thiếu liên kết. Thứ tự backfill dựa trên `jobs.updated_at` và dùng `jobs.id` khi trùng thời điểm. Mỗi job thành công có một phiên bản, kể cả những job dùng chung một asset do gộp nội dung trùng nhau.

| Luồng | Hợp đồng |
|---|---|
| Đọc lịch sử | `GET /api/v1/projects/{projectId}/artifacts/{artifactId}/image-versions?limit=20&before=…`. Kết quả gồm `items` từ mới đến cũ và `nextBefore`. Truyền lại `nextBefore` để tải trang kế tiếp. |
| Áp dụng | `POST /api/v1/projects/{projectId}/artifacts/{artifactId}/image-versions/{versionId}/apply`, body gồm `targetId` và `baseRevision`. Trả tài liệu sau commit. Revision cũ trả `409 revision_conflict`. |
| Bàn giao TV1 | Gọi `images.Service.ResolveSourceVersion` với owner, project, artifact và `sourceVersionId`. Job `edit_image` ghi `sourceAssetId` và `parentVersionId` đã xác thực vào `jobs.request_payload` khi đặt job. Với nguồn upload, ghi `sourceAssetId` và để trống `parentVersionId`. Trên web, `useImageVersions().selected` có đủ ID phiên bản và asset để chuyển vào form. |
| Bàn giao TV4 | `images.Service.GetJobStatus` và `GET /api/v1/jobs/{jobId}` cung cấp `versionId` khi ảnh đã được lưu vào lịch sử. Job tạo qua MCP đi qua cùng bước hoàn tất với job trên web. |

## Dữ liệu mẫu để nghiệm thu I1

| Artifact | Phiên bản | Thao tác | Nguồn |
|---|---|---|---|
| A của tài khoản A | V1 | `generate` | |
| A của tài khoản A | V2 | `edit` | V1 của artifact A |
| A của tài khoản A | V3 | `edit` | V1 của artifact A |
| B của tài khoản A | V1 | `generate` | |

Thử dùng V1 của artifact B làm nguồn cho artifact A, rồi đọc lịch sử artifact A bằng tài khoản B. Cả hai trường hợp trả `404`. Bộ kiểm thử Go dựng các bản ghi có quan hệ này trên PostgreSQL. Ca chỉnh bằng prompt qua form chạy khi tích hợp I1 với TV1.

## Chạy kiểm thử

- Ở backend, cấu hình `TEST_DATABASE_URL` trỏ đến DB kiểm thử riêng đã chạy migration rồi chạy `go test ./...`. Các ca tập trung gồm backfill, hoàn tất song song, giữ staging khi ghi phiên bản thất bại, khởi động lại worker và phiên bản của artifact đầu ra batch.
- Ở frontend, chạy `npm test`, `npm run typecheck` và Playwright với cấu hình `tests/generation/playwright.config.mts`. Ca `studio-workflow.spec.ts` kiểm tra tạo V1–V3, đổi ảnh đang xem khi job chạy, tải thêm ảnh cũ và áp dụng trên revision hiện hành.
