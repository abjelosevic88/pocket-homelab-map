// Words, icons and colours for layers, spots and periods.
import type { AppSlug, AppStateName, Feature, Period, SpotKind, Units } from './types'
import { addDays, fmtDate, todayISO } from './format'

export const APP_INFO: Record<AppSlug | 'immich', { name: string; icon: string }> = {
  movement: { name: 'Pocket Movement', icon: 'navigation' },
  places: { name: 'Pocket Places', icon: 'star' },
  trails: { name: 'Pocket Trails', icon: 'mountain' },
  travel: { name: 'Pocket Travel', icon: 'plane' },
  garage: { name: 'Pocket Garage', icon: 'car' },
  money: { name: 'Pocket Money', icon: 'wallet' },
  league: { name: 'Pocket League', icon: 'ball' },
  weather: { name: 'Pocket Weather', icon: 'sun' },
  immich: { name: 'Immich', icon: 'camera' },
}

export const GROUP_NAME: Record<string, string> = { '': 'Yours', ...Object.fromEntries(Object.entries(APP_INFO).map(([k, v]) => [k, v.name])) }

export const STATE_WORDS: Record<AppStateName, string> = {
  on: 'connected', partly: 'partly connected', off: 'switched off here', link_off: 'not switched on in Pocket Core', missing: 'not on this box',
  old: 'needs a newer version', no_core: 'no Pocket Core', not_set_up: 'not set up', error: 'not reachable',
}

export const SPOT: Record<SpotKind, { label: string; icon: string }> = {
  pin: { label: 'Pin', icon: 'pin' },
  star: { label: 'Favourite', icon: 'star' },
  home: { label: 'Home or a stay', icon: 'home' },
  work: { label: 'Work', icon: 'building' },
  food: { label: 'Food', icon: 'utensils' },
  coffee: { label: 'Coffee', icon: 'coffee' },
  view: { label: 'View', icon: 'eye' },
  nature: { label: 'Nature', icon: 'tree' },
  camp: { label: 'Camp', icon: 'tent' },
  parking: { label: 'Parking', icon: 'parking' },
  shop: { label: 'Shop', icon: 'cart' },
  culture: { label: 'Culture', icon: 'landmark' },
  sport: { label: 'Sport', icon: 'ball' },
}
export const SPOT_KINDS = Object.keys(SPOT) as SpotKind[]

/** The icon for a feature's own icon key (spot kinds, journeys, layers). */
const ICONS: Record<string, string> = {
  ...Object.fromEntries(Object.entries(SPOT).map(([k, v]) => [k, v.icon])),
  'mode-walking': 'footprints', 'mode-running': 'run', 'mode-cycling': 'bike', 'mode-driving': 'car', 'mode-bus': 'bus', 'mode-train': 'bus',
  'mode-boat': 'waves', 'mode-flying': 'plane', 'mode-unknown': 'route', stop: 'clock',
}
export function featureIcon(f: Pick<Feature, 'icon'>, fallback = 'pin'): string { return (f.icon && (ICONS[f.icon] || f.icon)) || fallback }

export const LINE_COLORS = ['#7c3aed', '#e11d48', '#2563eb', '#16a34a', '#ea580c', '#0891b2', '#c026d3', '#475569']

export const PERIODS: { value: Period; label: string; short: string }[] = [
  { value: 'today', label: 'Today', short: 'Today' },
  { value: '7d', label: 'Last 7 days', short: '7 days' },
  { value: '30d', label: 'Last 30 days', short: '30 days' },
  { value: '90d', label: 'Last 3 months', short: '3 months' },
  { value: 'year', label: 'This year', short: 'Year' },
  { value: 'all', label: 'Everything', short: 'All' },
  { value: 'custom', label: 'Pick days…', short: 'Days' },
]

/** The first and last day a period shows ('' = no limit). */
export function periodDays(p: Period, from = '', to = ''): [string, string] {
  const t = todayISO()
  switch (p) {
    case 'today': return [t, t]
    case '7d': return [addDays(t, -6), t]
    case '30d': return [addDays(t, -29), t]
    case '90d': return [addDays(t, -89), t]
    case 'year': return [t.slice(0, 4) + '-01-01', t]
    case 'all': return ['', '']
    default: return [from, to || from]
  }
}

export function periodText(p: Period, from = '', to = ''): string {
  if (p !== 'custom') return PERIODS.find(x => x.value === p)?.label || p
  if (!from) return 'Pick days'
  if (!to || to === from) return fmtDate(from)
  return `${fmtDate(from, from.slice(0, 4) !== to.slice(0, 4))} – ${fmtDate(to)}`
}

// ---- units ----

export function fmtDist(m: number | null | undefined, u: Units = 'metric'): string {
  if (m == null) return '—'
  if (u === 'imperial') { const mi = m / 1609.344; return `${mi < 10 ? mi.toFixed(1) : Math.round(mi)} mi` }
  const km = m / 1000
  if (km < 1) return `${Math.round(m)} m`
  return `${km < 10 ? km.toFixed(1) : Math.round(km)} km`
}

/** A feature's day (and how long it lasted) in words. */
export function featureWhen(f: Feature): string {
  if (!f.date) return ''
  if (f.end && f.end !== f.date) return `${fmtDate(f.date, false)} – ${fmtDate(f.end)}`
  return f.time ? `${fmtDate(f.date)} · ${f.time}` : fmtDate(f.date)
}

/** Is the address one of Map's own pages? */
export const internal = (url?: string) => !!url && url.startsWith('/') && !url.startsWith('//')
