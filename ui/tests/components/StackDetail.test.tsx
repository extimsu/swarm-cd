import { ChakraProvider } from "@chakra-ui/react"
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react"
import { Deployment, Service } from "../../src/api"
import StackDetail from "../../src/components/StackDetail"
import { mockFetch, stackStatus } from "../fetchMock"

const services: Service[] = [
  {
    ID: "svc1",
    Name: "web_nginx",
    Image: "nginx:1.28",
    Mode: "replicated",
    Running: 1,
    Desired: 2,
    UpdateState: "",
    Health: "Degraded",
    Tasks: [
      {
        ID: "t1",
        Slot: 1,
        Node: "node-1",
        State: "failed",
        DesiredState: "shutdown",
        Error: "task: non-zero exit (1)",
        Message: "",
        Timestamp: "2026-12-14T10:00:00Z"
      }
    ]
  }
]

const history: Deployment[] = [
  { Time: "2026-12-14T10:00:00Z", Revision: "bbbb2222", Message: "bump", Trigger: "sync", User: "ops", Error: "" },
  { Time: "2026-12-13T10:00:00Z", Revision: "aaaa1111", Message: "init", Trigger: "auto", User: "", Error: "" }
]

const noContent = (): Response => new Response(null, { status: 204 })

function routes(): Record<string, unknown> {
  return {
    "/stacks/web/services": services,
    "/stacks/web/history": history,
    "/stacks/web/diff": {
      DeployedRevision: "aaaa1111",
      DesiredRevision: "bbbb2222",
      Lines: [" services:", "-    image: nginx:1.27", "+    image: nginx:1.28"]
    },
    "/stacks/web/events": [{ Time: "2026-12-14T10:00:00Z", Type: "service", Action: "update", Name: "web_nginx" }],
    "/stacks/web/logs?service=svc1&tail=200": new Response("hello from nginx\n", {
      headers: { "Content-Type": "text/plain" }
    }),
    "POST /stacks/web/sync": noContent(),
    "POST /stacks/web/rollback": noContent(),
    "PUT /stacks/web/autosync": noContent(),
    "DELETE /stacks/web": noContent()
  }
}

function renderDetail(isAdmin: boolean, onChange = vi.fn()): void {
  render(<StackDetail status={stackStatus({ Health: "Degraded" })} isAdmin={isAdmin} onChange={onChange} />, {
    wrapper: ChakraProvider
  })
}

describe("StackDetail", () => {
  afterEach(() => vi.unstubAllGlobals())

  it("shows services and their tasks", async () => {
    mockFetch(routes())
    renderDetail(true)

    expect(await screen.findByText("web_nginx")).toBeInTheDocument()
    expect(screen.getByText("1/2")).toBeInTheDocument()

    fireEvent.click(screen.getByRole("button", { name: "Show tasks of web_nginx" }))
    expect(screen.getByText("node-1")).toBeInTheDocument()
    expect(screen.getByText("task: non-zero exit (1)")).toBeInTheDocument()
  })

  it("disables actions for read-only users", async () => {
    mockFetch(routes())
    renderDetail(false)

    await screen.findByText("web_nginx")
    for (const name of ["Refresh", "Sync", "Delete"]) {
      expect(screen.getByRole("button", { name })).toBeDisabled()
    }
    expect(screen.getByRole("checkbox", { name: "Auto-sync" })).toBeDisabled()
  })

  it("syncs and reports the change", async () => {
    const fetchMock = mockFetch(routes())
    const onChange = vi.fn()
    renderDetail(true, onChange)

    fireEvent.click(screen.getByRole("button", { name: "Sync" }))

    await waitFor(() => expect(onChange).toHaveBeenCalled())
    expect(fetchMock).toHaveBeenCalledWith("/stacks/web/sync", expect.objectContaining({ method: "POST" }))
    expect(await screen.findByText("Sync: done")).toBeInTheDocument()
  })

  it("turns auto-sync off", async () => {
    const fetchMock = mockFetch(routes())
    renderDetail(true)

    fireEvent.click(screen.getByRole("checkbox", { name: "Auto-sync" }))

    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(
        "/stacks/web/autosync",
        expect.objectContaining({ body: '{"Enabled":false}' })
      )
    )
  })

  it("deletes only after confirmation", async () => {
    const fetchMock = mockFetch(routes())
    renderDetail(true)

    fireEvent.click(screen.getByRole("button", { name: "Delete" }))
    const dialog = await screen.findByRole("alertdialog")
    expect(within(dialog).getByText("Delete web?")).toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalledWith("/stacks/web", expect.anything())

    fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }))

    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith("/stacks/web", expect.objectContaining({ method: "DELETE" }))
    )
  })

  it("shows the diff", async () => {
    mockFetch(routes())
    renderDetail(true)

    fireEvent.click(screen.getByRole("tab", { name: "Diff" }))

    const lines = await screen.findAllByTestId("diff-line")
    expect(lines.map(line => line.textContent)).toEqual([
      " services:",
      "-    image: nginx:1.27",
      "+    image: nginx:1.28"
    ])
  })

  it("rolls back to a revision from the history", async () => {
    const fetchMock = mockFetch(routes())
    renderDetail(true)

    fireEvent.click(screen.getByRole("tab", { name: "History" }))
    expect(await screen.findByText("bump")).toBeInTheDocument()
    fireEvent.click(screen.getAllByRole("button", { name: "Rollback" })[1])
    const dialog = await screen.findByRole("alertdialog")
    fireEvent.click(within(dialog).getByRole("button", { name: "Rollback" }))

    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(
        "/stacks/web/rollback",
        expect.objectContaining({ method: "POST", body: '{"Revision":"aaaa1111"}' })
      )
    )
  })

  it("shows logs of the first service", async () => {
    mockFetch(routes())
    renderDetail(true)

    fireEvent.click(screen.getByRole("tab", { name: "Logs" }))

    expect(await screen.findByText("hello from nginx")).toBeInTheDocument()
    expect(screen.getByRole("combobox", { name: "Service" })).toHaveValue("svc1")
  })

  it("shows events", async () => {
    mockFetch(routes())
    renderDetail(true)

    fireEvent.click(screen.getByRole("tab", { name: "Events" }))

    expect(await screen.findByText("update")).toBeInTheDocument()
  })
})
