import tailwindcss from "@tailwindcss/vite";
import { fileURLToPath, URL } from "node:url";
import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
export default defineConfig({
  root: "apps/web",
  plugins: [vue(), tailwindcss()],
  // 编辑器按代码语言懒加载格式化插件，解析与排版放在独立线程。
  worker: { format: "es" },
  resolve: {
    alias: { "@": fileURLToPath(new URL("./apps/web/src", import.meta.url)) },
  },
  server: {
    host: "127.0.0.1",
    port: 5180,
    strictPort: true,
    proxy: { "/mcp": "http://127.0.0.1:4180", "/api": "http://127.0.0.1:4180" },
  },
  build: {
    rollupOptions: {
      output: {
        manualChunks: {
          "editor-core": ["@codemirror/state", "@codemirror/view"],
        },
      },
    },
    outDir: "../../dist",
    emptyOutDir: true,
  },
});
