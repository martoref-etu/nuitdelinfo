import type { Level, Severity } from '@/api/types'
import { formatNumber } from '@/utils/memory'

export const LEVEL_LABEL: Record<Level, string> = {
  ok: 'Tout va bien',
  attention: 'Attention',
  danger: 'Danger',
}

export const SEVERITY_LABEL: Record<Severity, string> = {
  info: 'Info',
  warning: 'Attention',
  critical: 'Critique',
}

export const STATUS_LABEL: Record<string, string> = {
  au_camp: 'Au camp',
  en_sortie: 'En sortie',
}

export const ACTIVITY_LABEL: Record<string, string> = {
  immobile: 'Immobile',
  marche: 'Marche',
  course: 'Course',
}

/** Valeur et unité séparées, pour l'afficher en mono avec l'unité en petit. */
export interface Measure {
  value: string
  unit: string
}

export function distance(m: number): Measure {
  if (m < 1000) return { value: formatNumber(m), unit: 'm' }
  return { value: formatNumber(m / 1000, m < 10_000 ? 2 : 1), unit: 'km' }
}

export function duration(min: number): Measure {
  const abs = Math.abs(min)
  if (abs < 60) return { value: formatNumber(abs), unit: 'min' }
  const h = Math.floor(abs / 60)
  const m = abs % 60
  return { value: `${h} h ${String(m).padStart(2, '0')}`, unit: '' }
}

export function clockTime(iso: string): string {
  return new Date(iso).toLocaleTimeString('fr-FR', { hour: '2-digit', minute: '2-digit' })
}

/** « il y a 4 min », « il y a 2 h ». */
export function ago(iso: string | undefined, now = Date.now()): string {
  if (!iso) return 'jamais'
  const s = Math.max(0, Math.round((now - new Date(iso).getTime()) / 1000))
  if (s < 60) return 'à l’instant'
  const min = Math.round(s / 60)
  if (min < 60) return `il y a ${min} min`
  const h = Math.round(min / 60)
  if (h < 48) return `il y a ${h} h`
  return `il y a ${Math.round(h / 24)} j`
}

/** Secondes restantes avant une échéance (0 si dépassée). */
export function secondsLeft(iso: string, now = Date.now()): number {
  return Math.max(0, Math.round((new Date(iso).getTime() - now) / 1000))
}

/** Catégories de check-list : l'API renvoie des identifiants sans accents. */
export const CATEGORY_LABEL: Record<string, string> = {
  alimentation: 'Alimentation',
  communication: 'Communication',
  eau: 'Eau',
  energie: 'Énergie',
  materiel: 'Matériel',
  sante: 'Santé',
  securite: 'Sécurité',
}
