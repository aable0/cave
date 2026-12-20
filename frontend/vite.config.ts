import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    // `make dev-backend` listens here. Proxying keeps the browser same-origin,
    // so the session cookie and <audio> stream requests work as in production.
    proxy: {
      "/api": "http://localhost:8080",
    },
  },
  build: {
    // Embedded into the Go binary by frontend/embed.go. The build empties
    // dist/ first; public/.gitkeep is copied back in so the tracked
    // dist/.gitkeep placeholder survives.
    outDir: "dist",
    emptyOutDir: true,
  },
});
