import { ChakraProvider } from "@chakra-ui/react"
import { fireEvent, render, screen } from "@testing-library/react"
import HeaderBar from "../../src/components/HeaderBar"

describe("HeaderBar", () => {
  it("shows the title, GitHub link and color toggle", () => {
    render(<HeaderBar onQueryChange={() => {}} error={false} />, { wrapper: ChakraProvider })

    expect(screen.getByText("SwarmCD")).toBeInTheDocument()
    const githubLink = screen.getByRole("link")
    expect(githubLink).toHaveAttribute("href", "https://github.com/m-adawi/swarm-cd/")
    expect(githubLink).toHaveAttribute("target", "_blank")
    expect(screen.getByRole("button", { name: "GitHub" })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Toggle color mode" })).toBeInTheDocument()
  })

  it("reports every search change", () => {
    const onQueryChange = vi.fn()
    render(<HeaderBar onQueryChange={onQueryChange} error={false} />, { wrapper: ChakraProvider })
    const search = screen.getByPlaceholderText("Search...")

    fireEvent.change(search, { target: { value: "web" } })
    fireEvent.change(search, { target: { value: "" } })

    expect(search).toBeEnabled()
    expect(onQueryChange.mock.calls).toEqual([["web"], [""]])
  })

  it("disables search when statuses failed to load", () => {
    render(<HeaderBar onQueryChange={() => {}} error={true} />, { wrapper: ChakraProvider })

    expect(screen.getByPlaceholderText("Search...")).toBeDisabled()
  })
})
