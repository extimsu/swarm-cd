import react from "@vitejs/plugin-react"
import { defineConfig } from "vite"

// The dev server sends API calls to a SwarmCD running on port 8080.
const api = "http://localhost:8080"

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    proxy: { "/stacks": api, "/me": api, "/login": api, "/logout": api }
  }
})
