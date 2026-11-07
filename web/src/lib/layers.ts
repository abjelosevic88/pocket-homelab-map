// Reading layers: each one that is on is asked for side by side and kept
// per period, so switching a layer off and on again (or going back to a
// period) does not ask again for a couple of minutes.
import { useCallback, useEffect, useRef, useState } from 'react'
import { api, V1 } from './api'
import type { Feature, LayerData, LayerInfo, Period } from './types'

type Got = { features: Feature[]; error: string; state: string; truncated: boolean; at: number }
const memory = new Map<string, Got>()
const KEEP = 110_000

const keyOf = (l: LayerInfo, from: string, to: string) => l.dated ? `${l.key}|${from}|${to}` : `${l.key}|`

/** Forget what was read (after a spot or line changed, or "refresh"). */
export function forgetLayers(prefix = '') {
  for (const k of [...memory.keys()]) if (!prefix || k.startsWith(prefix)) memory.delete(k)
}

export function useLayerData(layers: LayerInfo[], on: Record<string, boolean>, period: Period, from: string, to: string, days: [string, string]) {
  const [, bump] = useState(0)
  const busy = useRef(new Set<string>())
  const [tick, setTick] = useState(0)
  const live = useRef(true)
  useEffect(() => () => { live.current = false }, [])

  const load = useCallback((l: LayerInfo, fresh = false) => {
    const k = keyOf(l, days[0], days[1])
    const have = memory.get(k)
    if (!fresh && have && Date.now() - have.at < KEEP) return
    if (busy.current.has(k)) return
    busy.current.add(k)
    bump(n => n + 1)
    const q = new URLSearchParams({ period })
    if (period === 'custom') { q.set('from', from); q.set('to', to || from) }
    if (fresh) q.set('fresh', '1')
    api.get<{ features: Feature[]; error: string; state: string; truncated: boolean }>(`${V1}/layers/${encodeURIComponent(l.key)}?${q}`)
      .then(r => memory.set(k, { features: r.features || [], error: r.error || '', state: r.state || '', truncated: !!r.truncated, at: Date.now() }))
      .catch(e => memory.set(k, { features: have?.features || [], error: (e as Error).message, state: 'error', truncated: false, at: Date.now() - KEEP + 15_000 }))
      .finally(() => { busy.current.delete(k); if (live.current) bump(n => n + 1) })
  }, [period, from, to, days])

  useEffect(() => {
    for (const l of layers) if (on[l.key] && l.works) load(l)
  }, [layers, on, load, tick])

  const refresh = useCallback(() => {
    for (const l of layers) if (on[l.key] && l.works) load(l, true)
  }, [layers, on, load])

  const data: Record<string, LayerData> = {}
  let loading = false
  for (const l of layers) {
    const k = keyOf(l, days[0], days[1])
    const g = memory.get(k)
    const isBusy = busy.current.has(k)
    if (on[l.key] && l.works && (isBusy || !g)) loading = true
    data[l.key] = { features: g?.features || [], loading: isBusy || (!g && !!on[l.key] && l.works), error: g?.error || '', state: g?.state || '', truncated: !!g?.truncated }
  }
  return { data, loading, refresh, again: () => setTick(t => t + 1) }
}
