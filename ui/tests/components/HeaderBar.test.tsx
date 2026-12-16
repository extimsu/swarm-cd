import { ChakraProvider } from "@chakra-ui/react"
import { fireEvent, render, screen } from "@testing-library/react"
import { User } from "../../src/api"
import HeaderBar from "../../src/components/HeaderBar"

const user: User = { Username: "ops", Role: "admin" }

describe("HeaderBar", () => {
  it("shows the title, GitHub link and color toggle", () => {
    render(<HeaderBar onQueryChange={() => {}} error={false} user={user} onLogout={() => {}} />, {
      wrapper: ChakraProvider
    })

    expect(screen.getByText("SwarmCD")).toBeInTheDocument()
    const githubLink = screen.getByRole("button", { name: "GitHub" }).closest("a")
    expect(githubLink).toHaveAttribute("href", "https://github.com/m-adawi/swarm-cd/")
    expect(githubLink).toHaveAttribute("target", "_blank")
    expect(screen.getByRole("button", { name: "GitHub" })).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Toggle color mode" })).toBeInTheDocument()
  })

  it("reports every search change", () => {
    const onQueryChange = vi.fn()
    render(<HeaderBar onQueryChange={onQueryChange} error={false} user={user} onLogout={() => {}} />, {
      wrapper: ChakraProvider
    })
    const search = screen.getByPlaceholderText("Search...")

    fireEvent.change(search, { target: { value: "web" } })
    fireEvent.change(search, { target: { value: "" } })

    expect(search).toBeEnabled()
    expect(onQueryChange.mock.calls).toEqual([["web"], [""]])
  })

  it("shows the user and logs out", () => {
    const onLogout = vi.fn()
    render(<HeaderBar onQueryChange={() => {}} error={false} user={user} onLogout={onLogout} />, {
      wrapper: ChakraProvider
    })

    expect(screen.getByText("ops (admin)")).toBeInTheDocument()
    fireEvent.click(screen.getByRole("button", { name: "Log out" }))
    expect(onLogout).toHaveBeenCalled()
  })

  it("disables search when statuses failed to load", () => {
    render(<HeaderBar onQueryChange={() => {}} error={true} user={user} onLogout={() => {}} />, {
      wrapper: ChakraProvider
    })

    expect(screen.getByPlaceholderText("Search...")).toBeDisabled()
  })
})
