import { ChakraProvider } from "@chakra-ui/react"
import { render, screen } from "@testing-library/react"
import StatusCard from "../../src/components/StatusCard"
import { stackStatus } from "../fetchMock"

describe("StatusCard", () => {
  it("shows the name, revision, repo URL and badges", () => {
    render(<StatusCard status={stackStatus({ Health: "Degraded", SyncStatus: "OutOfSync" })} />, {
      wrapper: ChakraProvider
    })

    expect(screen.getByText("web")).toBeInTheDocument()
    expect(screen.getByText("aaaa1111")).toBeInTheDocument()
    expect(screen.getByText("Degraded")).toBeInTheDocument()
    expect(screen.getByText("Out of sync")).toBeInTheDocument()
    expect(screen.queryByText("Auto-sync off")).not.toBeInTheDocument()
  })

  it("links the name to the stack page and the repo URL to the repo", () => {
    render(<StatusCard status={stackStatus({ Name: "my app" })} />, { wrapper: ChakraProvider })

    expect(screen.getByRole("link", { name: "my app" })).toHaveAttribute("href", "#/stacks/my%20app")
    expect(screen.getByRole("link", { name: "https://example.com/web.git" })).toHaveAttribute(
      "href",
      "https://example.com/web.git"
    )
  })

  it("shows errors, missing deployments and auto-sync being off", () => {
    render(<StatusCard status={stackStatus({ Error: "Oh no!", Revision: "", AutoSync: false })} />, {
      wrapper: ChakraProvider
    })

    expect(screen.getByText("Oh no!")).toBeInTheDocument()
    expect(screen.getByText("not deployed")).toBeInTheDocument()
    expect(screen.getByText("Auto-sync off")).toBeInTheDocument()
  })

  it("does not show an error row when there is none", () => {
    render(<StatusCard status={stackStatus()} />, { wrapper: ChakraProvider })
    expect(screen.queryByText(/error/i)).not.toBeInTheDocument()
  })
})
