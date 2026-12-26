/** The countries of the bundled world map as rows of dots */
export interface Country {
  code: string
  /** Outline, for the pointer */
  path: string
  dots: string
  /** Middle of its largest part */
  x: number
  y: number
}

const step = 9.5
type Point = [x: number, y: number]

/** The map only uses straight lines, in absolute and relative coordinates */
function polygonsOf(path: string) {
  const polygons: Point[][] = []
  let [x, y] = [0, 0]
  for (const part of path.match(/M[^MZ]*Z?/g) ?? []) {
    const points: Point[] = []
    for (const [, command, values] of part.matchAll(/([ML])([^ML]*)/gi)) {
      const numbers = (values!.match(/-?\d*\.?\d+/g) ?? []).map(Number)
      for (let i = 0; i + 1 < numbers.length; i += 2) {
        const relative = command === 'l' || command === 'm'
        x = numbers[i]! + (relative ? x : 0)
        y = numbers[i + 1]! + (relative ? y : 0)
        points.push([x, y])
      }
    }
    if (points[0]) [x, y] = points[0]
    if (points.length > 2) polygons.push(points)
  }
  return polygons
}

function contains(polygon: Point[], x: number, y: number) {
  let inside = false
  let previous = polygon.at(-1)!
  for (const point of polygon) {
    if ((point[1] > y) !== (previous[1] > y) && x < (previous[0] - point[0]) * (y - point[1]) / (previous[1] - point[1]) + point[0]) inside = !inside
    previous = point
  }
  return inside
}

function toCountry(code: string, path: string): Country {
  const boxes = polygonsOf(path).map((polygon) => {
    const xs = polygon.map(([x]) => x)
    const ys = polygon.map(([, y]) => y)
    return { polygon, left: Math.min(...xs), right: Math.max(...xs), top: Math.min(...ys), bottom: Math.max(...ys) }
  })
  let dots = ''
  for (const { polygon, left, right, top, bottom } of boxes) {
    // All countries share one grid, with every second row moved by half a step
    for (let row = Math.ceil(top / (step * 0.87)); row * step * 0.87 <= bottom; row++) {
      const y = row * step * 0.87
      const shift = row % 2 ? step / 2 : 0
      for (let x = Math.ceil((left - shift) / step) * step + shift; x <= right; x += step) {
        if (contains(polygon, x, y)) dots += `M${x.toFixed(1)} ${y.toFixed(1)}h0`
      }
    }
  }
  const size = (box: typeof boxes[number]) => (box.right - box.left) * (box.bottom - box.top)
  const largest = boxes.reduce((a, b) => size(b) > size(a) ? b : a)
  const [x, y] = [(largest.left + largest.right) / 2, (largest.top + largest.bottom) / 2]
  // Some countries are smaller than the space between two dots
  return { code, path, dots: dots || `M${x.toFixed(1)} ${y.toFixed(1)}h0`, x, y }
}

export async function loadCountries(): Promise<Country[]> {
  let countries: Country[] = []
  // The map file hands its data to this global
  Object.assign(window, {
    jsVectorMap: {
      addMap: (_: string, map: { paths: Record<string, { path: string }> }) => {
        countries = Object.entries(map.paths).filter(([code]) => code !== 'AQ').map(([code, { path }]) => toCountry(code, path))
      },
    },
  })
  await import('jsvectormap/dist/maps/world.js')
  return countries
}
