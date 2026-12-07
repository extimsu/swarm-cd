import react from "@vitejs/plugin-react"
import { defineConfig } from "vitest/config"

export default defineConfig({
  plugins: [react()],
  test: {
    environment: "happy-dom",
    globals: true,
    setupFiles: "tests/setup.ts",
    coverage: {
      provider: "v8",
      include: ["src/**"],
      exclude: ["src/vite-env.d.ts"]
    }
  }
})
