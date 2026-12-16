import { act, renderHook, waitFor } from "@testing-library/react"
import useApi from "../../src/hooks/useApi"
import { jsonResponse, mockFetch } from "../fetchMock"

describe("useApi", () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.useRealTimers()
  })

  it("fetches on mount", async () => {
    mockFetch({ "/stacks": [{ Name: "web" }] })

    const { result } = renderHook(() => useApi("/stacks"))

    expect(result.current.data).toBeNull()
    await waitFor(() => expect(result.current.data).toEqual([{ Name: "web" }]))
    expect(result.current.error).toBeNull()
  })

  it("fetches nothing without a path", () => {
    const fetchMock = mockFetch({})
    renderHook(() => useApi(null))
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it("polls every interval and stops after unmount", async () => {
    vi.useFakeTimers()
    const fetchMock = mockFetch({ "/stacks": [] })

    const { unmount } = renderHook(() => useApi("/stacks", 1000))
    expect(fetchMock).toHaveBeenCalledTimes(1)

    await act(() => vi.advanceTimersByTimeAsync(1000))
    expect(fetchMock).toHaveBeenCalledTimes(2)

    unmount()
    await vi.advanceTimersByTimeAsync(5000)
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it("refetches on reload and when the version changes", async () => {
    const fetchMock = mockFetch({ "/stacks": [] })

    const { result, rerender } = renderHook(({ version }) => useApi("/stacks", 0, version), {
      initialProps: { version: 0 }
    })
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))

    act(() => result.current.reload())
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2))

    rerender({ version: 1 })
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(3))
  })

  it("reports errors and clears them on success", async () => {
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(jsonResponse({ error: "boom" }, 500))
        .mockResolvedValueOnce(jsonResponse([]))
    )

    const { result } = renderHook(() => useApi("/stacks"))
    await waitFor(() => expect(result.current.error).toBe("boom"))

    act(() => result.current.reload())
    await waitFor(() => expect(result.current.error).toBeNull())
    expect(result.current.data).toEqual([])
  })
})
