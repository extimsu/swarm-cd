import { formatTime, HttpError, request, setUnauthorizedHandler } from "../src/api"
import { jsonResponse, mockFetch } from "./fetchMock"

describe("request", () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    setUnauthorizedHandler(() => {})
  })

  it("gets JSON", async () => {
    const fetchMock = mockFetch({ "/stacks": [{ Name: "web" }] })

    await expect(request("/stacks")).resolves.toEqual([{ Name: "web" }])
    expect(fetchMock).toHaveBeenCalledWith("/stacks", { method: "GET" })
  })

  it("sends a JSON body with other methods", async () => {
    const fetchMock = mockFetch({ "POST /stacks/web/rollback": new Response(null, { status: 204 }) })

    await expect(request("/stacks/web/rollback", "POST", { Revision: "abc" })).resolves.toBeUndefined()
    expect(fetchMock).toHaveBeenCalledWith("/stacks/web/rollback", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: '{"Revision":"abc"}'
    })
  })

  it("returns text for non-JSON responses", async () => {
    mockFetch({ "/logs": new Response("line 1\n", { headers: { "Content-Type": "text/plain" } }) })

    await expect(request("/logs")).resolves.toBe("line 1\n")
  })

  it("throws the API's error message", async () => {
    mockFetch({ "/stacks/web/sync": jsonResponse({ error: "could not deploy" }, 500) })

    await expect(request("/stacks/web/sync", "POST")).rejects.toEqual(new HttpError("could not deploy", 500))
  })

  it("falls back to the status when the error has no body", async () => {
    mockFetch({ "/stacks": new Response("oops", { status: 502 }) })

    await expect(request("/stacks")).rejects.toThrow("Request failed with status 502")
  })

  it("reports a missing session, except for a failed login", async () => {
    const onUnauthorized = vi.fn()
    setUnauthorizedHandler(onUnauthorized)
    mockFetch({ "/stacks": jsonResponse({ error: "unauthorized" }, 401), "/login": jsonResponse({}, 401) })

    await expect(request("/login", "POST")).rejects.toThrow()
    expect(onUnauthorized).not.toHaveBeenCalled()
    await expect(request("/stacks")).rejects.toThrow("unauthorized")
    expect(onUnauthorized).toHaveBeenCalledTimes(1)
  })
})

describe("formatTime", () => {
  it("shows Go's zero time as never", () => {
    expect(formatTime("0001-01-01T00:00:00Z")).toBe("never")
    expect(formatTime("2026-12-14T10:00:00Z")).not.toBe("never")
  })
})
