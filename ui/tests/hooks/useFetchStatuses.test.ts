import { act, renderHook, waitFor } from "@testing-library/react"
import devData from "../../src/hooks/dummyStackStatuses.json"
import useFetchStatuses, { StackStatus } from "../../src/hooks/useFetchStatuses"

const statuses: StackStatus[] = [
  { Name: "web", Error: "", Revision: "abc12345", RepoURL: "https://example.com/web.git" }
]

function okResponse(body: unknown): Partial<Response> {
  return { ok: true, json: () => Promise.resolve(body) }
}

describe("useFetchStatuses", () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.unstubAllEnvs()
    vi.useRealTimers()
  })

  it("fetches statuses from /stacks on mount", async () => {
    const fetchMock = vi.fn().mockResolvedValue(okResponse(statuses))
    vi.stubGlobal("fetch", fetchMock)

    const { result } = renderHook(() => useFetchStatuses())

    await waitFor(() => expect(result.current.statuses).toEqual(statuses))
    expect(result.current.error).toBeNull()
    expect(fetchMock).toHaveBeenCalledWith("/stacks")
  })

  it("starts with no statuses and no error", () => {
    vi.stubGlobal("fetch", vi.fn().mockReturnValue(new Promise(() => {})))

    const { result } = renderHook(() => useFetchStatuses())

    expect(result.current).toEqual({ statuses: [], error: null })
  })

  it("refetches every interval and stops after unmount", async () => {
    vi.useFakeTimers()
    const fetchMock = vi.fn().mockResolvedValue(okResponse(statuses))
    vi.stubGlobal("fetch", fetchMock)

    const { unmount } = renderHook(() => useFetchStatuses(1000))
    expect(fetchMock).toHaveBeenCalledTimes(1)

    await act(() => vi.advanceTimersByTimeAsync(1000))
    expect(fetchMock).toHaveBeenCalledTimes(2)

    unmount()
    await vi.advanceTimersByTimeAsync(5000)
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it("polls every 5 seconds by default", async () => {
    vi.useFakeTimers()
    const fetchMock = vi.fn().mockResolvedValue(okResponse(statuses))
    vi.stubGlobal("fetch", fetchMock)

    renderHook(() => useFetchStatuses())

    await act(() => vi.advanceTimersByTimeAsync(4999))
    expect(fetchMock).toHaveBeenCalledTimes(1)
    await act(() => vi.advanceTimersByTimeAsync(1))
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it("picks up new statuses on the next poll", async () => {
    vi.useFakeTimers()
    const updated = [{ ...statuses[0], Revision: "def67890" }]
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce(okResponse(statuses)).mockResolvedValueOnce(okResponse(updated))
    )

    const { result } = renderHook(() => useFetchStatuses(1000))
    await act(() => vi.advanceTimersByTimeAsync(0))
    expect(result.current.statuses).toEqual(statuses)

    await act(() => vi.advanceTimersByTimeAsync(1000))
    expect(result.current.statuses).toEqual(updated)
  })

  it.each([
    {
      name: "a failed response",
      fetchImpl: () => Promise.resolve({ ok: false }),
      expected: "Network response was not ok"
    },
    { name: "a network error", fetchImpl: () => Promise.reject(new Error("offline")), expected: "offline" },
    { name: "a non-Error rejection", fetchImpl: () => Promise.reject("boom"), expected: "An unknown error occurred" }
  ])("reports $name", async ({ fetchImpl, expected }) => {
    vi.stubGlobal("fetch", vi.fn(fetchImpl))

    const { result } = renderHook(() => useFetchStatuses())

    await waitFor(() => expect(result.current.error).toBe(expected))
    expect(result.current.statuses).toEqual([])
  })

  it("uses the bundled dummy data in development mode", async () => {
    vi.stubEnv("MODE", "development")
    const fetchMock = vi.fn()
    vi.stubGlobal("fetch", fetchMock)

    const { result } = renderHook(() => useFetchStatuses())

    await waitFor(() => expect(result.current.statuses).toEqual(devData))
    expect(fetchMock).not.toHaveBeenCalled()
  })
})
