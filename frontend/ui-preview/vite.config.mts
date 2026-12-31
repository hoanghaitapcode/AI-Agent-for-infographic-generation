import { defineConfig } from "vite";
import path from "node:path";
const root = import.meta.dirname;
export default defineConfig({
  root,
  publicDir: path.resolve(root, "../public"),
  resolve: { alias: { "@": path.resolve(root, "../src") } },
  server: {
    host: "127.0.0.1",
    port: 48143,
    strictPort: true,
    fs: { allow: [path.resolve(root, "..")] },
  },
});
