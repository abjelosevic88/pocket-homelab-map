export interface User { id: number; email: string; name: string; role: 'admin' | 'member'; created_at: string }
export interface APIToken { id: number; user_id: number; name: string; prefix: string; last_used_at: string | null; created_at: string }

export type ConnMode = 'core' | 'direct' | 'off'
export type ConnVia = '' | 'core' | 'direct'
export type AppSlug = 'movement' | 'places' | 'trails' | 'travel' | 'garage' | 'money' | 'league' | 'weather'

type ConnFields = { [K in AppSlug as `${K}_mode`]: ConnMode } & { [K in AppSlug as `${K}_via`]: ConnVia } & { [K in AppSlug as `${K}_detail` | `${K}_url` | `${K}_token` | `${K}_public_url` | `${K}_open_url`]: string } & { [K in AppSlug as `${K}_configured`]: boolean }

export type Units = 'metric' | 'imperial'
export type MapStyle = 'streets' | 'topo' | 'satellite'
export type Period = 'today' | '7d' | '30d' | '90d' | 'year' | 'all' | 'custom'

export type Settings = ConnFields & {
  core_configured: boolean
  core_registered?: boolean
  title: string; date_format: string; time_format: string; week_start: number
  units: Units; map_style: MapStyle; period: Exclude<Period, 'custom'>; layers: Record<string, boolean>
  home_lat: number | null; home_lng: number | null; home_zoom: number
  cluster: boolean; online: boolean; photo_thumbs: boolean; ai_help: boolean
  ai_provider: 'auto' | 'pocket' | 'openai'; ai_pocket_model: string; openai_api_key: string; openai_model: string; openai_base_url: string
  setup_complete: boolean; base_url: string; demo: boolean
}

export type AppStateName = 'on' | 'partly' | 'off' | 'link_off' | 'missing' | 'old' | 'no_core' | 'not_set_up' | 'error'
export interface AppState {
  slug: string; name: string; reason: string; mode: ConnMode; via: ConnVia
  state: AppStateName; detail: string; fix: string; on: string[]; open_url: string
}

/** One thing on the map. */
export interface Feature {
  id: string; layer: string; kind: 'point' | 'line'; icon?: string
  title: string; sub?: string; lat: number; lng: number; line?: [number, number][]
  date?: string; time?: string; end?: string; facts?: string[]; url?: string; thumb?: string; color?: string
}

export interface LayerInfo {
  key: string; name: string; desc: string; group: string; icon: string; color: string; dated: boolean; default_on: boolean
  on: boolean; works: boolean; app?: AppState
}

export interface LayerData { features: Feature[]; loading: boolean; error: string; state: string; truncated: boolean }

export type SpotKind = 'pin' | 'home' | 'work' | 'food' | 'coffee' | 'view' | 'nature' | 'camp' | 'parking' | 'shop' | 'culture' | 'sport' | 'star'

export interface Spot {
  id: number; name: string; note: string; kind: SpotKind; list: string; lat: number; lng: number; address: string; date: string
  link_url: string; source: string; source_ref: string; created_at: string; updated_at: string
}

export interface Line {
  id: number; name: string; note: string; color: string; list: string; line: [number, number][]; distance_m: number; date: string
  source: string; source_ref: string; created_at: string; updated_at: string
}

export interface View {
  id: number; name: string; layers: string[]; period: Period; date_from: string; date_to: string
  lat: number | null; lng: number | null; zoom: number; position: number
}

export interface ListCount { name: string; spots: number; lines: number }

export interface Summary { spots: number; lines: number; lists: ListCount[]; views: View[]; today: string }

export interface FoundPlace { name: string; detail: string; lat: number; lng: number; kind: string; bbox?: number[] }
