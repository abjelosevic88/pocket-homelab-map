// The map (Leaflet): every layer that is on, as lines and pins. Pins close
// together become one number (tap to zoom in); photos can show as small
// pictures. Lines are drawn on a canvas so a year of journeys stays quick.
// Tapping selects — the page shows the details, never a popup over the map.
import { forwardRef, useEffect, useImperativeHandle, useRef } from 'react'
import L from 'leaflet'
import 'leaflet/dist/leaflet.css'
import { useApp } from '../lib/app-context'
import { featureIcon } from '../lib/map'
import type { Feature, FoundPlace, MapStyle } from '../lib/types'
import { iconSVG, type IconName } from './icons'

const TILES: Record<MapStyle, { url: string; attr: string; max: number }> = {
  streets: { url: 'https://tile.openstreetmap.org/{z}/{x}/{y}.png', attr: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>', max: 19 },
  topo: { url: 'https://{s}.tile.opentopomap.org/{z}/{x}/{y}.png', attr: 'Map data &copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>, SRTM · style &copy; <a href="https://opentopomap.org">OpenTopoMap</a> (CC-BY-SA)', max: 17 },
  satellite: { url: 'https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}', attr: 'Imagery &copy; Esri, Maxar, Earthstar Geographics', max: 19 },
}
const DARK = {
  url: 'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Dark_Gray_Base/MapServer/tile/{z}/{y}/{x}',
  labels: 'https://server.arcgisonline.com/ArcGIS/rest/services/Canvas/World_Dark_Gray_Reference/MapServer/tile/{z}/{y}/{x}',
  attr: 'Tiles &copy; Esri', max: 16,
}

export interface MapLayerData { key: string; color: string; features: Feature[] }
export interface MapHandle {
  flyTo: (lat: number, lng: number, zoom?: number) => void
  fitTo: (fs: Feature[], padLeft?: number) => void
  where: () => { lat: number; lng: number; zoom: number }
}

const CELL = 52 // px: pins closer than this become one number

const esc = (s: string) => s.replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]!))

function pinIcon(f: Feature, color: string, selected: boolean, thumbs: boolean): L.DivIcon {
  if (thumbs && f.thumb) {
    return L.divIcon({ className: 'pin-wrap', iconSize: [38, 38], iconAnchor: [19, 19],
      html: `<span class="photo-pin ${selected ? 'sel' : ''}" style="--c:${color}"><img src="${esc(f.thumb)}" alt="" loading="lazy" /></span>` })
  }
  return L.divIcon({ className: 'pin-wrap', iconSize: [26, 26], iconAnchor: [13, 13],
    html: `<span class="mpin ${selected ? 'sel' : ''}" style="--c:${f.color || color}">${iconSVG(featureIcon(f) as IconName, 13, 2.3)}</span>` })
}

function clusterIcon(n: number, color: string, thumb?: string): L.DivIcon {
  const size = n < 10 ? 32 : n < 100 ? 38 : 44
  if (thumb) {
    return L.divIcon({ className: 'pin-wrap', iconSize: [42, 42], iconAnchor: [21, 21],
      html: `<span class="photo-pin many" style="--c:${color}"><img src="${esc(thumb)}" alt="" loading="lazy" /><b>${n > 999 ? '999+' : n}</b></span>` })
  }
  return L.divIcon({ className: 'pin-wrap', iconSize: [size, size], iconAnchor: [size / 2, size / 2],
    html: `<span class="mcluster" style="--c:${color};width:${size}px;height:${size}px">${n > 999 ? '999+' : n}</span>` })
}

export const MapView = forwardRef<MapHandle, {
  layers: MapLayerData[]; selected: string | null; onSelect: (f: Feature | null) => void
  style: MapStyle; onStyle: (s: MapStyle) => void; cluster: boolean; thumbs: boolean
  picking?: boolean; onPick?: (lat: number, lng: number) => void
  drawing?: [number, number][] | null; onDraw?: (pts: [number, number][]) => void
  found?: FoundPlace | null; start?: { lat: number; lng: number; zoom: number } | null
  className?: string
}>(function MapView({ layers, selected, onSelect, style, onStyle, cluster, thumbs, picking, onPick, drawing, onDraw, found, start, className = '' }, handle) {
  const ref = useRef<HTMLDivElement>(null)
  const map = useRef<L.Map | null>(null)
  const canvas = useRef<L.Canvas | null>(null)
  const g = useRef<Record<string, L.LayerGroup>>({})
  const tiles = useRef<L.Layer[]>([])
  const cb = useRef({ onSelect, onPick, onDraw, drawing, picking })
  cb.current = { onSelect, onPick, onDraw, drawing, picking }
  const data = useRef({ layers, selected, cluster, thumbs })
  data.current = { layers, selected, cluster, thumbs }
  const { theme } = useApp()

  // ---- create once ----
  useEffect(() => {
    if (!ref.current || map.current) return
    const m = L.map(ref.current, { zoomControl: false, attributionControl: true, worldCopyJump: true, minZoom: 2 })
    L.control.zoom({ position: 'bottomright' }).addTo(m)
    m.attributionControl.setPrefix(false)
    L.control.scale({ position: 'bottomleft' }).addTo(m)
    if (start) m.setView([start.lat, start.lng], start.zoom || 12)
    else m.setView([46, 14], 4)
    canvas.current = L.canvas({ padding: 0.4, tolerance: 7 })
    for (const k of ['lines', 'sel', 'pins', 'draw', 'found']) g.current[k] = L.layerGroup().addTo(m)
    m.on('click', e => {
      const c = cb.current
      if (c.drawing && c.onDraw) { c.onDraw([...c.drawing, [round(e.latlng.lat), round(e.latlng.lng)]]); return }
      if (c.picking && c.onPick) { c.onPick(e.latlng.lat, e.latlng.lng); return }
      c.onSelect(null)
    })
    m.on('moveend zoomend', () => drawPins())
    map.current = m
    const ro = new ResizeObserver(() => m.invalidateSize())
    ro.observe(ref.current)
    return () => { ro.disconnect(); m.remove(); map.current = null }
  }, []) // eslint-disable-line react-hooks/exhaustive-deps

  useImperativeHandle(handle, () => ({
    flyTo: (lat, lng, zoom) => map.current?.flyTo([lat, lng], zoom ?? Math.max(map.current.getZoom(), 15), { duration: 0.6 }),
    fitTo: (fs, padLeft = 0) => {
      const m = map.current
      if (!m || !fs.length) return
      const b = L.latLngBounds([])
      for (const f of fs) {
        if (f.kind === 'line' && f.line?.length) f.line.forEach(p => b.extend(p))
        else b.extend([f.lat, f.lng])
      }
      if (b.isValid()) m.fitBounds(b, { maxZoom: 15, animate: false, paddingTopLeft: [padLeft + 30, 70], paddingBottomRight: [60, 40] })
    },
    where: () => {
      const m = map.current
      const c = m?.getCenter()
      return { lat: c?.lat ?? 0, lng: c?.lng ?? 0, zoom: m?.getZoom() ?? 0 }
    },
  }), [])

  // ---- tiles ----
  useEffect(() => {
    const m = map.current
    if (!m) return
    tiles.current.forEach(t => m.removeLayer(t))
    const out: L.Layer[] = []
    if (style === 'streets' && theme === 'dark') {
      out.push(L.tileLayer(DARK.url, { attribution: DARK.attr, maxZoom: 19, maxNativeZoom: DARK.max }))
      out.push(L.tileLayer(DARK.labels, { maxZoom: 19, maxNativeZoom: DARK.max, pane: 'shadowPane' }))
    } else {
      const t = TILES[style] || TILES.streets
      out.push(L.tileLayer(t.url, { attribution: t.attr, maxZoom: 19, maxNativeZoom: t.max, subdomains: 'abc' }))
    }
    out.forEach(t => t.addTo(m))
    tiles.current = out
    m.getContainer().classList.toggle('dim', theme === 'dark' && style !== 'streets')
  }, [style, theme])

  // ---- lines ----
  useEffect(() => {
    const lines = g.current.lines
    if (!lines) return
    lines.clearLayers()
    for (const l of layers) {
      for (const f of l.features) {
        if (f.kind !== 'line' || !f.line || f.line.length < 2) continue
        const pl = L.polyline(f.line, { color: f.color || l.color, weight: 3.5, opacity: 0.82, renderer: canvas.current!, bubblingMouseEvents: false, lineCap: 'round', lineJoin: 'round' })
        pl.on('click', () => { if (!cb.current.drawing && !cb.current.picking) cb.current.onSelect(f) })
        lines.addLayer(pl)
      }
    }
  }, [layers])

  // ---- the selected thing: a bold line on top ----
  useEffect(() => {
    const sel = g.current.sel
    if (!sel) return
    sel.clearLayers()
    if (!selected) return
    for (const l of layers) {
      const f = l.features.find(x => x.id === selected)
      if (f?.kind === 'line' && f.line) {
        L.polyline(f.line, { color: '#fff', weight: 9, opacity: 0.9, renderer: canvas.current!, interactive: false }).addTo(sel)
        L.polyline(f.line, { color: f.color || l.color, weight: 5.5, opacity: 1, renderer: canvas.current!, interactive: false }).addTo(sel)
        const a = f.line[0], z = f.line[f.line.length - 1]
        L.circleMarker(a, { radius: 6, color: '#fff', weight: 2.5, fillColor: '#2f9e44', fillOpacity: 1, renderer: canvas.current!, interactive: false }).addTo(sel)
        L.circleMarker(z, { radius: 6, color: '#fff', weight: 2.5, fillColor: '#c92a2a', fillOpacity: 1, renderer: canvas.current!, interactive: false }).addTo(sel)
      }
    }
  }, [selected, layers])

  // ---- pins: only those in view, close ones as one number ----
  const drawPins = () => {
    const m = map.current
    const pins = g.current.pins
    if (!m || !pins) return
    const { layers, selected, cluster, thumbs } = data.current
    pins.clearLayers()
    const bounds = m.getBounds().pad(0.25)
    const zoom = m.getZoom()
    type Cell = { n: number; lat: number; lng: number; colors: Record<string, number>; first: Feature; color: string; thumb?: string; b: L.LatLngBounds }
    const cells = new Map<string, Cell>()
    const single: { f: Feature; color: string }[] = []
    for (const l of layers) {
      for (const f of l.features) {
        if (f.kind === 'line') continue
        if (!bounds.contains([f.lat, f.lng])) continue
        if (!cluster || f.id === selected || zoom >= 17) { single.push({ f, color: l.color }); continue }
        const p = m.project([f.lat, f.lng], zoom)
        const isPhoto = thumbs && !!f.thumb
        const key = `${isPhoto ? 'p' : 'o'}${Math.floor(p.x / CELL)}:${Math.floor(p.y / CELL)}`
        const c = cells.get(key)
        if (c) {
          c.n++; c.lat += f.lat; c.lng += f.lng; c.colors[l.color] = (c.colors[l.color] || 0) + 1; c.b.extend([f.lat, f.lng])
        } else {
          cells.set(key, { n: 1, lat: f.lat, lng: f.lng, colors: { [l.color]: 1 }, first: f, color: l.color, thumb: isPhoto ? f.thumb : undefined, b: L.latLngBounds([f.lat, f.lng], [f.lat, f.lng]) })
        }
      }
    }
    for (const c of cells.values()) {
      if (c.n === 1) { single.push({ f: c.first, color: c.color }); continue }
      const color = Object.entries(c.colors).sort((a, b) => b[1] - a[1])[0][0]
      const mk = L.marker([c.lat / c.n, c.lng / c.n], { icon: clusterIcon(c.n, color, c.thumb), keyboard: false, bubblingMouseEvents: false })
      mk.on('click', () => {
        const sameSpot = c.b.getNorthEast().distanceTo(c.b.getSouthWest()) < 5
        if (sameSpot || m.getZoom() >= m.getMaxZoom()) cb.current.onSelect(c.first)
        else m.fitBounds(c.b.pad(0.3), { maxZoom: Math.min(m.getZoom() + 4, 18) })
      })
      pins.addLayer(mk)
    }
    for (const { f, color } of single) {
      const mk = L.marker([f.lat, f.lng], { icon: pinIcon(f, color, f.id === selected, thumbs), title: f.title, keyboard: false, bubblingMouseEvents: false, zIndexOffset: f.id === selected ? 1000 : 0 })
      mk.on('click', () => { if (!cb.current.drawing && !cb.current.picking) cb.current.onSelect(f) })
      pins.addLayer(mk)
    }
  }
  useEffect(() => { drawPins() }, [layers, selected, cluster, thumbs]) // eslint-disable-line react-hooks/exhaustive-deps

  // ---- drawing a line ----
  useEffect(() => {
    const d = g.current.draw
    if (!d) return
    d.clearLayers()
    if (!drawing) return
    if (drawing.length > 1) L.polyline(drawing, { color: '#7c3aed', weight: 4, dashArray: '6 6', interactive: false }).addTo(d)
    drawing.forEach((p, i) => {
      const mk = L.marker(p, { draggable: true, icon: L.divIcon({ className: 'pin-wrap', iconSize: [20, 20], iconAnchor: [10, 10], html: `<span class="draw-pt ${i === 0 ? 'first' : ''}">${i + 1}</span>` }) })
      mk.on('dragend', () => { const ll = mk.getLatLng(); const next = [...(cb.current.drawing || [])]; next[i] = [round(ll.lat), round(ll.lng)]; cb.current.onDraw?.(next) })
      mk.addTo(d)
    })
  }, [drawing])

  // ---- a place found by search ----
  useEffect(() => {
    const fl = g.current.found
    if (!fl) return
    fl.clearLayers()
    if (!found) return
    L.marker([found.lat, found.lng], { icon: L.divIcon({ className: 'pin-wrap', iconSize: [30, 30], iconAnchor: [15, 28], html: `<span class="found-pin">${iconSVG('pin', 18, 2.2)}</span>` }), interactive: false }).addTo(fl)
  }, [found])

  useEffect(() => { map.current?.getContainer().classList.toggle('picking', !!picking || !!drawing) }, [picking, drawing])

  return (
    <div className={`pmap ${className}`}>
      <div ref={ref} style={{ position: 'absolute', inset: 0 }} />
      <div className="map-layers" role="group" aria-label="Map style">
        {(['streets', 'topo', 'satellite'] as MapStyle[]).map(s => (
          <button key={s} type="button" className={style === s ? 'on' : ''} aria-pressed={style === s} onClick={() => onStyle(s)}>{s === 'streets' ? 'Streets' : s === 'topo' ? 'Terrain' : 'Satellite'}</button>
        ))}
      </div>
    </div>
  )
})

const round = (v: number) => Math.round(v * 1e6) / 1e6
