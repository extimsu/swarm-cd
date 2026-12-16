import { ChakraProvider } from "@chakra-ui/react"
import { fireEvent, render, screen } from "@testing-library/react"
import LoginPage from "../../src/components/LoginPage"
import { jsonResponse, mockFetch } from "../fetchMock"

function logIn(password: string): void {
  fireEvent.change(screen.getByLabelText(/Username/), { target: { value: "ops" } })
  fireEvent.change(screen.getByLabelText(/Password/), { target: { value: password } })
  fireEvent.click(screen.getByRole("button", { name: "Log in" }))
}

describe("LoginPage", () => {
  afterEach(() => vi.unstubAllGlobals())

  it("logs in", async () => {
    const user = { Username: "ops", Role: "admin" }
    mockFetch({ "POST /login": user })
    const onLogin = vi.fn()
    render(<LoginPage onLogin={onLogin} />, { wrapper: ChakraProvider })

    logIn("secret")

    await vi.waitFor(() => expect(onLogin).toHaveBeenCalledWith(user))
  })

  it("shows why the login failed", async () => {
    mockFetch({ "POST /login": jsonResponse({ error: "invalid username or password" }, 401) })
    const onLogin = vi.fn()
    render(<LoginPage onLogin={onLogin} />, { wrapper: ChakraProvider })

    logIn("wrong")

    expect(await screen.findByText("invalid username or password")).toBeInTheDocument()
    expect(onLogin).not.toHaveBeenCalled()
    expect(screen.getByRole("button", { name: "Log in" })).toBeEnabled()
  })
})
