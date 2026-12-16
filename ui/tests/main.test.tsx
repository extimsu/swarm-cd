import { act, screen } from "@testing-library/react"
import { mockFetch } from "./fetchMock"

describe("main", () => {
  afterEach(() => vi.unstubAllGlobals())

  it("renders the app into #root", async () => {
    document.body.innerHTML = '<div id="root"></div>'
    mockFetch({ "/me": { Username: "ops", Role: "admin" }, "/stacks": [] })

    await act(async () => {
      await import("../src/main")
    })

    expect(await screen.findByText("SwarmCD")).toBeInTheDocument()
    expect(await screen.findByText("No items available")).toBeInTheDocument()
  })
})
