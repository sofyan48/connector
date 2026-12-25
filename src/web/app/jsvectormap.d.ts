declare module 'jsvectormap' {
  interface Region {
    element: { setStyle: (property: string, value: string) => void }
  }

  export default class JsVectorMap {
    constructor(options: Record<string, unknown>)
    regions: Record<string, Region | undefined>
    updateSize(): void
    destroy(): void
  }
}

declare module 'jsvectormap/dist/maps/world.js'
