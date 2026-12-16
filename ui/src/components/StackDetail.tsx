import {
  AlertDialog,
  AlertDialogBody,
  AlertDialogContent,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogOverlay,
  Box,
  Button,
  Checkbox,
  Flex,
  FormControl,
  FormLabel,
  Grid,
  Heading,
  HStack,
  IconButton,
  Link,
  Select,
  Spinner,
  Switch,
  Tab,
  Table,
  TableContainer,
  TabList,
  TabPanel,
  TabPanels,
  Tabs,
  Tbody,
  Td,
  Text,
  Th,
  Thead,
  Tr,
  useColorModeValue,
  useToast
} from "@chakra-ui/react"
import { ChevronDownIcon, ChevronRightIcon } from "@chakra-ui/icons"
import React, { useRef, useState } from "react"
import { Deployment, Diff, errorMessage, formatTime, request, Service, StackEvent, StackStatus } from "../api"
import useApi from "../hooks/useApi"
import { HealthBadge, KeyText, SyncBadge } from "./StatusCard"

interface Confirmation {
  title: string
  body: string
  label: string
  action: () => Promise<unknown>
}

function StackDetail({
  status,
  isAdmin,
  onChange
}: Readonly<{ status: StackStatus; isAdmin: boolean; onChange: () => void }>): React.ReactElement {
  const toast = useToast()
  const [busy, setBusy] = useState<string | null>(null)
  const [confirmation, setConfirmation] = useState<Confirmation | null>(null)
  // bumped after every action so the open tab reloads
  const [version, setVersion] = useState(0)
  const base = `/stacks/${encodeURIComponent(status.Name)}`

  const run = (label: string, action: () => Promise<unknown>): void => {
    setBusy(label)
    void action()
      .then(
        () => toast({ status: "success", title: `${label}: done` }),
        (err: unknown) => toast({ status: "error", title: `${label} failed`, description: errorMessage(err) })
      )
      .finally(() => {
        setBusy(null)
        setVersion(v => v + 1)
        onChange()
      })
  }
  const disabled = !isAdmin || busy !== null

  return (
    <Box mt={4}>
      <Flex justify="space-between" align="center" flexWrap="wrap" gap={4} mb={4}>
        <HStack spacing={3} flexWrap="wrap">
          <Link href="#/" color="teal.500">
            Stacks
          </Link>
          <Text>/</Text>
          <Heading size="lg">{status.Name}</Heading>
          <HealthBadge health={status.Health} />
          <SyncBadge status={status.SyncStatus} />
        </HStack>
        <HStack spacing={3} flexWrap="wrap">
          <FormControl display="flex" alignItems="center" w="auto">
            <FormLabel htmlFor="auto-sync" mb={0}>
              Auto-sync
            </FormLabel>
            <Switch
              id="auto-sync"
              isChecked={status.AutoSync}
              isDisabled={disabled}
              onChange={event => {
                const enabled = event.target.checked
                run(`Auto-sync ${enabled ? "on" : "off"}`, () =>
                  request(`${base}/autosync`, "PUT", { Enabled: enabled })
                )
              }}
            />
          </FormControl>
          <Button
            isDisabled={disabled}
            isLoading={busy === "Refresh"}
            onClick={() => run("Refresh", () => request(`${base}/refresh`, "POST"))}
          >
            Refresh
          </Button>
          <Button
            colorScheme="teal"
            isDisabled={disabled}
            isLoading={busy === "Sync"}
            onClick={() => run("Sync", () => request(`${base}/sync`, "POST"))}
          >
            Sync
          </Button>
          <Button
            colorScheme="red"
            variant="outline"
            isDisabled={disabled}
            isLoading={busy === "Delete"}
            onClick={() =>
              setConfirmation({
                title: `Delete ${status.Name}?`,
                body: "This removes the stack's services from the swarm and turns auto-sync off. Sync deploys it again.",
                label: "Delete",
                action: () => request(base, "DELETE")
              })
            }
          >
            Delete
          </Button>
        </HStack>
      </Flex>

      <Grid templateColumns="auto 1fr" gap={2} mb={6}>
        {status.Error !== "" && (
          <>
            <KeyText>Error:</KeyText>
            <Text color="red.500">{status.Error}</Text>
          </>
        )}
        <KeyText>Deployed revision:</KeyText>
        <Text>{status.Revision || "not deployed"}</Text>
        <KeyText>Git revision:</KeyText>
        <Text>{status.DesiredRevision || "unknown"}</Text>
        <KeyText>Last synced:</KeyText>
        <Text>{formatTime(status.LastSynced)}</Text>
        <KeyText>Repo URL:</KeyText>
        <Box>
          <Link color="teal.500" href={status.RepoURL} isExternal>
            {status.RepoURL}
          </Link>
        </Box>
      </Grid>

      <Tabs isLazy colorScheme="teal">
        <TabList>
          <Tab>Services</Tab>
          <Tab>Diff</Tab>
          <Tab>History</Tab>
          <Tab>Logs</Tab>
          <Tab>Events</Tab>
        </TabList>
        <TabPanels>
          <TabPanel px={0}>
            <ServicesTab base={base} version={version} />
          </TabPanel>
          <TabPanel px={0}>
            <DiffTab base={base} version={version} />
          </TabPanel>
          <TabPanel px={0}>
            <HistoryTab
              base={base}
              version={version}
              disabled={disabled}
              onRollback={revision =>
                setConfirmation({
                  title: `Roll back ${status.Name} to ${revision}?`,
                  body: "This deploys the stack as it was at that revision and turns auto-sync off, so the next update doesn't undo it.",
                  label: "Rollback",
                  action: () => request(`${base}/rollback`, "POST", { Revision: revision })
                })
              }
            />
          </TabPanel>
          <TabPanel px={0}>
            <LogsTab base={base} />
          </TabPanel>
          <TabPanel px={0}>
            <EventsTab base={base} version={version} />
          </TabPanel>
        </TabPanels>
      </Tabs>

      <ConfirmDialog
        confirmation={confirmation}
        onClose={() => setConfirmation(null)}
        onConfirm={confirmed => {
          setConfirmation(null)
          run(confirmed.label, confirmed.action)
        }}
      />
    </Box>
  )
}

function Loading<T>({
  data,
  error,
  children
}: Readonly<{ data: T | null; error: string | null; children: (data: T) => React.ReactNode }>): React.ReactElement {
  if (error !== null) {
    return <Text color="red.500">{error}</Text>
  }
  if (data === null) {
    return <Spinner />
  }
  return <>{children(data)}</>
}

function ServicesTab({ base, version }: Readonly<{ base: string; version: number }>): React.ReactElement {
  const { data, error } = useApi<Service[]>(`${base}/services`, 5000, version)
  return (
    <Loading data={data} error={error}>
      {services =>
        services.length === 0 ? (
          <Text>No services are running. Sync deploys the stack.</Text>
        ) : (
          <TableContainer>
            <Table size="sm">
              <Thead>
                <Tr>
                  <Th />
                  <Th>Service</Th>
                  <Th>Image</Th>
                  <Th>Mode</Th>
                  <Th>Replicas</Th>
                  <Th>Health</Th>
                  <Th>Update</Th>
                </Tr>
              </Thead>
              <Tbody>
                {services.map(service => (
                  <ServiceRows key={service.ID} service={service} />
                ))}
              </Tbody>
            </Table>
          </TableContainer>
        )
      }
    </Loading>
  )
}

function ServiceRows({ service }: Readonly<{ service: Service }>): React.ReactElement {
  const [open, setOpen] = useState(false)
  return (
    <>
      <Tr>
        <Td>
          <IconButton
            aria-label={`${open ? "Hide" : "Show"} tasks of ${service.Name}`}
            icon={open ? <ChevronDownIcon /> : <ChevronRightIcon />}
            size="xs"
            variant="ghost"
            onClick={() => setOpen(!open)}
          />
        </Td>
        <Td>{service.Name}</Td>
        <Td>{service.Image}</Td>
        <Td>{service.Mode}</Td>
        <Td>
          {service.Running}/{service.Desired}
        </Td>
        <Td>
          <HealthBadge health={service.Health} />
        </Td>
        <Td>{service.UpdateState}</Td>
      </Tr>
      {open && (
        <Tr>
          <Td colSpan={7} p={0} pl={10}>
            <Table size="sm" variant="simple">
              <Thead>
                <Tr>
                  <Th>Slot</Th>
                  <Th>Node</Th>
                  <Th>State</Th>
                  <Th>Desired</Th>
                  <Th>Since</Th>
                  <Th>Message</Th>
                </Tr>
              </Thead>
              <Tbody>
                {service.Tasks.map(task => (
                  <Tr key={task.ID}>
                    <Td>{task.Slot || "-"}</Td>
                    <Td>{task.Node}</Td>
                    <Td color={task.Error ? "red.500" : undefined}>{task.State}</Td>
                    <Td>{task.DesiredState}</Td>
                    <Td>{formatTime(task.Timestamp)}</Td>
                    <Td whiteSpace="normal">{task.Error || task.Message}</Td>
                  </Tr>
                ))}
              </Tbody>
            </Table>
          </Td>
        </Tr>
      )}
    </>
  )
}

function DiffTab({ base, version }: Readonly<{ base: string; version: number }>): React.ReactElement {
  const { data, error } = useApi<Diff>(`${base}/diff`, 0, version)
  const added = useColorModeValue("green.100", "green.900")
  const removed = useColorModeValue("red.100", "red.900")
  return (
    <Loading data={data} error={error}>
      {diff => (
        <>
          <Text mb={2}>
            Deployed <b>{diff.DeployedRevision || "nothing"}</b> compared with Git{" "}
            <b>{diff.DesiredRevision || "unknown"}</b>
            {diff.Lines.every(line => line.startsWith(" ")) && " (no differences)"}
          </Text>
          <Box as="pre" fontFamily="mono" fontSize="sm" overflowX="auto" p={3} borderWidth="1px" borderRadius="sm">
            {diff.Lines.map((line, index) => (
              <Box
                key={index}
                bg={line.startsWith("+") ? added : line.startsWith("-") ? removed : undefined}
                data-testid="diff-line"
              >
                {line}
              </Box>
            ))}
          </Box>
        </>
      )}
    </Loading>
  )
}

function HistoryTab({
  base,
  version,
  disabled,
  onRollback
}: Readonly<{
  base: string
  version: number
  disabled: boolean
  onRollback: (revision: string) => void
}>): React.ReactElement {
  const { data, error } = useApi<Deployment[]>(`${base}/history`, 0, version)
  return (
    <Loading data={data} error={error}>
      {history =>
        history.length === 0 ? (
          <Text>Nothing has been deployed yet.</Text>
        ) : (
          <TableContainer>
            <Table size="sm">
              <Thead>
                <Tr>
                  <Th>Time</Th>
                  <Th>Action</Th>
                  <Th>Revision</Th>
                  <Th>Commit</Th>
                  <Th>User</Th>
                  <Th>Result</Th>
                  <Th />
                </Tr>
              </Thead>
              <Tbody>
                {history.map(deployment => (
                  <Tr key={deployment.Time + deployment.Trigger}>
                    <Td>{formatTime(deployment.Time)}</Td>
                    <Td>{deployment.Trigger}</Td>
                    <Td fontFamily="mono">{deployment.Revision}</Td>
                    <Td whiteSpace="normal">{deployment.Message}</Td>
                    <Td>{deployment.User || "swarm-cd"}</Td>
                    <Td whiteSpace="normal" color={deployment.Error ? "red.500" : undefined}>
                      {deployment.Error || "succeeded"}
                    </Td>
                    <Td>
                      {deployment.Revision && (
                        <Button size="xs" isDisabled={disabled} onClick={() => onRollback(deployment.Revision)}>
                          Rollback
                        </Button>
                      )}
                    </Td>
                  </Tr>
                ))}
              </Tbody>
            </Table>
          </TableContainer>
        )
      }
    </Loading>
  )
}

function LogsTab({ base }: Readonly<{ base: string }>): React.ReactElement {
  const services = useApi<Service[]>(`${base}/services`)
  const [chosen, setChosen] = useState("")
  const [follow, setFollow] = useState(false)
  const service = chosen || services.data?.[0]?.ID || ""
  // ponytail: following polls the last 200 lines every 3s; stream with the API's follow option if that gets heavy
  const logs = useApi<string>(
    service ? `${base}/logs?service=${encodeURIComponent(service)}&tail=200` : null,
    follow ? 3000 : 0
  )
  return (
    <Loading data={services.data} error={services.error}>
      {list =>
        list.length === 0 ? (
          <Text>No services are running.</Text>
        ) : (
          <>
            <HStack mb={3}>
              <Select aria-label="Service" maxW="sm" value={service} onChange={event => setChosen(event.target.value)}>
                {list.map(s => (
                  <option key={s.ID} value={s.ID}>
                    {s.Name}
                  </option>
                ))}
              </Select>
              <Checkbox isChecked={follow} onChange={event => setFollow(event.target.checked)}>
                Follow
              </Checkbox>
              <Button size="sm" onClick={logs.reload}>
                Reload
              </Button>
            </HStack>
            <Loading data={logs.data} error={logs.error}>
              {text => (
                <Box
                  as="pre"
                  fontFamily="mono"
                  fontSize="xs"
                  maxH="60vh"
                  overflow="auto"
                  p={3}
                  borderWidth="1px"
                  borderRadius="sm"
                >
                  {text || "No logs."}
                </Box>
              )}
            </Loading>
          </>
        )
      }
    </Loading>
  )
}

function EventsTab({ base, version }: Readonly<{ base: string; version: number }>): React.ReactElement {
  const { data, error, reload } = useApi<StackEvent[]>(`${base}/events`, 0, version)
  return (
    <Loading data={data} error={error}>
      {events => (
        <>
          <HStack mb={3} justify="space-between">
            <Text fontSize="sm">
              Service and container events of the last hour. Container events only come from the node SwarmCD talks to.
            </Text>
            <Button size="sm" onClick={reload}>
              Reload
            </Button>
          </HStack>
          {events.length === 0 ? (
            <Text>No events in the last hour.</Text>
          ) : (
            <TableContainer>
              <Table size="sm">
                <Thead>
                  <Tr>
                    <Th>Time</Th>
                    <Th>Type</Th>
                    <Th>Action</Th>
                    <Th>Name</Th>
                  </Tr>
                </Thead>
                <Tbody>
                  {events.map((event, index) => (
                    <Tr key={index}>
                      <Td>{formatTime(event.Time)}</Td>
                      <Td>{event.Type}</Td>
                      <Td>{event.Action}</Td>
                      <Td>{event.Name}</Td>
                    </Tr>
                  ))}
                </Tbody>
              </Table>
            </TableContainer>
          )}
        </>
      )}
    </Loading>
  )
}

function ConfirmDialog({
  confirmation,
  onClose,
  onConfirm
}: Readonly<{
  confirmation: Confirmation | null
  onClose: () => void
  onConfirm: (confirmation: Confirmation) => void
}>): React.ReactElement {
  const cancelRef = useRef<HTMLButtonElement>(null)
  return (
    <AlertDialog isOpen={confirmation !== null} leastDestructiveRef={cancelRef} onClose={onClose}>
      <AlertDialogOverlay>
        <AlertDialogContent>
          <AlertDialogHeader>{confirmation?.title}</AlertDialogHeader>
          <AlertDialogBody>{confirmation?.body}</AlertDialogBody>
          <AlertDialogFooter>
            <Button ref={cancelRef} onClick={onClose}>
              Cancel
            </Button>
            <Button colorScheme="red" ml={3} onClick={() => confirmation && onConfirm(confirmation)}>
              {confirmation?.label}
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialogOverlay>
    </AlertDialog>
  )
}

export default StackDetail
