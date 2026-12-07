import { act, screen } from "@testing-library/react"

describe("main", () => {
  afterEach(() => vi.unstubAllGlobals())

  it("renders the app into #root", async () => {
    document.body.innerHTML = '<div id="root"></div>'
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, json: () => Promise.resolve([]) }))

    await act(async () => {
      await import("../src/main")
    })

    expect(await screen.findByText("SwarmCD")).toBeInTheDocument()
    expect(await screen.findByText("No items available")).toBeInTheDocument()
  })
})
