import { fileURLToPath, URL } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

// Development: Vite serves the app and proxies /api to the Go API, so the browser sees one origin.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  // Vendor groups keep the entry chunk under 500 kB; the route modules load lazily (see main.tsx).
  build: {
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            { name: "router", test: /node_modules[\\/]react-router/ },
            { name: "base-ui", test: /node_modules[\\/](@base-ui|@floating-ui)[\\/]/ },
          ],
        },
      },
    },
  },
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  server: { port: 5173, strictPort: true, proxy: { "/api": "http://127.0.0.1:8080", "/fake-instagram": "http://127.0.0.1:8080" } },
  test: { include: ["src/**/*.test.{ts,tsx}"] }, // e2e/ belongs to Playwright
});
