import { run } from './action'
import { api } from './api'
import type { EventAnalysis } from './securityEvents'

/** Sends an event to the language model. Returns nothing if it failed, the user is told why */
export async function analyzeEvent(id: number | string) {
  let result: EventAnalysis | undefined
  await run(async () => {
    // Longer than the limit of Connector, to get its error message
    result = await api.post<EventAnalysis>('/api/securityevents/analyze', { id }, 200_000)
  })
  return result
}
