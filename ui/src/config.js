export const clone = (value) => JSON.parse(JSON.stringify(value))
const equal = (a, b) => JSON.stringify(a) === JSON.stringify(b)
const object = (value) => value !== null && typeof value === 'object'

// Patch individual fields so comments on untouched HuJSON members survive edits.
export function changes(before, after, path) {
  if (equal(before, after)) return []
  if (before === undefined) return [{ op: 'add', path, value: after }]
  if (after === undefined) return [{ op: 'remove', path }]
  if (Array.isArray(before) && Array.isArray(after)) {
    let first = 0,
      end = before.length,
      nextEnd = after.length
    while (first < end && first < nextEnd && equal(before[first], after[first])) first++
    while (end > first && nextEnd > first && equal(before[end - 1], after[nextEnd - 1])) {
      end--
      nextEnd--
    }
    const patch = []
    const commonEnd = Math.min(end, nextEnd)
    for (let i = first; i < commonEnd; i++) patch.push(...changes(before[i], after[i], path + '/' + i))
    for (let i = end - 1; i >= commonEnd; i--) patch.push({ op: 'remove', path: path + '/' + i })
    for (let i = commonEnd; i < nextEnd; i++) patch.push({ op: 'add', path: path + '/' + i, value: after[i] })
    return patch
  }
  if (object(before) && object(after) && !Array.isArray(before) && !Array.isArray(after)) {
    return [...new Set([...Object.keys(before), ...Object.keys(after)])].flatMap((key) =>
      changes(before[key], after[key], path + '/' + key.replaceAll('~', '~0').replaceAll('/', '~1')),
    )
  }
  return [{ op: 'replace', path, value: after }]
}

export async function request(url, options) {
  const response = await fetch(url, options)
  if (!response.ok) throw new Error((await response.text()).trim() || response.statusText)
  return response
}

export function endpoint(url) {
  try {
    return new URL(url).host
  } catch {
    return url ? 'Адрес подписки' : ''
  }
}
