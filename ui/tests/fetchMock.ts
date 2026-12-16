import { Mock } from "vitest"
import { StackStatus } from "../src/api"

export function jsonResponse(body: unknown, status = 200): Response {
  return new Response(status === 204 ? null : JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" }
  })
}

/**
 * Stubs fetch with responses keyed by "METHOD /path" or "/path" (any method).
 * A value that is not a Response is sent as JSON; unknown routes get a 404.
 */
export function mockFetch(routes: Record<string, unknown>): Mock {
  const fetchMock = vi.fn((input: string, init?: RequestInit) => {
    const key = `${init?.method ?? "GET"} ${input}`
    const route = key in routes ? routes[key] : routes[input]
    if (route === undefined) {
      return Promise.resolve(jsonResponse({ error: `no route for ${key}` }, 404))
    }
    return Promise.resolve(route instanceof Response ? route.clone() : jsonResponse(route))
  })
  vi.stubGlobal("fetch", fetchMock)
  return fetchMock
}

export function stackStatus(overrides: Partial<StackStatus> = {}): StackStatus {
  return {
    Name: "web",
    Error: "",
    Revision: "aaaa1111",
    RepoURL: "https://example.com/web.git",
    DesiredRevision: "aaaa1111",
    SyncStatus: "Synced",
    AutoSync: true,
    LastSynced: "2026-12-14T10:00:00Z",
    Health: "Healthy",
    ...overrides
  }
}
