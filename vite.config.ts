import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vite";

// The page is built into dist, which the program carries inside itself.
// `npm run dev` shows it with live reload in front of `go run . demo`.
const app = { target: "http://localhost:8080", changeOrigin: false };
export default defineConfig({
  root: "web",
  plugins: [svelte()],
  // The page's own policy allows fonts and pictures only from itself: no data: addresses.
  // The clock on the wall is a page of its own (web/src/clock).
  build: { outDir: "../dist", emptyOutDir: false, assetsInlineLimit: 0, rolldownOptions: { input: ["web/index.html", "web/clock.html"] } },
  resolve: { preserveSymlinks: false },
  server: { port: 5230, strictPort: true, proxy: { "/api": app, "/auth": app } },
});
