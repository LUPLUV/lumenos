import path from "node:path";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import wails from "@wailsio/runtime/plugins/vite";

// https://vitejs.dev/config/
export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
      "@bindings": path.resolve(import.meta.dirname, "./bindings"),
    },
  },
  plugins: [react(), tailwindcss(), wails("./bindings")],
  build: {
    // The 3D visualizer chunk (three.js + React Three Fiber, ~880 kB) is
    // loaded lazily when a 3D view opens; it is one library and can't be
    // split meaningfully. The main bundle stays well below this limit.
    chunkSizeWarningLimit: 1000,
  },
});
