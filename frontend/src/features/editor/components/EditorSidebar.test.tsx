import { renderWithI18n as render } from "@/i18n/testing";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { EditorHost } from "./EditorHost";
import { EditorSidebar } from "./EditorSidebar";
import type { DocumentAPI } from "../api/documents";
import type { EditAPI } from "../api/edits";
import type { VersionAPI } from "@/features/data-versions/types";
import { versionCache } from "@/features/data-versions/cache";
import type { imageAPI } from "@/features/images/api";
import { fixture, titled } from "../tests/fixture";
import type { DocumentSpec } from "../types";

afterEach(() => {
  cleanup();
  versionCache.clear();
});

describe("EditorSidebar + VersionHistoryPanel integration (R01)", () => {
  function harness(options?: {
    initialRevision?: number;
    initialTitle?: string;
    onRestore?: (projectId: string, sourceRev: number, baseRev: number, signal?: AbortSignal) => Promise<DocumentSpec>;
  }) {
    const rev = options?.initialRevision ?? 5;
    const initialDoc: DocumentSpec = {
      ...titled(fixture(), options?.initialTitle ?? "Initial Title"),
      revision: rev,
    };

    const documentAPI: DocumentAPI = {
      load: vi.fn(async () => structuredClone(initialDoc)),
      save: vi.fn(async (_id: string, spec: DocumentSpec) => ({ ...spec, revision: spec.revision + 1 })),
    };

    const versionList = [
      { revision: rev, createdAt: "2026-10-22T10:00:00Z" },
      { revision: 1, createdAt: "2026-10-22T08:00:00Z" },
    ];

    const versionAPI: VersionAPI = {
      list: vi.fn(async () => ({
        items: versionList,
        limit: 20,
        offset: 0,
      })),
      get: vi.fn(async (_id, r) => ({
        ...titled(fixture(), `Snapshot r${r}`),
        revision: r,
      })),
      restore: vi.fn(
        options?.onRestore ??
          (async (_id, _sourceRev, baseRev) => ({
            ...titled(fixture(), "Restored content from r1"),
            revision: baseRev + 1,
          }))
      ),
    };

    render(
      <EditorHost
        projectId="test-proj-r01"
        api={documentAPI}
        restoreAdapter={versionAPI}
        renderTools={(persistence, targetId) => (
          <EditorSidebar
            projectId="test-proj-r01"
            userId="r01-test-user"
            sessionEpoch={versionCache.getSessionEpoch()}
            targetId={targetId}
            persistence={persistence}
            clients={{
              edit: {} as unknown as EditAPI,
              image: {} as unknown as typeof imageAPI,
              version: versionAPI,
            }}
          />
        )}
      />
    );

    return { documentAPI, versionAPI, initialDoc };
  }

  // R01-T01: r5 restore r1 -> đúng một POST; r6 clean; không PUT
  it("R01-T01: restores r1 from r5 with exactly one POST, becomes clean r6, and sends no PUT", async () => {
    const { documentAPI, versionAPI } = harness({ initialRevision: 5 });

    // Đợi editor load xong r5
    await screen.findByText("Đã lưu · phiên bản 5");

    // Chuyển sang tab Lịch sử & Xuất
    fireEvent.click(screen.getByRole("tab", { name: /Lịch sử & Xuất/i }));

    // Thấy danh sách phiên bản r5 và r1
    await screen.findByText("Phiên bản r5");
    await screen.findByText("Phiên bản r1");

    // Mở preview r1
    fireEvent.click(screen.getByRole("button", { name: "Xem trước phiên bản r1" }));
    await screen.findByRole("button", { name: "Khôi phục bản này (r1)" });

    // Bấm nút khôi phục
    fireEvent.click(screen.getByRole("button", { name: "Khôi phục bản này (r1)" }));

    // Xác nhận khôi phục (clean draft -> hiển thị Xác nhận thay thế bản nháp)
    await screen.findByText("Xác nhận khôi phục phiên bản r1");
    const confirmBtn = screen.getByRole("button", { name: "Xác nhận thay thế bản nháp" });
    fireEvent.click(confirmBtn);

    // Kiểm tra POST restore được gọi đúng 1 lần với sourceRevision=1, baseRevision=5
    await waitFor(() => {
      expect(versionAPI.restore).toHaveBeenCalledTimes(1);
      expect(versionAPI.list).toHaveBeenCalledTimes(2);
      expect(versionAPI.restore).toHaveBeenCalledWith("test-proj-r01", 1, 5, expect.any(AbortSignal));
    });

    // Tuyệt đối không gọi PUT documentAPI.save
    expect(documentAPI.save).not.toHaveBeenCalled();

    // Modal đóng và editor hiển thị clean r6
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    await screen.findByText("Đã lưu · phiên bản 6");
  });

  // R01-T02: draft dirty, cancel dialog -> 0 POST, draft unchanged
  it("R01-T02: dirty draft shows discard dialog; clicking Giữ bản nháp cancels with 0 POST and preserves draft", async () => {
    const { versionAPI } = harness({ initialRevision: 5, initialTitle: "Gốc" });

    await screen.findByText("Đã lưu · phiên bản 5");

    // Thay đổi draft trên canvas
    const titleInput = screen.getByLabelText("Tiêu đề");
    fireEvent.change(titleInput, { target: { value: "Tiêu đề nháp đang sửa" } });
    await screen.findByText(/Chưa lưu/);

    // Chuyển sang tab Lịch sử & Xuất
    fireEvent.click(screen.getByRole("tab", { name: /Lịch sử & Xuất/i }));
    await screen.findByText("Phiên bản r1");

    // Xem trước r1
    fireEvent.click(screen.getByRole("button", { name: "Xem trước phiên bản r1" }));
    await screen.findByRole("button", { name: "Khôi phục bản này (r1)" });
    fireEvent.click(screen.getByRole("button", { name: "Khôi phục bản này (r1)" }));

    // Vì draft đang dirty, modal hiển thị nút "Giữ bản nháp" và "Khôi phục và thay thế"
    await screen.findByText(/Bản nháp hiện tại có thay đổi chưa lưu/);
    const keepDraftBtn = screen.getByRole("button", { name: "Giữ bản nháp" });
    const restoreAndReplaceBtn = screen.getByRole("button", { name: "Khôi phục và thay thế" });
    expect(keepDraftBtn).toBeTruthy();
    expect(restoreAndReplaceBtn).toBeTruthy();

    // Bấm "Giữ bản nháp"
    fireEvent.click(keepDraftBtn);

    // Không gửi POST restore nào
    expect(versionAPI.restore).not.toHaveBeenCalled();

    // Đóng preview
    fireEvent.click(screen.getByRole("button", { name: "Đóng xem trước" }));

    // Bản nháp vẫn còn nguyên nội dung đang sửa
    expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("value", "Tiêu đề nháp đang sửa");
    await screen.findByText(/Chưa lưu/);
  });

  // R01-T03: xác nhận discard rồi restore thành công không gửi PUT
  it("R01-T03: dirty draft confirmed with Khôi phục và thay thế restores cleanly without PUT", async () => {
    const { documentAPI, versionAPI } = harness({ initialRevision: 5 });

    await screen.findByText("Đã lưu · phiên bản 5");

    // Sửa draft
    const titleInput = screen.getByLabelText("Tiêu đề");
    fireEvent.change(titleInput, { target: { value: "Dirty Title" } });
    await screen.findByText(/Chưa lưu/);

    // Mở lịch sử và restore r1
    fireEvent.click(screen.getByRole("tab", { name: /Lịch sử & Xuất/i }));
    await screen.findByText("Phiên bản r1");
    fireEvent.click(screen.getByRole("button", { name: "Xem trước phiên bản r1" }));
    await screen.findByRole("button", { name: "Khôi phục bản này (r1)" });
    fireEvent.click(screen.getByRole("button", { name: "Khôi phục bản này (r1)" }));

    // Bấm "Khôi phục và thay thế"
    const confirmBtn = await screen.findByRole("button", { name: "Khôi phục và thay thế" });
    fireEvent.click(confirmBtn);

    // Gửi đúng 1 POST restore
    await waitFor(() => {
      expect(versionAPI.restore).toHaveBeenCalledTimes(1);
    });
    // Không có PUT save
    expect(documentAPI.save).not.toHaveBeenCalled();

    // Document clean r6
    await screen.findByText("Đã lưu · phiên bản 6");
  });
});
