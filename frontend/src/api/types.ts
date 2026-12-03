// Types renvoyés par l'API Go (voir backend/internal/model et internal/service).

export type Level = 'ok' | 'attention' | 'danger'
export type Severity = 'info' | 'warning' | 'critical'

export interface Position {
  lat: number
  lon: number
  altitude?: number
  accuracy?: number
  at: string
}

export interface Vigilance {
  score: number
  lastReactionMs: number
  baselineMs: number
  tests: number
  lastTestAt: string
}

export interface ExplorerView {
  id: string
  name: string
  role?: string
  status: 'au_camp' | 'en_sortie'
  missionId?: string
  position?: Position
  battery?: number
  charging: boolean
  activity?: string
  heartRate?: number
  vigilance?: Vigilance
  lastSeenAt?: string
  immobileSince?: string
  createdAt: string
  level: Level
  online: boolean
  openAlerts: number
  distanceToCampM?: number
}

export interface ChecklistItem {
  id: string
  label: string
  category: string
  critical: boolean
  quantity?: string
  auto?: string
  done: boolean
  doneAt?: string
  note?: string
}

export interface Mission {
  id: string
  templateId: string
  title: string
  kind: string
  explorerId: string
  status: string
  durationMin: number
  difficulty: number
  plannedStart?: string
  startedAt?: string
  expectedReturn?: string
  endedAt?: string
  forcedStart?: boolean
  createdBy?: string
  checklist: ChecklistItem[]
  createdAt: string
}

export interface MissionProgress extends Mission {
  elapsedMin: number
  remainingMin: number
  progress: number
}

export interface CampInfo {
  lat: number
  lon: number
  distanceM?: number
  bearingDeg?: number
  direction?: string
}

export interface WeatherHour {
  time: string
  temperature: number
  precipitationProbability: number
  windSpeed: number
  code: number
  description: string
}

export interface WeatherRisk {
  type: string
  severity: Severity
  at: string
  message: string
}

export interface Weather {
  source: string
  lat: number
  lon: number
  current: WeatherHour
  hourly: WeatherHour[]
  risks: WeatherRisk[]
}

export interface Alert {
  id: string
  explorerId?: string
  missionId?: string
  type: string
  severity: Severity
  title: string
  message: string
  source?: string
  createdAt: string
  acknowledgedAt?: string
  acknowledgedBy?: string
}

export interface Hazard {
  id: string
  type: string
  lat: number
  lon: number
  radiusM: number
  note?: string
  reportedBy?: string
  source?: string
  createdAt: string
  expiresAt: string
}

export interface NearbyHazard extends Hazard {
  distanceM: number
  direction: string
  inside: boolean
}

export interface Cockpit {
  explorer: ExplorerView
  level: Level
  headline: string
  mission?: MissionProgress
  camp: CampInfo
  weather: Weather
  alerts: Alert[]
  nearbyHazards: NearbyHazard[]
}

export interface Overview {
  camp: CampInfo
  explorers: ExplorerView[]
  activeMissions: MissionProgress[]
  openAlerts: Alert[]
  hazards: Hazard[]
  counts: Record<string, number>
}

export interface PendingAction {
  id: string
  summary: string
  explorerId?: string
  code: string
  expiresAt: string
}

export interface VigilanceResult {
  vigilance: Vigilance
  alert?: Alert
  verdict: string
}

/** Événement du flux SSE /api/events. */
export interface StreamEvent<T = unknown> {
  type: string
  explorerId?: string
  at: string
  data: T
}

export interface CheckResult {
  itemId: string
  label: string
  critical: boolean
  auto?: string
  ok: boolean
  detail?: string
}

export interface Readiness {
  missionId: string
  ready: boolean
  summary: string
  blockers: CheckResult[]
  warnings: CheckResult[]
  checks: CheckResult[]
}

export interface MissionTemplate {
  id: string
  name: string
  description: string
  kind: string
  defaultDurationMin: number
  defaultDifficulty: number
}

export interface Telemetry {
  at: string
  lat?: number
  lon?: number
  battery?: number
  activity?: string
  heartRate?: number
}
