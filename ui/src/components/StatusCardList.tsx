import { SimpleGrid, Text } from "@chakra-ui/react"
import React from "react"
import { StackStatus } from "../api"
import StatusCard from "./StatusCard"

function StatusCardList({ statuses, query }: Readonly<{ statuses: StackStatus[]; query: string }>): React.ReactElement {
  const filtered = statuses.filter(status =>
    Object.values(status).some(value => value.toString().toLowerCase().includes(query.toLowerCase()))
  )

  return filtered.length === 0 ? (
    <Text fontSize="xl" align="center" mt={4}>
      No items available
    </Text>
  ) : (
    <SimpleGrid columns={{ base: 1, lg: 2 }} spacing={4} mt={2}>
      {filtered.map(status => (
        <StatusCard key={status.Name} status={status} />
      ))}
    </SimpleGrid>
  )
}

export default StatusCardList
