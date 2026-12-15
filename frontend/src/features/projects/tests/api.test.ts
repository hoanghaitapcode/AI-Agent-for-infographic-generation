import { describe, it, expect, vi, beforeEach } from "vitest";
import { listProjects, getProject, createProject, deleteProject } from "../api";

describe("features/projects api", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it("rejects a successful response that is missing project items", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce(Response.json({ limit: 12, offset: 0 }));
    await expect(listProjects()).rejects.toMatchObject({ status: 200, code: "invalid_response" });
  });

  it("listProjects calls /api/v1/projects with pagination params and returns list", async () => {
    const mockResponse = {
      items: [
        {
          id: "p-1",
          name: "Dự án mẫu",
          createdAt: "2026-10-12T00:00:00Z",
          updatedAt: "2026-10-12T00:00:00Z",
        },
      ],
      limit: 10,
      offset: 0,
    };

    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce({
      ok: true,
      status: 200,
      json: async () => mockResponse,
    } as Response);

    const result = await listProjects({ limit: 10, offset: 0 });
    expect(result).toEqual(mockResponse);
    expect(globalThis.fetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/projects?limit=10&offset=0"),
      expect.objectContaining({
        method: "GET",
        credentials: "same-origin",
      })
    );
  });

  it("getProject calls /api/v1/projects/:id and returns project", async () => {
    const mockProject = {
      id: "p-123",
      name: "Infographic Y tế",
      createdAt: "2026-10-12T00:00:00Z",
      updatedAt: "2026-10-12T00:00:00Z",
    };

    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce({
      ok: true,
      status: 200,
      json: async () => ({ project: mockProject }),
    } as Response);

    const result = await getProject("p-123");
    expect(result).toEqual(mockProject);
    expect(globalThis.fetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/projects/p-123"),
      expect.objectContaining({
        method: "GET",
        credentials: "same-origin",
      })
    );
  });

  it("createProject calls POST /api/v1/projects with name", async () => {
    const mockCreated = {
      project: {
        id: "p-456",
        name: "Dự án mới",
        createdAt: "2026-10-12T00:00:00Z",
        updatedAt: "2026-10-12T00:00:00Z",
      },
      document: {
        schemaVersion: 1,
        documentId: "11111111-1111-4111-8111-111111111111",
        revision: 1,
        canvas: { width: 1080, height: 1440, backgroundColor: "#ffffff" },
        theme: { fontFamily: "Inter", primaryColor: "#000" },
        elements: [],
      },
    };

    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce({
      ok: true,
      status: 201,
      json: async () => mockCreated,
    } as Response);

    const result = await createProject("Dự án mới");
    expect(result).toEqual(mockCreated);
    expect(globalThis.fetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/projects"),
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({ name: "Dự án mới" }),
        credentials: "same-origin",
      })
    );
  });

  it("deleteProject calls DELETE /api/v1/projects/:id", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValueOnce({
      ok: true,
      status: 204,
      json: async () => ({}),
    } as Response);

    await deleteProject("p-789");
    expect(globalThis.fetch).toHaveBeenCalledWith(
      expect.stringContaining("/api/v1/projects/p-789"),
      expect.objectContaining({
        method: "DELETE",
        credentials: "same-origin",
      })
    );
  });
});
