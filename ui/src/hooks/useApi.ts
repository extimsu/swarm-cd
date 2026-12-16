import { useCallback, useEffect, useState } from "react"
import { errorMessage, request } from "../api"

/**
 * Fetches path, then again every intervalMs if it is above 0, and whenever
 * version or reload() changes it. A null path fetches nothing.
 */
export default function useApi<T>(
  path: string | null,
  intervalMs = 0,
  version = 0
): { data: T | null; error: string | null; reload: () => void } {
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [tick, setTick] = useState(0)

  useEffect(() => {
    if (path === null) {
      return
    }
    let cancelled = false
    const load = (): void => {
      request<T>(path).then(
        result => {
          if (!cancelled) {
            setData(result)
            setError(null)
          }
        },
        (err: unknown) => {
          if (!cancelled) {
            setError(errorMessage(err))
          }
        }
      )
    }
    load()
    const intervalId = intervalMs > 0 ? setInterval(load, intervalMs) : undefined
    return () => {
      cancelled = true
      clearInterval(intervalId)
    }
  }, [path, intervalMs, version, tick])

  const reload = useCallback(() => setTick(t => t + 1), [])
  return { data, error, reload }
}
