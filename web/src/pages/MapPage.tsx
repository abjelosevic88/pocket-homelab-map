// The map: every layer you switch on, for the time you pick. A panel (a
// sheet on a phone) lists the layers by app with their switches; tapping a
// line or a pin shows what it is and opens it in its own app.
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { api, V1 } from '../lib/api'
import { useApp } from '../lib/app-context'
import { announceChange, useData, useOnChange } from '../lib/data'
import { forgetLayers, useLayerData } from '../lib/layers'
import { APP_INFO, GROUP_NAME, PERIODS, STATE_WORDS, featureIcon, featureWhen, internal, periodDays, periodText } from '../lib/map'
import type { Feature, FoundPlace, LayerInfo, Line, MapStyle, Period, Settings, Spot } from '../lib/types'
import { MapView, type MapHandle } from '../components/MapView'
import { ImportModal, LineForm, RecapModal, SpotForm, ViewForm } from '../components/Forms'
import { Icon } from '../components/icons'
import { Select } from '../components/Select'
import { Modal, Spinner, Switch, errMsg, useDebounce, useIsMobile, useToast } from '../components/ui'

type Mode = null | 'pick' | 'draw'

export default function MapPage() {
  const { settings, setSettings } = useApp()
  const { layers: info, summary, reloadApps } = useData()
  const [params, setParams] = useSearchParams()
  const navigate = useNavigate()
  const mobile = useIsMobile()
  const { toast } = useToast()
  const mapRef = useRef<MapHandle>(null)

  // ---- the time ----
  const period = (params.get('period') as Period) || settings?.period || '30d'
  const from = params.get('from') || ''
  const to = params.get('to') || ''
  const days = useMemo(() => periodDays(period, from, to), [period, from, to])
  const setPeriod = (p: Period, f = '', t = '') => {
    const n = new URLSearchParams(params)
    n.set('period', p)
    if (p === 'custom') { n.set('from', f); n.set('to', t || f) } else { n.delete('from'); n.delete('to') }
    n.delete('f')
    setParams(n, { replace: true })
    fitNext.current = true
  }

  // ---- the layers that are on ----
  const viewId = Number(params.get('view') || 0)
  const view = summary?.views.find(v => v.id === viewId) || null
  const [on, setOn] = useState<Record<string, boolean>>({})
  const layers = useMemo(() => info || [], [info])
  const ready = !!info && Object.keys(on).length > 0
  useEffect(() => {
    if (!info) return
    if (view) setOn(Object.fromEntries(info.map(l => [l.key, view.layers.includes(l.key)])))
    else if (!Object.keys(on).length) setOn(Object.fromEntries(info.map(l => [l.key, l.on])))
  }, [info, viewId]) // eslint-disable-line react-hooks/exhaustive-deps
  // a view brings its time and its place
  useEffect(() => {
    if (!view) return
    const n = new URLSearchParams(params)
    n.set('period', view.period)
    if (view.period === 'custom') { n.set('from', view.date_from); n.set('to', view.date_to) } else { n.delete('from'); n.delete('to') }
    setParams(n, { replace: true })
    if (view.zoom > 0 && view.lat != null && view.lng != null) { fitNext.current = false; setTimeout(() => mapRef.current?.flyTo(view.lat!, view.lng!, view.zoom), 50) } else fitNext.current = true
  }, [viewId]) // eslint-disable-line react-hooks/exhaustive-deps

  const saveTimer = useRef<number>(0)
  const toggle = (key: string, v: boolean) => {
    const next = { ...on, [key]: v }
    setOn(next)
    if (view) return // trying things in a saved view does not change your defaults
    window.clearTimeout(saveTimer.current)
    saveTimer.current = window.setTimeout(() => {
      api.put<Settings>(`${V1}/settings`, { layers: next }).then(setSettings).catch(() => {})
    }, 700)
  }

  const { data, loading, refresh } = useLayerData(layers, on, period, from, to, days)
  useOnChange(useCallback(() => { forgetLayers('spots|'); forgetLayers('lines|') }, []))

  // what the map draws: the layers that are on, dated ones cut to the days
  const shown = useMemo(() => layers.filter(l => on[l.key] && l.works).map(l => ({
    key: l.key, color: l.color,
    features: data[l.key]?.features.filter(f => !l.dated || !f.date || inDays(f, days)) || [],
  })), [layers, on, data, days])
  const all = useMemo(() => shown.flatMap(l => l.features), [shown])

  // fit to what is shown once it has all come in (on opening and a new period)
  const fitNext = useRef(true)
  useEffect(() => {
    if (!ready || loading || !fitNext.current || params.get('f')) return
    fitNext.current = false
    // dated things lead (what happened in this time); "any time" layers only when there is nothing else
    const dated = shown.filter(l => layers.find(x => x.key === l.key)?.dated).flatMap(l => l.features)
    const pad = mobile ? 0 : 330
    if (period !== 'all' && dated.length) mapRef.current?.fitTo(dated, pad)
    else if (all.length) mapRef.current?.fitTo(all, pad)
    else if (settings?.home_lat != null && settings.home_lng != null) mapRef.current?.flyTo(settings.home_lat, settings.home_lng, settings.home_zoom || 12)
  }, [ready, loading, all]) // eslint-disable-line react-hooks/exhaustive-deps

  // ---- what is selected ----
  const selId = params.get('f')
  const selected = useMemo(() => all.find(f => f.id === selId) || null, [all, selId])
  const flown = useRef('')
  useEffect(() => {
    if (selected && flown.current !== selected.id) {
      flown.current = selected.id
      if (selected.kind === 'line') mapRef.current?.fitTo([selected], mobile ? 0 : 330)
      else mapRef.current?.flyTo(selected.lat, selected.lng)
    }
  }, [selected])
  const select = (f: Feature | null) => {
    const n = new URLSearchParams(params)
    if (f) { n.set('f', f.id); flown.current = f.id } else n.delete('f')
    setParams(n, { replace: true })
  }

  // ---- adding and drawing ----
  const [mode, setMode] = useState<Mode>(null)
  const [pts, setPts] = useState<[number, number][]>([])
  const [newSpot, setNewSpot] = useState<{ lat: number; lng: number; name?: string; address?: string } | null>(null)
  const [editSpot, setEditSpot] = useState<Spot | null>(null)
  const [editLine, setEditLine] = useState<Line | null>(null)
  const [saveLine, setSaveLine] = useState(false)
  const [importing, setImporting] = useState(false)
  const [saveView, setSaveView] = useState(false)
  const [recap, setRecap] = useState(false)
  const [sheet, setSheet] = useState(false)
  const [found, setFound] = useState<FoundPlace | null>(null)
  const style: MapStyle = settings?.map_style || 'streets'
  const setStyle = (s: MapStyle) => api.put<Settings>(`${V1}/settings`, { map_style: s }).then(setSettings).catch(() => {})

  // ?add=spot|line|file from the sidebar or the palette
  useEffect(() => {
    const a = params.get('add')
    if (!a) return
    const n = new URLSearchParams(params); n.delete('add'); setParams(n, { replace: true })
    if (a === 'spot') { setMode('pick'); select(null) }
    if (a === 'line') { setMode('draw'); setPts([]); select(null) }
    if (a === 'file') setImporting(true)
    if (a === 'view') setSaveView(true)
  }, [params]) // eslint-disable-line react-hooks/exhaustive-deps

  const openOwn = async (f: Feature) => {
    const [layer, id] = f.id.split(':')
    try {
      if (layer === 'spots') setEditSpot(await api.get<Spot>(`${V1}/spots/${id}`))
      else setEditLine(await api.get<Line>(`${V1}/lines/${id}`))
    } catch (e) { toast(errMsg(e), 'err') }
  }
  const toPlaces = async (f: Feature) => {
    try {
      const r = await api.post<{ url: string }>(`${V1}/spots/${f.id.split(':')[1]}/place`)
      toast('Saved in Pocket Places'); if (r.url) window.open(r.url, '_blank', 'noopener')
    } catch (e) { toast(errMsg(e), 'err') }
  }
  const locate = () => {
    if (!navigator.geolocation) { toast('This browser cannot tell where you are', 'err'); return }
    navigator.geolocation.getCurrentPosition(p => mapRef.current?.flyTo(p.coords.latitude, p.coords.longitude, 15), () => toast('Your browser did not share where you are', 'err'), { timeout: 10000 })
  }

  const count = all.length
  const placesOk = !!useData().apps?.find(a => a.slug === 'places' && a.via !== '' && a.on.includes('places:write'))
  const panel = <LayerPanel layers={layers} on={on} data={data} onToggle={toggle} period={period} from={from} to={to} onPeriod={setPeriod}
    view={view} onLeaveView={() => { const n = new URLSearchParams(params); n.delete('view'); setParams(n, { replace: true }); setOn(Object.fromEntries(layers.map(l => [l.key, l.on]))) }}
    onSearchPick={(f, p) => { if (f) select(f); if (p) { setFound(p); select(null); mapRef.current?.flyTo(p.lat, p.lng, 15) }; setSheet(false) }}
    loading={loading} onRefresh={() => { refresh(); reloadApps() }} count={count} />

  return (
    <div className="map-page">
      <MapView ref={mapRef} className="map-full" layers={shown} selected={selId} onSelect={f => { select(f); setFound(null) }} style={style} onStyle={setStyle}
        cluster={settings?.cluster ?? true} thumbs={settings?.photo_thumbs ?? true} found={found}
        picking={mode === 'pick'} onPick={(lat, lng) => { setMode(null); setNewSpot({ lat, lng }) }}
        drawing={mode === 'draw' ? pts : null} onDraw={setPts}
        start={settings?.home_lat != null && settings.home_lng != null ? { lat: settings.home_lat, lng: settings.home_lng, zoom: settings.home_zoom || 12 } : null} />

      {!mobile && <aside className="map-panel" aria-label="Layers">{panel}</aside>}
      {mobile && <div className="map-top">
        <button type="button" className="btn map-chip" onClick={() => setSheet(true)}><Icon name="layers" size={15} />Layers<span className="muted">· {periodText(period, from, to)}</span>{loading && <Spinner size={11} />}</button>
      </div>}
      {sheet && <Modal title="Layers" onClose={() => setSheet(false)} className="layer-sheet">{panel}</Modal>}

      <div className="map-tools" role="toolbar" aria-label="Map tools">
        <button type="button" className="tool" title="Where am I" aria-label="Where am I" onClick={locate}><Icon name="crosshair" size={17} /></button>
        <button type="button" className={`tool ${mode === 'pick' ? 'on' : ''}`} title="Add a spot (S)" aria-label="Add a spot" onClick={() => { setMode(mode === 'pick' ? null : 'pick'); select(null) }}><Icon name="pin" size={17} /></button>
        <button type="button" className={`tool ${mode === 'draw' ? 'on' : ''}`} title="Draw a line (L)" aria-label="Draw a line" onClick={() => { setMode(mode === 'draw' ? null : 'draw'); setPts([]); select(null) }}><Icon name="pen" size={17} /></button>
        <button type="button" className="tool" title="Bring in a GPX, KML or GeoJSON file" aria-label="Bring in a file" onClick={() => setImporting(true)}><Icon name="upload" size={17} /></button>
        <button type="button" className="tool" title="Save this view" aria-label="Save this view" onClick={() => setSaveView(true)}><Icon name="bookmark" size={17} /></button>
        {settings?.ai_help && <button type="button" className="tool" title="A recap of this time (AI)" aria-label="A recap of this time" onClick={() => setRecap(true)} disabled={!count}><Icon name="sparkles" size={17} /></button>}
      </div>

      {mode === 'pick' && <div className="map-hint"><Icon name="pin" size={15} />Tap the map where the spot is<button type="button" className="btn sm" onClick={() => setMode(null)}>Cancel</button></div>}
      {mode === 'draw' && <div className="map-hint">
        <Icon name="pen" size={15} />{pts.length ? `${pts.length} point${pts.length === 1 ? '' : 's'}` : 'Tap the map to draw'}
        <button type="button" className="btn sm" onClick={() => setPts(p => p.slice(0, -1))} disabled={!pts.length}>Undo</button>
        <button type="button" className="btn sm primary" onClick={() => setSaveLine(true)} disabled={pts.length < 2}>Done</button>
        <button type="button" className="btn sm ghost" onClick={() => { setMode(null); setPts([]) }}>Cancel</button>
      </div>}

      {(selected || found) && !mode && <FeatureCard f={selected} found={found} layer={layers.find(l => l.key === selected?.layer)} onClose={() => { select(null); setFound(null) }}
        onEdit={openOwn} onPlaces={placesOk ? toPlaces : undefined} onAddFound={p => { setNewSpot({ lat: p.lat, lng: p.lng, name: p.name, address: p.detail }); setFound(null) }}
        onDay={d => navigate(`/timeline?period=custom&from=${d}&to=${d}`)} />}

      {newSpot && <SpotForm at={newSpot} onClose={() => setNewSpot(null)} onSaved={s => { forgetLayers('spots|'); if (!on.spots) toggle('spots', true); setTimeout(() => select({ id: `spots:${s.id}` } as Feature), 300) }} />}
      {editSpot && <SpotForm spot={editSpot} onClose={() => setEditSpot(null)} onSaved={s => { forgetLayers('spots|'); if (!s.id) select(null) }} />}
      {editLine && <LineForm line={editLine} onClose={() => setEditLine(null)} onSaved={l => { forgetLayers('lines|'); if (!l.id) select(null) }} />}
      {saveLine && <LineForm points={pts} onClose={() => setSaveLine(false)} onSaved={l => { forgetLayers('lines|'); setMode(null); setPts([]); if (!on.lines) toggle('lines', true); setTimeout(() => select({ id: `lines:${l.id}` } as Feature), 300) }} />}
      {importing && <ImportModal onClose={() => setImporting(false)} onDone={() => { forgetLayers('spots|'); forgetLayers('lines|'); fitNext.current = true; announceChange() }} />}
      {saveView && <ViewForm current={{ layers: Object.keys(on).filter(k => on[k]), period, date_from: days[0], date_to: days[1], ...mapRef.current!.where() }} view={view}
        onClose={() => setSaveView(false)} onSaved={v => { const n = new URLSearchParams(params); n.set('view', String(v.id)); setParams(n, { replace: true }) }} />}
      {recap && <RecapModal period={period} from={days[0]} to={days[1]} layers={Object.keys(on).filter(k => on[k])} onClose={() => setRecap(false)} />}
    </div>
  )
}

const inDays = (f: Feature, [a, b]: [string, string]) => {
  if (!a) return true
  const end = f.end || f.date!
  return f.date! <= b && end >= a
}

// ---- the panel: search, time, layers ----

function LayerPanel({ layers, on, data, onToggle, period, from, to, onPeriod, view, onLeaveView, onSearchPick, loading, onRefresh, count }: {
  layers: LayerInfo[]; on: Record<string, boolean>; data: ReturnType<typeof useLayerData>['data']; onToggle: (k: string, v: boolean) => void
  period: Period; from: string; to: string; onPeriod: (p: Period, f?: string, t?: string) => void
  view: { id: number; name: string } | null; onLeaveView: () => void
  onSearchPick: (f: Feature | null, p: FoundPlace | null) => void; loading: boolean; onRefresh: () => void; count: number
}) {
  const groups = useMemo(() => {
    const out: { group: string; items: LayerInfo[] }[] = []
    for (const l of layers) {
      let g = out.find(x => x.group === l.group)
      if (!g) { g = { group: l.group, items: [] }; out.push(g) }
      g.items.push(l)
    }
    return out
  }, [layers])
  const [cf, setCf] = useState(from || periodDays('7d')[0])
  const [ct, setCt] = useState(to || periodDays('7d')[1])
  return (
    <div className="lp">
      <MapSearch onPick={onSearchPick} />
      {view && <div className="lp-view"><Icon name="bookmark" size={14} /><span className="grow ellipsis">{view.name}</span><button type="button" className="link-btn small" onClick={onLeaveView}>Leave view</button></div>}
      <div className="lp-time">
        <Select ariaLabel="Time" value={period} onChange={v => v === 'custom' ? onPeriod('custom', cf, ct) : onPeriod(v as Period)} options={PERIODS.map(p => ({ value: p.value, label: p.label }))} />
        {period === 'custom' && <div className="row tight">
          <input type="date" aria-label="First day" value={cf} onChange={e => { setCf(e.target.value); if (e.target.value) onPeriod('custom', e.target.value, ct < e.target.value ? e.target.value : ct) }} />
          <span className="muted">–</span>
          <input type="date" aria-label="Last day" value={ct} min={cf} onChange={e => { setCt(e.target.value); if (e.target.value) onPeriod('custom', cf, e.target.value) }} />
        </div>}
        <div className="lp-sum muted small">
          <span className="grow">{loading ? 'Reading your apps…' : `${count.toLocaleString()} on the map`}</span>
          <button type="button" className="btn ghost icon-only sm" onClick={onRefresh} title="Read the apps again" aria-label="Read the apps again" disabled={loading}><Icon name="refresh" size={14} /></button>
        </div>
      </div>
      <div className="lp-groups">
        {groups.map(g => (
          <section key={g.group || 'own'} className="lp-group">
            <h4 className="lp-h">{g.group ? <Icon name={APP_INFO[g.group as keyof typeof APP_INFO]?.icon || 'layers'} size={13} /> : <Icon name="user" size={13} />}{GROUP_NAME[g.group] || g.group}</h4>
            {g.items.map(l => <LayerRow key={l.key} l={l} on={!!on[l.key]} d={data[l.key]} onToggle={v => onToggle(l.key, v)} />)}
          </section>
        ))}
      </div>
      <p className="lp-foot muted tiny">Switch apps on or off for Map in <Link to="/settings/apps">Settings → Connected apps</Link>.</p>
    </div>
  )
}

function LayerRow({ l, on, d, onToggle }: { l: LayerInfo; on: boolean; d?: { features: Feature[]; loading: boolean; error: string; truncated: boolean }; onToggle: (v: boolean) => void }) {
  const off = !l.works
  const why = off && l.app ? `${STATE_WORDS[l.app.state] || l.app.state}${l.app.fix ? ' — ' + l.app.fix : ''}` : ''
  const n = d?.features.length || 0
  return (
    <div className={`lp-row ${off ? 'is-off' : ''}`} title={off ? why : l.desc}>
      <span className="lp-dot" style={{ background: l.color }} aria-hidden="true"><Icon name={l.icon} size={11} strokeWidth={2.4} /></span>
      <div className="grow min0">
        <div className="lp-name ellipsis">{l.name}</div>
        <div className="lp-sub tiny ellipsis">
          {off ? <span className="warn-text">{l.app ? STATE_WORDS[l.app.state] || 'not connected' : 'not connected'}</span>
            : !on ? <span className="muted">{l.dated ? 'off' : 'off · any time'}</span>
              : d?.error ? <span className="warn-text" title={d.error}>could not read it</span>
                : <span className="muted">{d?.loading && !n ? '…' : `${n.toLocaleString()}${d?.truncated ? '+' : ''}`}{!l.dated && ' · any time'}</span>}
        </div>
      </div>
      <span className="lp-busy">{on && d?.loading ? <Spinner size={11} /> : null}</span>
      <Switch size="sm" checked={on && !off} disabled={off} onChange={onToggle} label={l.name} />
    </div>
  )
}

function MapSearch({ onPick }: { onPick: (f: Feature | null, p: FoundPlace | null) => void }) {
  const [q, setQ] = useState('')
  const dq = useDebounce(q, 350)
  const [res, setRes] = useState<{ results: Feature[]; found: FoundPlace[] } | null>(null)
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    if (dq.trim().length < 2) { setRes(null); return }
    let live = true
    setBusy(true)
    api.get<{ results: Feature[]; found: FoundPlace[] }>(`${V1}/search?q=${encodeURIComponent(dq.trim())}`).then(r => { if (live) setRes(r) }).catch(() => {}).finally(() => { if (live) setBusy(false) })
    return () => { live = false }
  }, [dq])
  const pick = (f: Feature | null, p: FoundPlace | null) => { onPick(f, p); setQ(''); setRes(null) }
  return (
    <div className="lp-search">
      <div className="search-box">
        <Icon name="search" size={15} />
        <input value={q} onChange={e => setQ(e.target.value)} placeholder="Find a place or a spot" aria-label="Find a place or a spot" onKeyDown={e => { if (e.key === 'Escape') { setQ(''); setRes(null) } }} />
        {busy ? <Spinner size={12} /> : q && <button type="button" className="btn ghost icon-only sm" aria-label="Clear" onClick={() => { setQ(''); setRes(null) }}><Icon name="x" size={13} /></button>}
      </div>
      {res && <div className="lp-results">
        {!res.results.length && !res.found.length && <div className="muted small pad-line">Nothing found</div>}
        {res.results.slice(0, 12).map(f => (
          <button key={f.id} type="button" className="lp-res" onClick={() => pick(f, null)}>
            <Icon name={featureIcon(f)} size={14} /><span className="grow min0"><span className="ellipsis block-line">{f.title}</span><span className="muted tiny ellipsis block-line">{[f.sub, featureWhen(f)].filter(Boolean).join(' · ')}</span></span>
          </button>
        ))}
        {res.found.length > 0 && <div className="lp-res-h tiny muted">On OpenStreetMap</div>}
        {res.found.slice(0, 6).map((p, i) => (
          <button key={i} type="button" className="lp-res" onClick={() => pick(null, p)}>
            <Icon name="globe" size={14} /><span className="grow min0"><span className="ellipsis block-line">{p.name}</span><span className="muted tiny ellipsis block-line">{p.detail}</span></span>
          </button>
        ))}
      </div>}
    </div>
  )
}

// ---- the card of what is selected ----

function FeatureCard({ f, found, layer, onClose, onEdit, onPlaces, onAddFound, onDay }: {
  f: Feature | null; found: FoundPlace | null; layer?: LayerInfo; onClose: () => void
  onEdit: (f: Feature) => void; onPlaces?: (f: Feature) => void; onAddFound: (p: FoundPlace) => void; onDay: (d: string) => void
}) {
  if (!f && found) {
    return (
      <div className="map-card" role="dialog" aria-label={found.name}>
        <div className="row tight"><span className="mc-ico" style={{ background: '#475569' }}><Icon name="globe" size={14} /></span><b className="grow ellipsis">{found.name}</b>
          <button type="button" className="btn ghost icon-only sm" aria-label="Close" onClick={onClose}><Icon name="x" size={15} /></button></div>
        <div className="muted small">{found.detail}</div>
        <div className="row tight"><span className="spacer" /><button type="button" className="btn primary sm" onClick={() => onAddFound(found)}><Icon name="pin" size={14} />Add as a spot</button></div>
      </div>
    )
  }
  if (!f) return null
  const own = f.layer === 'spots' || f.layer === 'lines'
  const app = layer?.group ? APP_INFO[layer.group as keyof typeof APP_INFO]?.name : ''
  const when = featureWhen(f)
  const big = f.thumb ? f.thumb + (f.thumb.includes('?') ? '&' : '?') + 'size=preview' : ''
  return (
    <div className="map-card" role="dialog" aria-label={f.title}>
      {big && <a href={f.url || big} target="_blank" rel="noopener" className="mc-photo"><img src={big} alt={f.title} /></a>}
      <div className="row tight">
        <span className="mc-ico" style={{ background: f.color || layer?.color }}><Icon name={featureIcon(f)} size={14} strokeWidth={2.2} /></span>
        <b className="grow ellipsis mc-title">{f.title}</b>
        <button type="button" className="btn ghost icon-only sm" aria-label="Close" onClick={onClose}><Icon name="x" size={15} /></button>
      </div>
      {(f.sub || when) && <div className="muted small">{[f.sub, when].filter(Boolean).join(' · ')}</div>}
      {!!f.facts?.length && <div className="mc-facts">{f.facts.map((x, i) => <span key={i}>{x}</span>)}</div>}
      <div className="row tight wrap">
        <span className="muted tiny grow">{layer?.name}{app ? ` · ${app}` : ''}</span>
        {f.date && <button type="button" className="btn sm ghost" onClick={() => onDay(f.date!)} title="Everything on this day"><Icon name="calendar" size={14} />The day</button>}
        {own && f.layer === 'spots' && onPlaces && <button type="button" className="btn sm" onClick={() => onPlaces(f)} title="Save it in Pocket Places"><Icon name="star" size={14} />To Places</button>}
        {own && <button type="button" className="btn sm" onClick={() => onEdit(f)}><Icon name="edit" size={14} />Edit</button>}
        {!own && f.url && !internal(f.url) && <a className="btn sm primary" href={f.url} target="_blank" rel="noopener">Open{app ? ` in ${app.replace('Pocket ', '')}` : ''}<Icon name="external" size={13} /></a>}
      </div>
    </div>
  )
}
