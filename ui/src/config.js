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

export function subscriptionName(source) {
  if (typeof source === 'string') return source
  if (source.tag?.trim()) return source.tag
  try {
    const url = new URL(source.url)
    const segment = url.pathname.split('/').filter(Boolean).pop()
    return segment ? decodeURIComponent(segment) : url.host
  } catch {
    return endpoint(source.url)
  }
}

const names = new Intl.DisplayNames(['ru'], { type: 'region' })
export function country(code) {
  if (!/^[A-Z]{2}$/.test(code)) return code
  const flag = String.fromCodePoint(...[...code].map((c) => 127397 + c.charCodeAt(0)))
  return flag + ' ' + (code === 'US' ? 'США' : names.of(code))
}

const usCityNames = new Map([
  ['us-slc', 'Солт-Лейк-Сити'],
  ['us-nyc', 'Нью-Йорк'],
  ['us-lv', 'Лас-Вегас'],
])
export function city(code) {
  const id = code.trim().toLowerCase()
  return usCityNames.get(id) || id.toUpperCase()
}

export function filterLabels(source) {
  return [
    ...(source.exclude_countries || []).map((code) =>
      country(code.trim().toUpperCase().replace(/^UK$/, 'GB')),
    ),
    ...(source.exclude_cities || []).map(city),
    ...(source.exclude_protocols || []),
    ...(source.exclude || []).filter((s) => s.trim()).map((s) => '«' + s + '»'),
    ...(source.exclude_nodes?.length ? ['Узлы: ' + source.exclude_nodes.length] : []),
  ]
}

export function cleanSource(source) {
  const sub = clone(source)
  sub.url = sub.url.trim()
  if (sub.tag?.trim()) sub.tag = sub.tag.trim()
  else delete sub.tag
  for (const key of ['exclude', 'exclude_nodes', 'exclude_protocols', 'exclude_countries', 'exclude_cities']) {
    if (sub[key]) sub[key] = sub[key].map((value) => value.trim()).filter(Boolean)
    if (!sub[key]?.length) delete sub[key]
  }
  return sub
}
