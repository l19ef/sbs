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

export function subscriptionName(source, compact = true) {
  if (typeof source === 'string') return source
  if (source.tag?.trim()) return source.tag
  try {
    const url = new URL(source.url)
    const parts = url.pathname.split('/').filter(Boolean)
    if (!parts.length) return url.host
    const tail = [...decodeURIComponent(parts.at(-1))]
    const host = [...url.hostname]
    const separator = parts.length > 1 || url.port ? '…' : '/'
    const budget = 39 // Reserve one more character for the separator.
    if (!compact || host.length + tail.length <= budget)
      return url.hostname + separator + tail.join('')

    // Keep at least the start of the hostname and give the rest to the path ending.
    const headLength = Math.min(host.length, Math.max(8, budget - tail.length))
    return host.slice(0, headLength).join('') + '…' + tail.slice(headLength - budget).join('')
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
  ['us-dal', 'Даллас'],
  ['us-mia', 'Майами'],
  ['us-slc', 'Солт-Лейк-Сити'],
  ['us-nyc', 'Нью-Йорк'],
  ['us-lv', 'Лас-Вегас'],
])
export function usCityLabel(code) {
  const id = code.trim().toLowerCase()
  return country('US') + ' — ' + (usCityNames.get(id) || id.toUpperCase())
}

const protocolNames = new Map([
  ['vless', 'VLESS'], ['vmess', 'VMess'], ['trojan', 'Trojan'], ['shadowsocks', 'Shadowsocks'],
  ['hysteria2', 'Hysteria2'], ['socks', 'SOCKS'], ['http', 'HTTP'], ['naive', 'Naive'],
])
export function protocolLabel(value) {
  const [family, variant] = value.trim().toLowerCase().split('/')
  const name = protocolNames.get(family) || family
  if (!variant) return name
  return name + ' (' + variantLabel(value) + ')'
}

export function variantLabel(value) {
  const [family, variant] = value.toLowerCase().split('/')
  if (family === 'shadowsocks') return variant === 'plain' ? 'без плагина' : variant
  if (family === 'trojan' && variant === 'tcp+tls') return 'TLS'
  return variant.toUpperCase()
}

export function filterLabels(source) {
  const countries = (source.exclude_countries || []).map((code) => code.trim().toUpperCase().replace(/^UK$/, 'GB'))
  return [
    ...countries.map(country),
    ...(countries.includes('US') ? [] : (source.exclude_cities || []).map(usCityLabel)),
    ...(source.exclude_servers || []),
    ...(source.exclude_protocols || []).map(protocolLabel),
    ...(source.exclude || []).filter((s) => s.trim()).map((s) => '«' + s + '»'),
    ...(source.exclude_nodes?.length ? ['Узлы: ' + source.exclude_nodes.length] : []),
  ]
}

export function cleanSource(source) {
  const sub = clone(source)
  sub.url = sub.url.trim()
  if (sub.tag?.trim()) sub.tag = sub.tag.trim()
  else delete sub.tag
  for (const key of ['exclude', 'exclude_nodes', 'exclude_protocols', 'exclude_countries', 'exclude_cities', 'exclude_servers']) {
    if (sub[key]) sub[key] = sub[key].map((value) => value.trim()).filter(Boolean)
    if (!sub[key]?.length) delete sub[key]
  }
  return sub
}
