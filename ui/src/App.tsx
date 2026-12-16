import { Center, Container, Spinner, Text } from "@chakra-ui/react"
import React, { useEffect, useState } from "react"
import { errorMessage, HttpError, request, setUnauthorizedHandler, StackStatus, User } from "./api"
import HeaderBar from "./components/HeaderBar"
import LoginPage from "./components/LoginPage"
import StackDetail from "./components/StackDetail"
import StatusCardList from "./components/StatusCardList"
import useApi from "./hooks/useApi"

function App(): React.ReactElement {
  // undefined while the session is being checked, null when logged out
  const [user, setUser] = useState<User | null | undefined>(undefined)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    setUnauthorizedHandler(() => setUser(null))
    request<User>("/me").then(setUser, (err: unknown) => {
      if (err instanceof HttpError && err.status === 401) {
        setUser(null)
      } else {
        setError(errorMessage(err))
      }
    })
  }, [])

  if (error !== null) {
    return (
      <Text fontSize="xl" align="center" color="red.500" mt={8}>
        {error}
      </Text>
    )
  }
  if (user === undefined) {
    return (
      <Center mt={8}>
        <Spinner />
      </Center>
    )
  }
  if (user === null) {
    return <LoginPage onLogin={setUser} />
  }
  const logout = (): void => {
    void request("/logout", "POST").finally(() => setUser(null))
  }
  return <Dashboard user={user} onLogout={logout} />
}

/** Returns the stack name of a #/stacks/<name> route, or null for the stack list. */
function useStackRoute(): string | null {
  const [hash, setHash] = useState(window.location.hash)
  useEffect(() => {
    const onChange = (): void => setHash(window.location.hash)
    window.addEventListener("hashchange", onChange)
    return () => window.removeEventListener("hashchange", onChange)
  }, [])
  const match = /^#\/stacks\/(.+)$/.exec(hash)
  return match ? decodeURIComponent(match[1]) : null
}

function Dashboard({ user, onLogout }: Readonly<{ user: User; onLogout: () => void }>): React.ReactElement {
  const { data, error, reload } = useApi<StackStatus[]>("/stacks", 5000)
  const [searchQuery, setSearchQuery] = useState("")
  const stackName = useStackRoute()
  const stack = data?.find(status => status.Name === stackName)

  let content: React.ReactNode
  if (error !== null) {
    content = (
      <Text fontSize="xl" align="center" color="red.500">
        {error}
      </Text>
    )
  } else if (stackName === null) {
    content = <StatusCardList statuses={data ?? []} query={searchQuery} />
  } else if (data === null) {
    content = <Spinner />
  } else if (stack === undefined) {
    content = (
      <Text fontSize="xl" align="center" mt={4}>
        No stack named {stackName}
      </Text>
    )
  } else {
    content = <StackDetail status={stack} isAdmin={user.Role === "admin"} onChange={reload} />
  }

  return (
    <Container maxW="container.xl" mt={4}>
      <HeaderBar onQueryChange={setSearchQuery} error={error !== null} user={user} onLogout={onLogout} />
      {content}
    </Container>
  )
}

export default App
