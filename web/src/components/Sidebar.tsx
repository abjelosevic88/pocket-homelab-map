// Left column: add a spot (and the other ways to add), the sections, then
// your saved views and lists.
import { useState } from 'react'
import { Link, NavLink, useLocation, useNavigate } from 'react-router-dom'
import { useApp } from '../lib/app-context'
import { useData } from '../lib/data'
import { Icon } from './icons'
import { createItems, type CreateKind } from './Layout'
import { type Anchor, Menu, rectOf } from './ui'

export function Sidebar({ onCreate, onNavigate }: { onCreate: (k: CreateKind) => void; onNavigate: () => void }) {
  const { status, settings } = useApp()
  const { summary } = useData()
  const navigate = useNavigate()
  const loc = useLocation()
  const [menu, setMenu] = useState<Anchor | null>(null)
  const title = settings?.title || status?.title || 'Pocket Map'
  const path = loc.pathname
  const q = new URLSearchParams(loc.search)
  const nav: { to: string; label: string; icon: string; active: boolean; count?: number }[] = [
    { to: '/', label: 'Map', icon: 'map', active: path === '/' && !q.get('view') },
    { to: '/timeline', label: 'Timeline', icon: 'calendar', active: path.startsWith('/timeline') },
    { to: '/spots', label: 'Your spots', icon: 'pin', active: path.startsWith('/spots') && !q.get('list'), count: (summary?.spots || 0) + (summary?.lines || 0) || undefined },
  ]
  const views = summary?.views || []
  const lists = summary?.lists || []
  return (
    <aside className="sidebar" aria-label="Pocket Map">
      <div className="sb-brand">
        <img src="/favicon.svg" alt="" className="sb-logo" />
        <span className="sb-title">{title !== 'Pocket Map' ? title : <>Pocket <b>Map</b></>}</span>
        {status?.version && <span className="sb-version" title={`Version ${status.version}`}>{/^v?\d+\.\d+/.test(status.version) ? 'v' + status.version.replace(/^v/, '').replace(/[-+].*$/, '') : status.version}</span>}
      </div>
      <div className="create-split">
        <button type="button" className="btn primary create-btn" onClick={() => onCreate('spot')} title="Add a spot (N)">
          <Icon name="plus" size={15} strokeWidth={2.2} />Add a spot
        </button>
        <button type="button" className="btn primary create-more" aria-label="More ways to add" aria-haspopup="menu" aria-expanded={!!menu} onClick={e => setMenu(menu ? null : rectOf(e.currentTarget))}>
          <Icon name="chevron-down" size={15} />
        </button>
      </div>
      {menu && <Menu anchor={menu} items={createItems(onCreate)} onClose={() => setMenu(null)} width={280} />}

      <nav className="sb-nav" aria-label="Sections">
        {nav.map(n => (
          <NavLink key={n.to} to={n.to} onClick={onNavigate} className={() => `sb-nav-item ${n.active ? 'active' : ''}`}>
            <Icon name={n.icon} size={16} />{n.label}
            {!!n.count && <span className="sb-count">{n.count}</span>}
          </NavLink>
        ))}
      </nav>

      <section className="sb-sec">
        <h4 className="sb-h">Saved views</h4>
        {views.map(v => (
          <button key={v.id} type="button" className={`sb-row sb-list ${q.get('view') === String(v.id) ? 'active' : ''}`} onClick={() => { onNavigate(); navigate(`/?view=${v.id}`) }}>
            <span className="sb-place-ico" aria-hidden="true"><Icon name="bookmark" size={14} /></span>
            <span className="grow ellipsis">{v.name}</span>
          </button>
        ))}
        {!views.length && <p className="sb-empty muted tiny">Set up the map the way you like and press <Icon name="bookmark" size={11} className="inline-ico" /> to keep it here.</p>}
      </section>

      {lists.length > 0 && <section className="sb-sec">
        <h4 className="sb-h">Lists</h4>
        {lists.map(l => (
          <button key={l.name} type="button" className={`sb-row sb-list ${path.startsWith('/spots') && q.get('list') === l.name ? 'active' : ''}`} onClick={() => { onNavigate(); navigate(`/spots?list=${encodeURIComponent(l.name)}`) }}>
            <span className="sb-place-ico" aria-hidden="true"><Icon name="list" size={14} /></span>
            <span className="grow ellipsis">{l.name}</span>
            <span className="muted small">{l.spots + l.lines}</span>
          </button>
        ))}
      </section>}

      <div className="sb-foot">
        <Link to="/settings" className="sb-foot-link" onClick={onNavigate}><Icon name="settings" size={15} />Settings</Link>
        <button type="button" className="sb-foot-link" onClick={() => { onNavigate(); window.dispatchEvent(new CustomEvent('pmap:shortcuts')) }}><Icon name="keyboard" size={15} />Shortcuts</button>
      </div>
    </aside>
  )
}
