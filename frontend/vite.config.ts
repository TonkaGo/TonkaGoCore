import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// The studio talks to the Go backend under VITE_API_BASE_URL; with the
// default proxy setup requests to /admin/api/v1 are forwarded to the
// backend so cookies stay first-party.
export default defineConfig({
  plugins: [react()],
  base: "/admin/",
  build: {
    outDir: "dist",
    sourcemap: false,
  },
  server: {
    port: 5173,
    proxy: {
      "/admin/api/v1": {
        target: "http://localhost:8080",
        changeOrigin: false,
      },
    },
  },
});
