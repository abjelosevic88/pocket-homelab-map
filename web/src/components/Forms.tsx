// The dialogs: a spot, a line, a file to bring in, a saved view, the AI's recap.
import { useEffect, useMemo, useState } from 'react'
import { api, uploadForm, V1 } from '../lib/api'
import { useApp } from '../lib/app-context'
import { announceChange, useData } from '../lib/data'
import { LINE_COLORS, PERIODS, SPOT, SPOT_KINDS, fmtDist, periodText } from '../lib/map'
import type { Line, Period, Spot, SpotKind, View } from '../lib/types'
import { Icon } from './icons'
import { Select } from './Select'
import { Confirm, Field, Modal, Spinner, errMsg, useToast } from './ui'

/** The list picker: an existing list, a new one, or none. */
function ListPick({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const { summary } = useData()
  const names = useMemo(() => {
    const n = (summary?.lists || []).map(l => l.name)
    if (value && !n.includes(value)) n.push(value)
    return n
  }, [summary, value])
  return <Select ariaLabel="List" value={value} onChange={onChange} placeholder="No list" clearLabel="No list"
    options={names.map(n => ({ value: n, label: n }))} onCreate={v => { const t = v.trim(); onChange(t); return t }} createLabel="New list" />
}

export function SpotForm({ spot, at, onClose, onSaved }: { spot?: Spot | null; at?: { lat: number; lng: number; name?: string; address?: string } | null; onClose: () => void; onSaved?: (s: Spot) => void }) {
  const { toast } = useToast()
  const { settings } = useApp()
  const [f, setF] = useState({
    name: spot?.name || at?.name || '', note: spot?.note || '', kind: (spot?.kind || 'pin') as SpotKind, list: spot?.list || '',
    lat: String(spot?.lat ?? at?.lat ?? ''), lng: String(spot?.lng ?? at?.lng ?? ''), address: spot?.address || at?.address || '', date: spot?.date || '', link_url: spot?.link_url || '',
  })
  const [busy, setBusy] = useState(false)
  const [naming, setNaming] = useState(false)
  const [del, setDel] = useState(false)
  // a new spot from the map: ask OpenStreetMap what is there (when allowed)
  useEffect(() => {
    if (spot || !at || at.name || !settings?.online || settings.demo) return
    let live = true
    setNaming(true)
    api.get<{ name: string; address: string }>(`${V1}/lookup/reverse?lat=${at.lat}&lng=${at.lng}`).then(r => {
      if (!live) return
      setF(x => ({ ...x, name: x.name || r.name || '', address: x.address || r.address || '' }))
    }).catch(() => {}).finally(() => { if (live) setNaming(false) })
    return () => { live = false }
  }, []) // eslint-disable-line react-hooks/exhaustive-deps
  const save = async () => {
    const lat = Number(f.lat), lng = Number(f.lng)
    if (!isFinite(lat) || !isFinite(lng) || f.lat === '' || f.lng === '') { toast('Where is it? Give a latitude and a longitude.', 'err'); return }
    setBusy(true)
    try {
      const body = { ...f, lat, lng }
      const s = spot ? await api.put<Spot>(`${V1}/spots/${spot.id}`, body) : await api.post<Spot>(`${V1}/spots`, body)
      announceChange(); toast(spot ? 'Saved' : 'Spot added'); onSaved?.(s); onClose()
    } catch (e) { toast(errMsg(e), 'err') } finally { setBusy(false) }
  }
  const remove = async () => {
    if (!spot) return
    try { await api.del(`${V1}/spots/${spot.id}`); announceChange(); toast('Spot removed'); onSaved?.({ ...spot, id: 0 }); onClose() } catch (e) { toast(errMsg(e), 'err') }
  }
  return (
    <Modal title={spot ? 'Edit spot' : 'Add a spot'} onClose={onClose} footer={<>
      {spot && <button type="button" className="btn ghost danger-text" onClick={() => setDel(true)}><Icon name="trash" size={15} />Remove</button>}
      <span className="spacer" />
      <button type="button" className="btn" onClick={onClose}>Cancel</button>
      <button type="button" className="btn primary" onClick={save} disabled={busy}>{spot ? 'Save' : 'Add spot'}</button>
    </>}>
      <div className="stack">
        <Field label={<>Name {naming && <Spinner size={11} />}</>}><input autoFocus value={f.name} onChange={e => setF({ ...f, name: e.target.value })} placeholder={naming ? 'Looking up what is here…' : 'Bench with the best sunset'} /></Field>
        <Field label="What it is" group>
          <div className="kind-grid" role="radiogroup" aria-label="What it is">
            {SPOT_KINDS.map(k => (
              <button key={k} type="button" role="radio" aria-checked={f.kind === k} className={`kind-btn ${f.kind === k ? 'on' : ''}`} onClick={() => setF({ ...f, kind: k })} title={SPOT[k].label}>
                <Icon name={SPOT[k].icon} size={16} /><span>{SPOT[k].label}</span>
              </button>
            ))}
          </div>
        </Field>
        <div className="two-col tight">
          <Field label="List" help="“Want to go”, “Summer 2026”… Lists can be shown or downloaded on their own."><ListPick value={f.list} onChange={v => setF({ ...f, list: v })} /></Field>
          <Field label="The day you were there" help="Optional; puts it on the timeline."><input type="date" value={f.date} onChange={e => setF({ ...f, date: e.target.value })} /></Field>
        </div>
        <Field label="Note"><textarea rows={3} value={f.note} onChange={e => setF({ ...f, note: e.target.value })} /></Field>
        <Field label="Address"><input value={f.address} onChange={e => setF({ ...f, address: e.target.value })} /></Field>
        <div className="two-col tight">
          <Field label="Latitude"><input inputMode="decimal" value={f.lat} onChange={e => setF({ ...f, lat: e.target.value })} /></Field>
          <Field label="Longitude"><input inputMode="decimal" value={f.lng} onChange={e => setF({ ...f, lng: e.target.value })} /></Field>
        </div>
        <Field label="Link" help="A website, a menu, a booking."><input value={f.link_url} onChange={e => setF({ ...f, link_url: e.target.value })} placeholder="https://" /></Field>
      </div>
      {del && <Confirm title="Remove this spot?" message={`“${spot?.name}” goes from your map.`} confirmLabel="Remove" onConfirm={remove} onCancel={() => setDel(false)} />}
    </Modal>
  )
}

export function LineForm({ line, points, onClose, onSaved }: { line?: Line | null; points?: [number, number][] | null; onClose: () => void; onSaved?: (l: Line) => void }) {
  const { toast } = useToast()
  const { settings } = useApp()
  const [f, setF] = useState({ name: line?.name || '', note: line?.note || '', color: line?.color || LINE_COLORS[0], list: line?.list || '', date: line?.date || '' })
  const [busy, setBusy] = useState(false)
  const [del, setDel] = useState(false)
  const pts = points || line?.line || []
  const dist = useMemo(() => {
    let d = 0
    for (let i = 1; i < pts.length; i++) d += haversine(pts[i - 1], pts[i])
    return d
  }, [pts])
  const save = async () => {
    setBusy(true)
    try {
      const body = { ...f, name: f.name || 'A line', ...(points ? { line: points } : {}) }
      const l = line ? await api.put<Line>(`${V1}/lines/${line.id}`, body) : await api.post<Line>(`${V1}/lines`, body)
      announceChange(); toast(line ? 'Saved' : 'Line added'); onSaved?.(l); onClose()
    } catch (e) { toast(errMsg(e), 'err') } finally { setBusy(false) }
  }
  const remove = async () => {
    if (!line) return
    try { await api.del(`${V1}/lines/${line.id}`); announceChange(); toast('Line removed'); onSaved?.({ ...line, id: 0 }); onClose() } catch (e) { toast(errMsg(e), 'err') }
  }
  return (
    <Modal title={line ? 'Edit line' : 'Save the line'} onClose={onClose} footer={<>
      {line && <button type="button" className="btn ghost danger-text" onClick={() => setDel(true)}><Icon name="trash" size={15} />Remove</button>}
      <span className="spacer" />
      <button type="button" className="btn" onClick={onClose}>Cancel</button>
      <button type="button" className="btn primary" onClick={save} disabled={busy}>{line ? 'Save' : 'Save line'}</button>
    </>}>
      <div className="stack">
        <p className="muted small m0">{pts.length} points · {fmtDist(dist, settings?.units)}</p>
        <Field label="Name"><input autoFocus value={f.name} onChange={e => setF({ ...f, name: e.target.value })} placeholder="Old town walk for visitors" /></Field>
        <Field label="Colour" group>
          <div className="row tight" role="radiogroup" aria-label="Colour">
            {LINE_COLORS.map(c => <button key={c} type="button" role="radio" aria-checked={f.color === c} aria-label={c} className={`color-dot ${f.color === c ? 'on' : ''}`} style={{ background: c }} onClick={() => setF({ ...f, color: c })} />)}
          </div>
        </Field>
        <div className="two-col tight">
          <Field label="List"><ListPick value={f.list} onChange={v => setF({ ...f, list: v })} /></Field>
          <Field label="Day" help="Optional; puts it on the timeline."><input type="date" value={f.date} onChange={e => setF({ ...f, date: e.target.value })} /></Field>
        </div>
        <Field label="Note"><textarea rows={3} value={f.note} onChange={e => setF({ ...f, note: e.target.value })} /></Field>
      </div>
      {del && <Confirm title="Remove this line?" message={`“${line?.name}” goes from your map.`} confirmLabel="Remove" onConfirm={remove} onCancel={() => setDel(false)} />}
    </Modal>
  )
}

function haversine(a: [number, number], b: [number, number]): number {
  const r = (d: number) => d * Math.PI / 180
  const dLat = r(b[0] - a[0]), dLng = r(b[1] - a[1])
  const h = Math.sin(dLat / 2) ** 2 + Math.cos(r(a[0])) * Math.cos(r(b[0])) * Math.sin(dLng / 2) ** 2
  return 2 * 6371008.8 * Math.asin(Math.min(1, Math.sqrt(h)))
}

export function ImportModal({ onClose, onDone }: { onClose: () => void; onDone?: (r: { list: string; first_line: number }) => void }) {
  const { toast } = useToast()
  const [file, setFile] = useState<File | null>(null)
  const [list, setList] = useState('')
  const [busy, setBusy] = useState(false)
  const go = async () => {
    if (!file) return
    setBusy(true)
    try {
      const r = await uploadForm<{ lines: number; spots: number; same: number; list: string; first_line: number }>(`${V1}/import/file`, file, list ? { list } : {})
      announceChange()
      const parts = [r.lines && `${r.lines} line${r.lines === 1 ? '' : 's'}`, r.spots && `${r.spots} spot${r.spots === 1 ? '' : 's'}`].filter(Boolean)
      toast(parts.length ? `Added ${parts.join(' and ')}${r.list ? ` to “${r.list}”` : ''}` : r.same ? 'Already on your map' : 'Nothing to add')
      onDone?.(r); onClose()
    } catch (e) { toast(errMsg(e), 'err') } finally { setBusy(false) }
  }
  return (
    <Modal title="Bring in a map file" onClose={onClose} footer={<><span className="spacer" /><button type="button" className="btn" onClick={onClose}>Cancel</button><button type="button" className="btn primary" onClick={go} disabled={!file || busy}>{busy ? 'Reading…' : 'Bring in'}</button></>}>
      <div className="stack">
        <p className="muted small m0">GPX, KML (Google My Maps, Google Earth), TCX or GeoJSON. Tracks and routes become lines, waypoints and placemarks become spots. The same file twice changes nothing.</p>
        <label className="drop">
          <input type="file" accept=".gpx,.kml,.tcx,.geojson,.json,application/gpx+xml,application/vnd.google-earth.kml+xml" onChange={e => setFile(e.target.files?.[0] || null)} />
          <Icon name="upload" size={20} />
          <span>{file ? file.name : 'Choose a file'}</span>
        </label>
        <Field label="Into the list" help="Empty: a list named after the file."><ListPick value={list} onChange={setList} /></Field>
      </div>
    </Modal>
  )
}

export function ViewForm({ view, current, onClose, onSaved }: { view?: View | null; current?: { layers: string[]; period: Period; date_from: string; date_to: string; lat: number; lng: number; zoom: number } | null; onClose: () => void; onSaved?: (v: View) => void }) {
  const { toast } = useToast()
  const [name, setName] = useState(view?.name || '')
  const [here, setHere] = useState(view ? view.zoom > 0 : true)
  const [busy, setBusy] = useState(false)
  const [del, setDel] = useState(false)
  const base = current || (view ? { layers: view.layers, period: view.period, date_from: view.date_from, date_to: view.date_to, lat: view.lat ?? 0, lng: view.lng ?? 0, zoom: view.zoom } : null)
  const save = async () => {
    if (!base) return
    setBusy(true)
    try {
      const body = { name, layers: base.layers, period: base.period, date_from: base.date_from, date_to: base.date_to, ...(here ? { lat: base.lat, lng: base.lng, zoom: Math.round(base.zoom) } : { lat: null, lng: null, zoom: 0 }) }
      const v = view ? await api.put<View>(`${V1}/views/${view.id}`, body) : await api.post<View>(`${V1}/views`, body)
      announceChange(); toast(view ? 'View saved' : 'View saved — find it in the sidebar'); onSaved?.(v); onClose()
    } catch (e) { toast(errMsg(e), 'err') } finally { setBusy(false) }
  }
  const remove = async () => {
    if (!view) return
    try { await api.del(`${V1}/views/${view.id}`); announceChange(); toast('View removed'); onClose() } catch (e) { toast(errMsg(e), 'err') }
  }
  return (
    <Modal title={view ? 'Saved view' : 'Save this view'} size="sm" onClose={onClose} footer={<>
      {view && <button type="button" className="btn ghost danger-text" onClick={() => setDel(true)}><Icon name="trash" size={15} />Remove</button>}
      <span className="spacer" />
      <button type="button" className="btn" onClick={onClose}>Cancel</button>
      <button type="button" className="btn primary" onClick={save} disabled={busy || !name.trim()}>Save</button>
    </>}>
      <div className="stack">
        <Field label="Name"><input autoFocus value={name} onChange={e => setName(e.target.value)} placeholder="Summer trips" onKeyDown={e => { if (e.key === 'Enter' && name.trim()) save() }} /></Field>
        {base && <p className="muted small m0">{base.layers.length} layer{base.layers.length === 1 ? '' : 's'} · {periodText(base.period, base.date_from, base.date_to)}{current && view ? ' (as the map shows now)' : ''}</p>}
        <label className="check-row"><input type="checkbox" checked={here} onChange={e => setHere(e.target.checked)} /> Open where the map looks now{!here && <span className="muted small"> — otherwise it fits to what is shown</span>}</label>
      </div>
      {del && <Confirm title="Remove this view?" message={`“${view?.name}” goes from the sidebar. Nothing on the map changes.`} confirmLabel="Remove" onConfirm={remove} onCancel={() => setDel(false)} />}
    </Modal>
  )
}

export function RecapModal({ period, from, to, layers, onClose }: { period: Period; from: string; to: string; layers: string[]; onClose: () => void }) {
  const [text, setText] = useState('')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(true)
  const run = () => {
    setBusy(true); setErr('')
    api.post<{ text: string }>(`${V1}/ai`, { want: 'recap', period, from, to, layers }).then(r => setText(r.text)).catch(e => setErr(errMsg(e))).finally(() => setBusy(false))
  }
  useEffect(run, []) // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <Modal title={<span className="row tight"><Icon name="sparkles" size={16} />{periodText(period, from, to)} on your map</span>} onClose={onClose}
      footer={<><span className="muted small grow">Written by AI from what the map shows; check before you share it.</span><button type="button" className="btn" onClick={run} disabled={busy}><Icon name="refresh" size={15} />Again</button></>}>
      {busy ? <div className="ai-wait"><Spinner /> Reading your map…</div> : err ? <div className="callout warn"><Icon name="alert" size={15} /><div>{err}</div></div> : <p className="recap">{text}</p>}
    </Modal>
  )
}

export const PERIOD_OPTIONS = PERIODS.map(p => ({ value: p.value, label: p.label }))
