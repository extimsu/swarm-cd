import { Badge, Box, Grid, HStack, Link, LinkBox, LinkOverlay, Text, TextProps } from "@chakra-ui/react"
import React from "react"
import { StackStatus, stackPath } from "../api"

const healthColors: Record<StackStatus["Health"], string> = {
  Healthy: "green",
  Progressing: "blue",
  Degraded: "red",
  Missing: "orange",
  Unknown: "gray"
}

const syncColors: Record<StackStatus["SyncStatus"], string> = {
  Synced: "green",
  OutOfSync: "orange",
  Unknown: "gray"
}

export function HealthBadge({ health }: Readonly<{ health: StackStatus["Health"] }>): React.ReactElement {
  return <Badge colorScheme={healthColors[health] ?? "gray"}>{health}</Badge>
}

export function SyncBadge({ status }: Readonly<{ status: StackStatus["SyncStatus"] }>): React.ReactElement {
  return <Badge colorScheme={syncColors[status] ?? "gray"}>{status === "OutOfSync" ? "Out of sync" : status}</Badge>
}

function StatusCard({ status }: Readonly<{ status: StackStatus }>): React.ReactElement {
  return (
    <LinkBox as="article" borderWidth="1px" borderRadius="sm" p={4} boxShadow="lg" _hover={{ borderColor: "teal.400" }}>
      <HStack mb={3} spacing={2} flexWrap="wrap">
        <LinkOverlay href={stackPath(status.Name)}>
          <Text fontSize="lg" fontWeight="bold">
            {status.Name}
          </Text>
        </LinkOverlay>
        <HealthBadge health={status.Health} />
        <SyncBadge status={status.SyncStatus} />
        {!status.AutoSync && <Badge>Auto-sync off</Badge>}
      </HStack>
      <Grid templateColumns="auto 1fr" gap={2}>
        {status.Error !== "" && (
          <>
            <KeyText>Error:</KeyText>
            <Text color="red.500">{status.Error}</Text>
          </>
        )}

        <KeyText>Revision:</KeyText>
        <Text>{status.Revision || "not deployed"}</Text>

        <KeyText>Repo URL:</KeyText>
        <Box>
          <Link color="teal.500" href={status.RepoURL} isExternal>
            {status.RepoURL}
          </Link>
        </Box>
      </Grid>
    </LinkBox>
  )
}

export function KeyText({ children, ...props }: Readonly<TextProps>): React.ReactElement {
  return (
    <Text fontWeight="bold" {...props}>
      {children}
    </Text>
  )
}

export default StatusCard
