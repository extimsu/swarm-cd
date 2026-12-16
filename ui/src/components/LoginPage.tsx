import { Box, Button, Center, FormControl, FormLabel, Heading, Input, Text } from "@chakra-ui/react"
import React, { useState } from "react"
import { errorMessage, request, User } from "../api"

function LoginPage({ onLogin }: Readonly<{ onLogin: (user: User) => void }>): React.ReactElement {
  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const submit = (event: React.FormEvent): void => {
    event.preventDefault()
    setBusy(true)
    request<User>("/login", "POST", { Username: username, Password: password }).then(onLogin, (err: unknown) => {
      setError(errorMessage(err))
      setBusy(false)
    })
  }

  return (
    <Center minH="100vh">
      <Box as="form" onSubmit={submit} w="sm" p={8} borderWidth="1px" borderRadius="md" boxShadow="lg">
        <Heading size="lg" mb={6}>
          SwarmCD
        </Heading>
        <FormControl mb={4} isRequired>
          <FormLabel>Username</FormLabel>
          <Input autoComplete="username" value={username} onChange={event => setUsername(event.target.value)} />
        </FormControl>
        <FormControl mb={4} isRequired>
          <FormLabel>Password</FormLabel>
          <Input
            type="password"
            autoComplete="current-password"
            value={password}
            onChange={event => setPassword(event.target.value)}
          />
        </FormControl>
        {error !== null && (
          <Text color="red.500" mb={4}>
            {error}
          </Text>
        )}
        <Button type="submit" colorScheme="teal" w="full" isLoading={busy}>
          Log in
        </Button>
      </Box>
    </Center>
  )
}

export default LoginPage
