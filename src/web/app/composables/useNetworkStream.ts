import { useDocumentVisibility } from '@vueuse/core'
import { onScopeDispose, shallowRef, watch } from 'vue'

export interface NetworkSample {
  /** Unix time in milliseconds */
  Time: number
  /** Bits per second */
  RX: number
  TX: number
}

const MIN_SAMPLES = 60

/** Live network throughput. Only connected while the page is visible. */
export function useNetworkStream() {
  const samples = shallowRef<NetworkSample[]>([])
  const visibility = useDocumentVisibility()
  let stream: EventSource | undefined
  let retry: ReturnType<typeof setTimeout> | undefined
  let size = MIN_SAMPLES

  function close() {
    clearTimeout(retry)
    stream?.close()
    stream = undefined
  }

  function open() {
    close()
    const source = new EventSource('/api/stats/netstatstream')
    stream = source
    // All buffered samples, sent once for each connection
    source.addEventListener('history', (event) => {
      samples.value = JSON.parse(event.data) ?? []
      size = Math.max(MIN_SAMPLES, samples.value.length)
    })
    source.addEventListener('sample', (event) => {
      samples.value = [...samples.value, JSON.parse(event.data)].slice(-size)
    })
    source.onerror = () => {
      // The browser reconnects by itself, except after an error response
      if (source.readyState === EventSource.CLOSED && stream === source) {
        retry = setTimeout(open, 5000)
      }
    }
  }

  watch(visibility, state => (state === 'visible' ? open() : close()), { immediate: true })
  onScopeDispose(close)

  return samples
}
