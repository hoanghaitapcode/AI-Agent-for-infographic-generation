import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { renderWithI18n as render } from "@/i18n/testing";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { VersionAPIError } from "../api";
import { versionCache } from "../cache";
import { VersionHistoryPanel } from "../components/VersionHistoryPanel";
import type { VersionAPI, VersionListResponse } from "../types";
import type { DocumentSpec } from "../../editor/types";

afterEach(cleanup);

const mockSnapshotR1: DocumentSpec = {
  schemaVersion: 1,
  documentId: "99999999-9999-9999-9999-999999999999",
  revision: 1,
  canvas: { width: 1080, height: 1440, backgroundColor: "#ffffff" },
  theme: { fontFamily: "Roboto", primaryColor: "#2563eb" },
  elements: [
    {
      id: "elem-r1",
      kind: "text",
      role: "heading",
      text: "Bản thảo r1 ban đầu",
      frame: { x: 40, y: 40, width: 300, height: 50 },
      locks: { position: false, size: false, content: false },
      style: {
        fontSize: 28,
        fontWeight: "600",
        color: "#0f172a",
        textAlign: "left",
      },
    },
  ],
};

const mockSnapshotR2: DocumentSpec = {
  schemaVersion: 1,
  documentId: "99999999-9999-9999-9999-999999999999",
  revision: 2,
  canvas: { width: 1080, height: 1440, backgroundColor: "#f8fafc" },
  theme: { fontFamily: "Roboto", primaryColor: "#059669" },
  elements: [
    {
      id: "elem-r2-text",
      kind: "text",
      role: "heading",
      text: "Bản sửa đổi r2 cập nhật",
      frame: { x: 40, y: 40, width: 350, height: 60 },
      locks: { position: false, size: false, content: false },
      style: {
        fontSize: 32,
        fontWeight: "700",
        color: "#0f172a",
        textAlign: "left",
      },
    },
    {
      id: "elem-r2-shape",
      kind: "shape",
      shapeType: "rectangle",
      frame: { x: 40, y: 120, width: 200, height: 100 },
      locks: { position: false, size: false, content: false },
      style: {
        fill: "#10b981",
        stroke: "#047857",
        strokeWidth: 2,
      },
    },
  ],
};

describe("VersionHistoryPanel (Acceptance Criteria)", () => {
  beforeEach(() => {
    versionCache.clear();
  });

  // AC 1: List revision giảm dần, tải thêm đúng phân trang; snapshot r1/r2 trả nội dung đúng.
  it("AC 1: Hiển thị danh sách revision giảm dần, phân trang tải thêm, và xem đúng snapshot r1/r2", async () => {
    const mockApi: VersionAPI = {
      list: vi.fn(async (_projectId, options) => {
        const offset = options?.offset ?? 0;
        if (offset === 0) {
          return {
            items: [
              { revision: 2, createdAt: "2026-10-03T10:00:00Z" },
              { revision: 1, createdAt: "2026-10-03T09:00:00Z" },
            ],
            limit: 2,
            offset: 0,
          } as VersionListResponse;
        }
        return {
          items: [{ revision: 0, createdAt: "2026-10-03T08:00:00Z" }],
          limit: 2,
          offset,
        } as VersionListResponse;
      }),
      get: vi.fn(async (_projectId, revision) => {
        if (revision === 1) return mockSnapshotR1;
        if (revision === 2) return mockSnapshotR2;
        throw new Error("Not found");
      }),
      restore: vi.fn(),
    };

    render(
      <VersionHistoryPanel
        projectId="test-proj-1"
        userId="user-test"
        pageSize={2}
        api={mockApi}
      />
    );

    // 1. Kiểm tra danh sách hiển thị giảm dần (r2 trước r1)
    await waitFor(() => {
      expect(screen.getByText("Phiên bản r2")).toBeTruthy();
      expect(screen.getByText("Phiên bản r1")).toBeTruthy();
    });

    const items = screen.getAllByText(/Phiên bản r\d/);
    expect(items[0].textContent).toContain("Phiên bản r2");
    expect(items[1].textContent).toContain("Phiên bản r1");

    // 2. Tải thêm đúng phân trang
    const loadMoreButton = screen.getByRole("button", {
      name: "Tải thêm phiên bản cũ hơn",
    });
    expect(loadMoreButton).toBeTruthy();
    fireEvent.click(loadMoreButton);

    await waitFor(() => {
      expect(mockApi.list).toHaveBeenCalledWith(
        "test-proj-1",
        { limit: 2, offset: 2 },
        expect.any(AbortSignal)
      );
    });

    // 3. Xem trước snapshot r2 trả nội dung đúng
    const previewButtons = screen.getAllByRole("button", {
      name: /Xem trước phiên bản r2/,
    });
    fireEvent.click(previewButtons[0]);

    await waitFor(() => {
      expect(
        screen.getByRole("dialog", { name: "Xem trước phiên bản r2" })
      ).toBeTruthy();
      expect(screen.getByRole("img", { name: "Xem trước phiên bản r2" })).toBeTruthy();
      expect(screen.getByText(/"Bản sửa đổi r2 cập nhật"/)).toBeTruthy();
      expect(screen.getByText("2 lớp")).toBeTruthy();
    });
  });

  // AC 2: Preview không thay draft/current document, không tăng revision; đóng preview trở về draft.
  it("AC 2: Preview snapshot không làm thay đổi bản nháp hiện tại và đóng preview an toàn", async () => {
    const mockApi: VersionAPI = {
      list: vi.fn(async () => ({
        items: [{ revision: 1, createdAt: "2026-10-03T09:00:00Z" }],
        limit: 20,
        offset: 0,
      })),
      get: vi.fn(async () => mockSnapshotR1),
      restore: vi.fn(),
    };

    render(
      <VersionHistoryPanel
        projectId="test-proj-2"
        userId="user-test"
        api={mockApi}
      />
    );

    await waitFor(() => {
      expect(screen.getByText("Phiên bản r1")).toBeTruthy();
    });

    // Mở preview r1
    const previewBtn = screen.getByRole("button", {
      name: "Xem trước phiên bản r1",
    });
    fireEvent.click(previewBtn);

    // Modal preview xuất hiện với cảnh báo chỉ đọc
    await waitFor(() => {
      expect(
        screen.getByRole("dialog", { name: "Xem trước phiên bản r1" })
      ).toBeTruthy();
      expect(screen.getByText("Chỉ đọc")).toBeTruthy();
    });

    // Đóng preview
    const closeBtn = screen.getByRole("button", { name: "Đóng xem trước" });
    fireEvent.click(closeBtn);

    // Modal biến mất, trở về bình thường
    await waitFor(() => {
      expect(
        screen.queryByRole("dialog", { name: "Xem trước phiên bản r1" })
      ).toBeNull();
    });
  });

  // AC 3: 401/404 và lỗi tải có thông báo; cache của project/user cũ không lộ sang phiên khác.
  it("AC 3: Hiển thị thông báo khi gặp lỗi 401/404 và cách ly cache giữa các tài khoản", async () => {
    const mockApiError: VersionAPI = {
      list: vi.fn(async () => {
        throw new VersionAPIError(401, "unauthenticated", "unauthorized");
      }),
      get: vi.fn(async () => {
        throw new VersionAPIError(404, "not_found", "not found");
      }),
      restore: vi.fn(),
    };

    render(
      <VersionHistoryPanel
        projectId="test-proj-3"
        userId="user-test"
        api={mockApiError}
      />
    );

    // Hiển thị thông báo lỗi 401 rõ ràng (localized từ error code, không in raw message)
    await waitFor(() => {
      expect(
        screen.getByText("Cần xác thực phiên để xem lịch sử.")
      ).toBeTruthy();
    });

    // Kiểm tra cache cách ly: dữ liệu user-A không tồn tại ở user-B
    versionCache.set({ userId: "user-A", projectId: "proj-X", artifactId: null, sessionEpoch: 0 }, {
      versions: [{ revision: 5, createdAt: "2026-10-03T10:00:00Z" }],
      hasMore: false,
      offset: 1,
      snapshots: new Map(),
    });
    expect(versionCache.get({ userId: "user-B", projectId: "proj-X", artifactId: null, sessionEpoch: 0 })).toBeUndefined();
  });

  // AC 4: Refresh history sau save chỉ cập nhật list, không ghi đè canvas draft.
  it("AC 4: Nút làm mới chỉ cập nhật danh sách phiên bản", async () => {
    let callCount = 0;

    const mockApi: VersionAPI = {
      list: vi.fn(async () => {
        callCount++;
        if (callCount === 1) {
          return {
            items: [{ revision: 1, createdAt: "2026-10-03T09:00:00Z" }],
            limit: 20,
            offset: 0,
          };
        }
        return {
          items: [
            { revision: 2, createdAt: "2026-10-03T10:00:00Z" },
            { revision: 1, createdAt: "2026-10-03T09:00:00Z" },
          ],
          limit: 20,
          offset: 0,
        };
      }),
      get: vi.fn(async () => mockSnapshotR1),
      restore: vi.fn(),
    };

    render(
      <VersionHistoryPanel
        projectId="test-proj-4"
        userId="user-test"
        api={mockApi}
      />
    );

    await waitFor(() => {
      expect(screen.getByText("Phiên bản r1")).toBeTruthy();
      expect(screen.queryByText("Phiên bản r2")).toBeNull();
    });

    // Nhấn nút Làm mới (simulate refresh sau khi Save tạo ra r2)
    const refreshBtn = screen.getByRole("button", {
      name: "Làm mới lịch sử phiên bản",
    });
    fireEvent.click(refreshBtn);

    // Danh sách được cập nhật thêm r2
    await waitFor(() => {
      expect(screen.getByText("Phiên bản r2")).toBeTruthy();
      expect(screen.getByText("Phiên bản r1")).toBeTruthy();
    });

    expect(mockApi.list).toHaveBeenCalledTimes(2);
  });

  // W2-TV4-03 AC: Yêu cầu người dùng xác nhận trước khi thay draft; hủy bỏ không gọi API
  it("W2-TV4-03 AC: Người dùng phải xác nhận trước khi thay draft; bấm Hủy bỏ giữ nguyên trạng thái", async () => {
    const mockRestore = vi.fn();
    const mockOnRestoreSuccess = vi.fn();

    const mockApi: VersionAPI = {
      list: vi.fn(async () => ({
        items: [{ revision: 1, createdAt: "2026-10-03T09:00:00Z" }],
        limit: 20,
        offset: 0,
      })),
      get: vi.fn(async () => mockSnapshotR1),
      restore: mockRestore,
    };

    render(
      <VersionHistoryPanel
        projectId="test-proj-restore-1"
        userId="user-test"
        baseRevision={5}
        api={mockApi}
        onRestoreSuccess={mockOnRestoreSuccess}
      />
    );

    await waitFor(() => {
      expect(screen.getByText("Phiên bản r1")).toBeTruthy();
    });

    // Mở preview r1
    fireEvent.click(screen.getByRole("button", { name: "Xem trước phiên bản r1" }));

    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Khôi phục bản này (r1)" })).toBeTruthy();
    });

    // Bấm nút khôi phục
    fireEvent.click(screen.getByRole("button", { name: "Khôi phục bản này (r1)" }));

    // Hiển thị khung xác nhận thay thế bản nháp với thông tin revision mới r6
    await waitFor(() => {
      expect(screen.getByText("Xác nhận khôi phục phiên bản r1")).toBeTruthy();
      expect(screen.getByText(/thay thế bản nháp hiện tại/)).toBeTruthy();
      expect(screen.getByRole("button", { name: "Xác nhận thay thế bản nháp" })).toBeTruthy();
      expect(screen.getByRole("button", { name: "Hủy bỏ" })).toBeTruthy();
    });

    // Bấm Hủy bỏ
    fireEvent.click(screen.getByRole("button", { name: "Hủy bỏ" }));

    // Modal trở lại trạng thái xem trước ban đầu, API restore không bị gọi
    await waitFor(() => {
      expect(screen.queryByText("Xác nhận khôi phục phiên bản r1")).toBeNull();
      expect(screen.getByRole("button", { name: "Khôi phục bản này (r1)" })).toBeTruthy();
    });
    expect(mockRestore).not.toHaveBeenCalled();
    expect(mockOnRestoreSuccess).not.toHaveBeenCalled();
  });

  // W2-TV4-03 AC: Current r5 restore source r1 tạo r6; cập nhật draft và làm mới history
  it("W2-TV4-03 AC: Khôi phục r1 từ bản hiện tại r5 thành r6 thành công, cập nhật draft và làm mới danh sách", async () => {
    const mockSnapshotR6: DocumentSpec = {
      ...mockSnapshotR1,
      revision: 6,
    };

    let listCount = 0;
    const mockList = vi.fn(async () => {
      listCount++;
      if (listCount === 1) {
        return {
          items: [{ revision: 5, createdAt: "2026-10-03T11:00:00Z" }, { revision: 1, createdAt: "2026-10-03T09:00:00Z" }],
          limit: 20,
          offset: 0,
        };
      }
      return {
        items: [
          { revision: 6, createdAt: "2026-10-03T12:00:00Z" },
          { revision: 5, createdAt: "2026-10-03T11:00:00Z" },
          { revision: 1, createdAt: "2026-10-03T09:00:00Z" },
        ],
        limit: 20,
        offset: 0,
      };
    });

    const mockRestore = vi.fn(async () => mockSnapshotR6);
    const mockOnRestoreSuccess = vi.fn();

    const mockApi: VersionAPI = {
      list: mockList,
      get: vi.fn(async () => mockSnapshotR1),
      restore: mockRestore,
    };

    render(
      <VersionHistoryPanel
        projectId="test-proj-restore-2"
        userId="user-test"
        baseRevision={5}
        api={mockApi}
        onRestoreSuccess={mockOnRestoreSuccess}
      />
    );

    await waitFor(() => {
      expect(screen.getByText("Phiên bản r5")).toBeTruthy();
    });

    // Mở preview r1
    fireEvent.click(screen.getByRole("button", { name: "Xem trước phiên bản r1" }));

    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Khôi phục bản này (r1)" })).toBeTruthy();
    });

    // Bấm nút khôi phục và xác nhận
    fireEvent.click(screen.getByRole("button", { name: "Khôi phục bản này (r1)" }));

    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Xác nhận thay thế bản nháp" })).toBeTruthy();
    });

    fireEvent.click(screen.getByRole("button", { name: "Xác nhận thay thế bản nháp" }));

    // Gọi đúng API với sourceRevision=1, baseRevision=5
    await waitFor(() => {
      expect(mockRestore).toHaveBeenCalledWith("test-proj-restore-2", 1, 5, expect.any(AbortSignal));
      expect(mockOnRestoreSuccess).toHaveBeenCalledWith(mockSnapshotR6);
    });

    // Modal đóng và danh sách được làm mới hiển thị r6
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(screen.getByText("Phiên bản r6")).toBeTruthy();
    });
  });

  // W2-TV4-03 AC: Nếu restore đụng thuộc tính hiện đang khóa thì trả 422; UI hướng dẫn mở khóa và giữ draft cũ
  it("W2-TV4-03 AC: Restore đụng lock trả 422 hiển thị hướng dẫn mở khóa và không thay thế draft", async () => {
    const mockRestoreError = vi.fn(async () => {
      throw new VersionAPIError(
        422,
        "invalid_document",
        "lock violation: element position locked"
      );
    });
    const mockOnRestoreSuccess = vi.fn();

    const mockApi: VersionAPI = {
      list: vi.fn(async () => ({
        items: [{ revision: 1, createdAt: "2026-10-03T09:00:00Z" }],
        limit: 20,
        offset: 0,
      })),
      get: vi.fn(async () => mockSnapshotR1),
      restore: mockRestoreError,
    };

    render(
      <VersionHistoryPanel
        projectId="test-proj-restore-3"
        userId="user-test"
        baseRevision={3}
        api={mockApi}
        onRestoreSuccess={mockOnRestoreSuccess}
      />
    );

    await waitFor(() => {
      expect(screen.getByText("Phiên bản r1")).toBeTruthy();
    });

    fireEvent.click(screen.getByRole("button", { name: "Xem trước phiên bản r1" }));
    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Khôi phục bản này (r1)" })).toBeTruthy();
    });

    fireEvent.click(screen.getByRole("button", { name: "Khôi phục bản này (r1)" }));
    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Xác nhận thay thế bản nháp" })).toBeTruthy();
    });

    fireEvent.click(screen.getByRole("button", { name: "Xác nhận thay thế bản nháp" }));

    // Hiển thị thông báo lỗi và hướng dẫn mở khóa (localized từ error code, không in raw server message)
    await waitFor(() => {
      expect(screen.getByText("Lỗi khôi phục:")).toBeTruthy();
      expect(
        screen.getByText(
          "Không thể khôi phục: Một số thuộc tính trên bản nháp hiện tại đang bị khóa. Hãy mở khóa phần tử trước khi khôi phục."
        )
      ).toBeTruthy();
      expect(
        screen.getByText(/mở khóa các phần tử bị khóa trên canvas/)
      ).toBeTruthy();
    });

    // Không thay thế draft
    expect(mockOnRestoreSuccess).not.toHaveBeenCalled();
  });

  // W2-TV4-03 AC: baseRevision cũ trả 409 conflict; hiển thị hướng dẫn và không thay thế draft
  it("W2-TV4-03 AC: Restore gặp xung đột 409 hiển thị cảnh báo conflict và không thay thế draft", async () => {
    const mockRestoreConflict = vi.fn(async () => {
      throw new VersionAPIError(
        409,
        "revision_conflict",
        "conflict: document revision changed from 3 to 4",
        4
      );
    });
    const mockOnRestoreSuccess = vi.fn();

    const mockApi: VersionAPI = {
      list: vi.fn(async () => ({
        items: [{ revision: 1, createdAt: "2026-10-03T09:00:00Z" }],
        limit: 20,
        offset: 0,
      })),
      get: vi.fn(async () => mockSnapshotR1),
      restore: mockRestoreConflict,
    };

    render(
      <VersionHistoryPanel
        projectId="test-proj-restore-4"
        userId="user-test"
        baseRevision={3}
        api={mockApi}
        onRestoreSuccess={mockOnRestoreSuccess}
      />
    );

    await waitFor(() => {
      expect(screen.getByText("Phiên bản r1")).toBeTruthy();
    });

    fireEvent.click(screen.getByRole("button", { name: "Xem trước phiên bản r1" }));
    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Khôi phục bản này (r1)" })).toBeTruthy();
    });

    fireEvent.click(screen.getByRole("button", { name: "Khôi phục bản này (r1)" }));
    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Xác nhận thay thế bản nháp" })).toBeTruthy();
    });

    fireEvent.click(screen.getByRole("button", { name: "Xác nhận thay thế bản nháp" }));

    // Hiển thị thông báo lỗi conflict (localized từ error code, không in raw server message)
    await waitFor(() => {
      expect(screen.getByText("Lỗi khôi phục:")).toBeTruthy();
      expect(
        screen.getByText(
          "Phiên bản đã thay đổi trên máy chủ. Vui lòng làm mới danh sách trước khi khôi phục."
        )
      ).toBeTruthy();
      expect(
        screen.getByText(/Phiên bản trên máy chủ đã thay đổi/)
      ).toBeTruthy();
    });

    // Không thay thế draft
    expect(mockOnRestoreSuccess).not.toHaveBeenCalled();
  });

  // W2-TV4-04 AC: Hiển thị nút Xuất PNG trong modal xem trước và gọi export đúng revision
  it("W2-TV4-04 AC: Hiển thị nút Xuất PNG trong modal xem trước và gọi onExport với đúng revision", async () => {
    const mockOnExport = vi.fn();

    const mockApi: VersionAPI = {
      list: vi.fn(async () => ({
        items: [{ revision: 2, createdAt: "2026-10-03T10:00:00Z" }],
        limit: 20,
        offset: 0,
      })),
      get: vi.fn(async () => mockSnapshotR2),
      restore: vi.fn(),
    };

    render(
      <VersionHistoryPanel
        projectId="test-proj-export-1"
        userId="user-test"
        api={mockApi}
        onExport={mockOnExport}
      />
    );

    await waitFor(() => {
      expect(screen.getByText("Phiên bản r2")).toBeTruthy();
    });

    // Mở preview r2
    fireEvent.click(screen.getByRole("button", { name: "Xem trước phiên bản r2" }));

    // Modal xuất hiện và có nút Xuất PNG (r2)
    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Xuất PNG (r2)" })).toBeTruthy();
    });

    // Bấm nút Xuất PNG
    fireEvent.click(screen.getByRole("button", { name: "Xuất PNG (r2)" }));

    // onExport được gọi với revision=2
    await waitFor(() => {
      expect(mockOnExport).toHaveBeenCalledWith(2);
    });
  });
});

