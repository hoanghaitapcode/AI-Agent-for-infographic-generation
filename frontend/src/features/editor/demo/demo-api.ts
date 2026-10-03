import { demoDocument } from "./document";
import { DocumentAPIError, type DocumentAPI } from "../api/documents";
import type { DocumentSpec } from "../types";

const key = "infocraft-tv2-demo-v1";

// Explicit browser-only fixture store. No credentials, identity or production API.
export function createDemoAPI(): DocumentAPI {
  const load = (): DocumentSpec => {
    const stored = localStorage.getItem(key);
    return stored ? JSON.parse(stored) as DocumentSpec : structuredClone(demoDocument);
  };
  return {
    load: async () => load(),
    save: async (_id, spec, signal) => {
      // Browser Web Locks serializes competing tab saves for this demo fixture.
      return navigator.locks.request(key, { signal }, () => {
        const current = load();
        if (current.revision !== spec.revision) throw new DocumentAPIError(409, "revision_conflict", "Tài liệu đã thay đổi ở phiên khác. Bản nháp vẫn được giữ.", current.revision);
        const saved = { ...structuredClone(spec), revision: current.revision + 1 };
        localStorage.setItem(key, JSON.stringify(saved));
        return saved;
      });
    },
  };
}
