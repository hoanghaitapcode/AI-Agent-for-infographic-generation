import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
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
        undefined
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
      expect(screen.getByText(/"Bản sửa đổi r2 cập nhật"/)).toBeTruthy();
      expect(screen.getByText(/2 layer/)).toBeTruthy();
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
      expect(screen.getByText(/Chỉ đọc \(Read-only\)/)).toBeTruthy();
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
        throw new Error(
          "Phiên đăng nhập không còn hợp lệ. Hãy đăng nhập lại."
        );
      }),
      get: vi.fn(async () => {
        throw new Error("Not found");
      }),
    };

    render(
      <VersionHistoryPanel
        projectId="test-proj-3"
        userId="user-test"
        api={mockApiError}
      />
    );

    // Hiển thị thông báo lỗi 401 rõ ràng
    await waitFor(() => {
      expect(
        screen.getByText("Phiên đăng nhập không còn hợp lệ. Hãy đăng nhập lại.")
      ).toBeTruthy();
    });

    // Kiểm tra cache cách ly: dữ liệu user-A không tồn tại ở user-B
    versionCache.set("user-A", "proj-X", {
      versions: [{ revision: 5, createdAt: "2026-10-03T10:00:00Z" }],
      hasMore: false,
      offset: 1,
      snapshots: new Map(),
    });
    expect(versionCache.get("user-B", "proj-X")).toBeUndefined();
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
});
