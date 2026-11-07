// Your own spots and lines, by list: find, edit, show on the map, download.
import { useMemo, useState } from 'react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { api, V1 } from '../lib/api'
import { useApp } from '../lib/app-context'
import { useData, useOnChange } from '../lib/data'
import { SPOT, fmtDist } from '../lib/map'
import { fmtDate } from '../lib/format'
import type { Line, Spot } from '../lib/types'
import { ImportModal, LineForm, SpotForm } from '../components/Forms'
import { Icon } from '../components/icons'
import { Empty, Loading, PageHeader, download, useAsync, useDebounce } from '../components/ui'

export default function Spots() {
  const { settings } = useApp()
  const { summary } = useData()
  const [params, setParams] = useSearchParams()
  const navigate = useNavigate()
  const list = params.get('list') || ''
  const [q, setQ] = useState('')
  const dq = useDebounce(q, 250)
  const qs = `?list=${encodeURIComponent(list)}&q=${encodeURIComponent(dq)}`
  const spots = useAsync(() => api.get<Spot[]>(`${V1}/spots${qs}`), [qs])
  const lines = useAsync(() => api.get<Line[]>(`${V1}/lines${qs}`), [qs])
  useOnChange(() => { spots.reload(); lines.reload() })
  const [edit, setEdit] = useState<Spot | null>(null)
  const [editL, setEditL] = useState<Line | null>(null)
  const [importing, setImporting] = useState(false)
  const groups = useMemo(() => {
    const m = new Map<string, { spots: Spot[]; lines: Line[] }>()
    const g = (k: string) => { if (!m.has(k)) m.set(k, { spots: [], lines: [] }); return m.get(k)! }
    for (const s of spots.data || []) g(s.list).spots.push(s)
    for (const l of lines.data || []) g(l.list).lines.push(l)
    return [...m.entries()].sort((a, b) => a[0] === '' ? 1 : b[0] === '' ? -1 : a[0].localeCompare(b[0]))
  }, [spots.data, lines.data])
  const lists = summary?.lists || []
  const setList = (v: string) => { const n = new URLSearchParams(params); if (v) n.set('list', v); else n.delete('list'); setParams(n, { replace: true }) }
  const dl = (kind: 'gpx' | 'geojson') => download(`${V1}/export.${kind}${list ? `?list=${encodeURIComponent(list)}` : ''}`)
  return (
    <div className="page stack loose">
      <PageHeader title={list || 'Your spots'} sub={`${summary?.spots ?? 0} spots and ${summary?.lines ?? 0} lines of your own${list ? ` · this list: ${(spots.data?.length ?? 0)} spots, ${(lines.data?.length ?? 0)} lines` : ''}`}
        actions={<>
          <button type="button" className="btn" onClick={() => setImporting(true)}><Icon name="upload" size={15} />From a file</button>
          <button type="button" className="btn primary" onClick={() => navigate('/?add=spot')}><Icon name="pin" size={15} />Add a spot</button>
        </>} />
      <div className="row wrap">
        <div className="search-box grow"><Icon name="search" size={15} /><input value={q} onChange={e => setQ(e.target.value)} placeholder="Find a spot or a line" aria-label="Find" /></div>
        <span className="row tight">
          <button type="button" className="btn sm" onClick={() => dl('gpx')} title="For OsmAnd, Organic Maps, Komoot, Garmin"><Icon name="download" size={14} />GPX</button>
          <button type="button" className="btn sm" onClick={() => dl('geojson')} title="For geojson.io, QGIS, uMap"><Icon name="download" size={14} />GeoJSON</button>
        </span>
      </div>
      {lists.length > 0 && <div className="chips" role="group" aria-label="Lists">
        <button type="button" className={`chip ${!list ? 'on' : ''}`} onClick={() => setList('')}>Everything</button>
        {lists.map(l => <button key={l.name} type="button" className={`chip ${list === l.name ? 'on' : ''}`} onClick={() => setList(l.name)}>{l.name}<span className="muted tiny">{l.spots + l.lines}</span></button>)}
      </div>}
      {(spots.loading && !spots.data) ? <Loading /> : !groups.length ? <Empty title={dq ? 'Nothing found' : 'No spots yet'} icon="pin">
        {dq ? 'Try another word.' : <>Tap <b>Add a spot</b>, or on the map use the pin button and tap where it is. Bring in places from Google My Maps (KML) or a GPX file with <b>From a file</b>.</>}
      </Empty> : groups.map(([name, g]) => (
        <section key={name || '-'} className="card flush">
          <div className="tl-head"><b>{name || 'Not in a list'}</b><span className="muted small">{g.spots.length + g.lines.length}</span></div>
          <ul className="list">
            {g.spots.map(s => (
              <li key={'s' + s.id} className="list-row">
                <span className="tl-ico" style={{ background: '#1f7a8c' }}><Icon name={SPOT[s.kind]?.icon || 'pin'} size={13} strokeWidth={2.2} /></span>
                <button type="button" className="grow min0 row-btn" onClick={() => navigate(`/?period=all&f=spots:${s.id}`)}>
                  <span className="ellipsis block-line">{s.name}</span>
                  <span className="muted tiny ellipsis block-line">{[s.address, s.date && fmtDate(s.date), s.note].filter(Boolean).join(' · ')}</span>
                </button>
                {s.source && <span className="pill tiny" title="Added by another app">{s.source}</span>}
                <button type="button" className="btn ghost icon-only sm" aria-label={`Edit ${s.name}`} onClick={() => setEdit(s)}><Icon name="edit" size={14} /></button>
              </li>
            ))}
            {g.lines.map(l => (
              <li key={'l' + l.id} className="list-row">
                <span className="tl-ico" style={{ background: l.color || '#7c3aed' }}><Icon name="pen" size={13} strokeWidth={2.2} /></span>
                <button type="button" className="grow min0 row-btn" onClick={() => navigate(`/?period=all&f=lines:${l.id}`)}>
                  <span className="ellipsis block-line">{l.name}</span>
                  <span className="muted tiny ellipsis block-line">{[fmtDist(l.distance_m, settings?.units), l.date && fmtDate(l.date), l.note].filter(Boolean).join(' · ')}</span>
                </button>
                <button type="button" className="btn ghost icon-only sm" aria-label={`Edit ${l.name}`} onClick={() => setEditL(l)}><Icon name="edit" size={14} /></button>
              </li>
            ))}
          </ul>
        </section>
      ))}
      {edit && <SpotForm spot={edit} onClose={() => setEdit(null)} />}
      {editL && <LineForm line={editL} onClose={() => setEditL(null)} />}
      {importing && <ImportModal onClose={() => setImporting(false)} onDone={r => { if (r.list) setList(r.list) }} />}
    </div>
  )
}
