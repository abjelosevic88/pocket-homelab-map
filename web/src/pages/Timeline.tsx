// The same layers as a list, day by day: what happened where, newest first.
// Tapping a row shows it on the map.
import { useMemo, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { useApp } from '../lib/app-context'
import { useData } from '../lib/data'
import { useLayerData } from '../lib/layers'
import { PERIODS, featureIcon, periodDays, periodText } from '../lib/map'
import { fmtDate, weekday } from '../lib/format'
import type { Feature, Period } from '../lib/types'
import { Icon } from '../components/icons'
import { Select } from '../components/Select'
import { Empty, Loading, PageHeader } from '../components/ui'

export default function Timeline() {
  const { settings } = useApp()
  const { layers: info } = useData()
  const [params, setParams] = useSearchParams()
  const navigate = useNavigate()
  const period = (params.get('period') as Period) || (settings?.period === 'all' ? '30d' : settings?.period) || '30d'
  const from = params.get('from') || ''
  const to = params.get('to') || ''
  const days = useMemo(() => periodDays(period, from, to), [period, from, to])
  const dated = useMemo(() => (info || []).filter(l => l.dated || l.key === 'spots' || l.key === 'lines'), [info])
  const [hide, setHide] = useState<Record<string, boolean>>({})
  const on = useMemo(() => Object.fromEntries(dated.map(l => [l.key, l.works && !hide[l.key] && (settings?.layers?.[l.key] ?? l.default_on)])), [dated, hide, settings?.layers])
  const { data, loading } = useLayerData(dated, on, period, from, to, days)
  const byDay = useMemo(() => {
    const m = new Map<string, Feature[]>()
    for (const l of dated) {
      if (!on[l.key]) continue
      for (const f of data[l.key]?.features || []) {
        if (!f.date || (days[0] && (f.date > days[1] || (f.end || f.date) < days[0]))) continue
        const d = f.date < days[0] ? days[0] : f.date
        if (!m.has(d)) m.set(d, [])
        m.get(d)!.push(f)
      }
    }
    const out = [...m.entries()].sort((a, b) => b[0].localeCompare(a[0]))
    for (const [, fs] of out) fs.sort((a, b) => (a.time || '99').localeCompare(b.time || '99'))
    return out
  }, [dated, on, data, days])
  const color = (k: string) => dated.find(l => l.key === k)?.color
  const setPeriod = (p: Period) => { const n = new URLSearchParams(params); n.set('period', p); if (p !== 'custom') { n.delete('from'); n.delete('to') } else { n.set('from', days[0] || periodDays('7d')[0]); n.set('to', days[1] || periodDays('7d')[1]) } setParams(n, { replace: true }) }
  const total = byDay.reduce((n, [, f]) => n + f.length, 0)
  if (!info) return <Loading />
  return (
    <div className="page stack loose">
      <PageHeader title="Timeline" sub={`${periodText(period, from, to)} · ${loading ? 'reading your apps…' : `${total.toLocaleString()} things`}`}
        actions={<Select ariaLabel="Time" value={period} onChange={v => setPeriod(v as Period)} options={PERIODS.filter(p => p.value !== 'all').map(p => ({ value: p.value, label: p.label }))} />} />
      {period === 'custom' && <div className="row tight">
        <input type="date" aria-label="First day" value={from} onChange={e => { const n = new URLSearchParams(params); n.set('from', e.target.value); setParams(n, { replace: true }) }} />
        <span className="muted">–</span>
        <input type="date" aria-label="Last day" value={to} min={from} onChange={e => { const n = new URLSearchParams(params); n.set('to', e.target.value); setParams(n, { replace: true }) }} />
        <button type="button" className="btn sm" onClick={() => navigate(`/?period=custom&from=${from}&to=${to}`)}><Icon name="map" size={14} />On the map</button>
      </div>}
      <div className="chips" role="group" aria-label="What to show">
        {dated.filter(l => l.works).map(l => (
          <button key={l.key} type="button" className={`chip ${on[l.key] ? 'on' : ''}`} aria-pressed={!!on[l.key]} onClick={() => setHide(h => ({ ...h, [l.key]: !!on[l.key] }))}>
            <span className="chip-dot" style={{ background: l.color }} />{l.name}
          </button>
        ))}
      </div>
      {!loading && !byDay.length && <Empty title="Nothing in this time" icon="calendar">Pick a longer time, or switch more apps on in Settings → Connected apps.</Empty>}
      {byDay.map(([d, fs]) => (
        <section key={d} className="card flush">
          <div className="tl-head">
            <b>{weekday(d, true)}, {fmtDate(d)}</b><span className="muted small">{fs.length}</span><span className="spacer" />
            <button type="button" className="btn ghost sm" onClick={() => navigate(`/?period=custom&from=${d}&to=${d}`)}><Icon name="map" size={14} />The day on the map</button>
          </div>
          <ul className="list">
            {fs.map(f => (
              <li key={f.id}>
                <button type="button" className="list-row tl-row" onClick={() => navigate(`/?period=custom&from=${d}&to=${d}&f=${encodeURIComponent(f.id)}`)}>
                  <span className="tl-time muted small">{f.time || ''}</span>
                  {f.thumb ? <img className="tl-thumb" src={f.thumb} alt="" loading="lazy" /> : <span className="tl-ico" style={{ background: f.color || color(f.layer) }}><Icon name={featureIcon(f)} size={13} strokeWidth={2.2} /></span>}
                  <span className="grow min0"><span className="ellipsis block-line">{f.title}</span><span className="muted tiny ellipsis block-line">{[f.sub, ...(f.facts || [])].filter(Boolean).join(' · ')}</span></span>
                </button>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  )
}
