// Far enough apart to tell two tags from each other
const HUES = [255, 45, 150, 330, 95, 290, 195, 15, 120, 225]

/**
 * The hue of each tag. It follows from the name, so that a tag keeps its colour.
 * Two tags only share one when there are more tags than hues.
 */
export function tagHues(tags: string[]): Record<string, number> {
  const taken = new Set<number>()
  const hues: Record<string, number> = {}
  for (const tag of [...new Set(tags)].sort()) {
    if (taken.size === HUES.length) taken.clear()
    let index = [...tag].reduce((hash, char) => (hash * 31 + char.codePointAt(0)!) >>> 0, 7) % HUES.length
    while (taken.has(index)) index = (index + 1) % HUES.length
    taken.add(index)
    hues[tag] = HUES[index]!
  }
  return hues
}
