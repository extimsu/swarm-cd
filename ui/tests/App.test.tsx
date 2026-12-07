import { ChakraProvider } from "@chakra-ui/react"
import { fireEvent, render, screen } from "@testing-library/react"
import App from "../src/App"
import { StackStatus } from "../src/hooks/useFetchStatuses"

const statuses: StackStatus[] = [
  { Name: "frontend", Error: "", Revision: "aaaa1111", RepoURL: "https://example.com/frontend.git" },
  {
    Name: "backend",
    Error: "could not deploy stack backend",
    Revision: "bbbb2222",
    RepoURL: "https://example.com/backend.git"
  }
]

describe("App", () => {
  afterEach(() => vi.unstubAllGlobals())

  it("lists stacks and filters them by the search query", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, json: () => Promise.resolve(statuses) }))
    render(<App />, { wrapper: ChakraProvider })

    expect(await screen.findByText("frontend")).toBeInTheDocument()
    expect(screen.getByText("backend")).toBeInTheDocument()
    expect(screen.getByText("could not deploy stack backend")).toBeInTheDocument()

    fireEvent.change(screen.getByPlaceholderText("Search..."), { target: { value: "front" } })

    expect(screen.getByText("frontend")).toBeInTheDocument()
    expect(screen.queryByText("backend")).not.toBeInTheDocument()
  })

  it("shows the error and disables search when statuses cannot be fetched", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false }))
    render(<App />, { wrapper: ChakraProvider })

    expect(await screen.findByText("Network response was not ok")).toBeInTheDocument()
    expect(screen.getByPlaceholderText("Search...")).toBeDisabled()
    expect(screen.queryByText("No items available")).not.toBeInTheDocument()
  })
})
