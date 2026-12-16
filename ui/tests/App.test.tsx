import { ChakraProvider } from "@chakra-ui/react"
import { act, fireEvent, render, screen } from "@testing-library/react"
import App from "../src/App"
import { jsonResponse, mockFetch, stackStatus } from "./fetchMock"

const statuses = [
  stackStatus({ Name: "frontend" }),
  stackStatus({ Name: "backend", Error: "could not deploy stack backend", Revision: "bbbb2222" })
]

describe("App", () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    window.location.hash = ""
  })

  it("lists stacks and filters them by the search query", async () => {
    mockFetch({ "/me": { Username: "ops", Role: "admin" }, "/stacks": statuses })
    render(<App />, { wrapper: ChakraProvider })

    expect(await screen.findByText("frontend")).toBeInTheDocument()
    expect(screen.getByText("backend")).toBeInTheDocument()
    expect(screen.getByText("could not deploy stack backend")).toBeInTheDocument()
    expect(screen.getByText("ops (admin)")).toBeInTheDocument()

    fireEvent.change(screen.getByPlaceholderText("Search..."), { target: { value: "front" } })

    expect(screen.getByText("frontend")).toBeInTheDocument()
    expect(screen.queryByText("backend")).not.toBeInTheDocument()
  })

  it("shows the error and disables search when statuses cannot be fetched", async () => {
    mockFetch({ "/me": { Username: "ops", Role: "admin" }, "/stacks": jsonResponse({ error: "docker is down" }, 500) })
    render(<App />, { wrapper: ChakraProvider })

    expect(await screen.findByText("docker is down")).toBeInTheDocument()
    expect(screen.getByPlaceholderText("Search...")).toBeDisabled()
    expect(screen.queryByText("No items available")).not.toBeInTheDocument()
  })

  it("asks to log in without a session, then shows the stacks", async () => {
    const fetchMock = mockFetch({
      "/me": jsonResponse({ error: "unauthorized" }, 401),
      "POST /login": { Username: "ops", Role: "readonly" },
      "/stacks": statuses
    })
    render(<App />, { wrapper: ChakraProvider })

    fireEvent.change(await screen.findByLabelText(/Username/), { target: { value: "ops" } })
    fireEvent.change(screen.getByLabelText(/Password/), { target: { value: "secret" } })
    fireEvent.click(screen.getByRole("button", { name: "Log in" }))

    expect(await screen.findByText("frontend")).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledWith(
      "/login",
      expect.objectContaining({ body: '{"Username":"ops","Password":"secret"}' })
    )
  })

  it("returns to the login page when the session expires or on logout", async () => {
    mockFetch({
      "/me": { Username: "ops", Role: "admin" },
      "/stacks": statuses,
      "POST /logout": new Response(null, { status: 204 })
    })
    render(<App />, { wrapper: ChakraProvider })

    fireEvent.click(await screen.findByRole("button", { name: "Log out" }))

    expect(await screen.findByRole("button", { name: "Log in" })).toBeInTheDocument()
  })

  it("shows an error when the session cannot be checked", async () => {
    mockFetch({ "/me": jsonResponse({ error: "server down" }, 500) })
    render(<App />, { wrapper: ChakraProvider })

    expect(await screen.findByText("server down")).toBeInTheDocument()
  })

  it("opens the page of a stack from its route", async () => {
    mockFetch({ "/me": { Username: "ops", Role: "admin" }, "/stacks": statuses, "/stacks/frontend/services": [] })
    window.location.hash = "#/stacks/frontend"
    render(<App />, { wrapper: ChakraProvider })

    expect(await screen.findByRole("heading", { name: "frontend" })).toBeInTheDocument()
    expect(screen.getByRole("tab", { name: "Services" })).toBeInTheDocument()

    await act(async () => {
      window.location.hash = "#/stacks/nope"
      window.dispatchEvent(new HashChangeEvent("hashchange"))
    })
    expect(await screen.findByText("No stack named nope")).toBeInTheDocument()
  })
})
