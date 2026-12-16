export interface User {
  Username: string
  Role: "admin" | "readonly"
}

export interface StackStatus {
  Name: string
  Error: string
  Revision: string
  RepoURL: string
  DesiredRevision: string
  SyncStatus: "Synced" | "OutOfSync" | "Unknown"
  AutoSync: boolean
  LastSynced: string
  Health: "Healthy" | "Progressing" | "Degraded" | "Missing" | "Unknown"
}

export interface Task {
  ID: string
  Slot: number
  Node: string
  State: string
  DesiredState: string
  Error: string
  Message: string
  Timestamp: string
}

export interface Service {
  ID: string
  Name: string
  Image: string
  Mode: string
  Running: number
  Desired: number
  UpdateState: string
  Health: StackStatus["Health"]
  Tasks: Task[]
}

export interface Deployment {
  Time: string
  Revision: string
  Message: string
  Trigger: "auto" | "sync" | "rollback" | "delete"
  User: string
  Error: string
}

export interface Diff {
  DeployedRevision: string
  DesiredRevision: string
  Lines: string[]
}

export interface StackEvent {
  Time: string
  Type: string
  Action: string
  Name: string
}

export class HttpError extends Error {
  constructor(
    message: string,
    readonly status: number
  ) {
    super(message)
  }
}

let onUnauthorized = (): void => {}

/** Sets what happens when the session has expired or is missing. */
export function setUnauthorizedHandler(handler: () => void): void {
  onUnauthorized = handler
}

/** Calls the SwarmCD API. Non-GET requests send a JSON body, as the API requires. */
export async function request<T>(path: string, method = "GET", body?: unknown): Promise<T> {
  const init: RequestInit = { method }
  if (method !== "GET") {
    init.headers = { "Content-Type": "application/json" }
    init.body = JSON.stringify(body ?? {})
  }
  const response = await fetch(path, init)
  if (response.status === 401 && path !== "/login") {
    onUnauthorized()
  }
  if (!response.ok) {
    const data = (await response.json().catch(() => null)) as { error?: string } | null
    throw new HttpError(data?.error ?? `Request failed with status ${response.status}`, response.status)
  }
  if (response.status === 204) {
    return undefined as T
  }
  const type = response.headers.get("Content-Type") ?? ""
  return (type.includes("application/json") ? await response.json() : await response.text()) as T
}

export function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : "An unknown error occurred"
}

/** Formats an API timestamp; Go's zero time means it never happened. */
export function formatTime(value: string): string {
  const date = new Date(value)
  return date.getUTCFullYear() <= 1 ? "never" : date.toLocaleString()
}

/** The hash route of a stack's page. */
export function stackPath(name: string): string {
  return `#/stacks/${encodeURIComponent(name)}`
}
