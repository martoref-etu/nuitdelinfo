/**
 * Relief stylisé autour du camp : courbes de niveau calculées une fois, en SVG.
 * Pas de tuiles ni de bibliothèque de cartes : quelques kilo-octets de chemins.
 *
 * Le relief est déterministe (graine tirée des coordonnées du camp) et défini
 * en mètres autour du camp : il ne bouge pas quand l'échelle change.
 */

function mulberry32(seed: number): () => number {
  let a = seed >>> 0
  return () => {
    a = (a + 0x6d2b79f5) >>> 0
    let t = a
    t = Math.imul(t ^ (t >>> 15), t | 1)
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61)
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

interface Bump {
  x: number
  y: number
  r: number
  h: number
}

export function makeTerrain(lat: number, lon: number): (x: number, y: number) => number {
  const rand = mulberry32(Math.round(lat * 1e4) * 31 + Math.round(lon * 1e4))
  const bumps: Bump[] = []
  for (let i = 0; i < 9; i++) {
    bumps.push({
      x: (rand() - 0.5) * 12_000,
      y: (rand() - 0.5) * 12_000,
      r: 900 + rand() * 2600,
      h: (rand() < 0.3 ? -1 : 1) * (40 + rand() * 90),
    })
  }
  // Dunes : longues ondulations orientées par le vent dominant.
  const windA = rand() * Math.PI
  const ca = Math.cos(windA)
  const sa = Math.sin(windA)
  return (x, y) => {
    let h = 0
    for (const b of bumps) {
      const dx = x - b.x
      const dy = y - b.y
      h += b.h * Math.exp(-(dx * dx + dy * dy) / (2 * b.r * b.r))
    }
    const u = x * ca + y * sa
    h += 9 * Math.sin(u / 420) + 5 * Math.sin((x * sa - y * ca) / 700)
    return h
  }
}

export interface ContourSet {
  /** Un chemin par niveau ; `index` marque une courbe maîtresse (une sur quatre). */
  levels: { d: string; index: boolean }[]
}

/**
 * Courbes de niveau par carrés marchants sur une grille grossière.
 * `toPx` convertit des mètres (x vers l'est, y vers le nord) en pixels.
 */
export function contours(
  height: (x: number, y: number) => number,
  extent: { minX: number; maxX: number; minY: number; maxY: number },
  toPx: (x: number, y: number) => [number, number],
  cols = 64,
  rows = 44,
  step = 12,
): ContourSet {
  const dx = (extent.maxX - extent.minX) / cols
  const dy = (extent.maxY - extent.minY) / rows
  const grid = new Float32Array((cols + 1) * (rows + 1))
  let lo = Infinity
  let hi = -Infinity
  for (let j = 0; j <= rows; j++) {
    for (let i = 0; i <= cols; i++) {
      const v = height(extent.minX + i * dx, extent.minY + j * dy)
      grid[j * (cols + 1) + i] = v
      if (v < lo) lo = v
      if (v > hi) hi = v
    }
  }
  const at = (i: number, j: number) => grid[j * (cols + 1) + i]!
  const fmt = (n: number) => n.toFixed(1)
  const levels: ContourSet['levels'] = []

  for (let level = Math.ceil(lo / step) * step; level <= hi; level += step) {
    let d = ''
    const point = (i: number, j: number, i2: number, j2: number): [number, number] => {
      const a = at(i, j)
      const b = at(i2, j2)
      const t = a === b ? 0.5 : (level - a) / (b - a)
      const x = extent.minX + (i + (i2 - i) * t) * dx
      const y = extent.minY + (j + (j2 - j) * t) * dy
      return toPx(x, y)
    }
    for (let j = 0; j < rows; j++) {
      for (let i = 0; i < cols; i++) {
        const c =
          (at(i, j) > level ? 8 : 0) |
          (at(i + 1, j) > level ? 4 : 0) |
          (at(i + 1, j + 1) > level ? 2 : 0) |
          (at(i, j + 1) > level ? 1 : 0)
        if (c === 0 || c === 15) continue
        // Arêtes : 0 haut, 1 droite, 2 bas, 3 gauche.
        const e = [
          () => point(i, j, i + 1, j),
          () => point(i + 1, j, i + 1, j + 1),
          () => point(i, j + 1, i + 1, j + 1),
          () => point(i, j, i, j + 1),
        ] as const
        const pairs: [number, number][] =
          c === 5
            ? [[0, 1], [2, 3]]
            : c === 10
              ? [[0, 3], [1, 2]]
              : [SEGMENTS[c]!]
        for (const [a, b] of pairs) {
          const p = e[a]!()
          const q = e[b]!()
          d += `M${fmt(p[0])} ${fmt(p[1])}L${fmt(q[0])} ${fmt(q[1])}`
        }
      }
    }
    if (d) levels.push({ d, index: Math.round(level / step) % 4 === 0 })
  }
  return { levels }
}

// Cas des carrés marchants (bits : haut-gauche 8, haut-droit 4, bas-droit 2, bas-gauche 1).
const SEGMENTS: Record<number, [number, number]> = {
  1: [2, 3],
  2: [1, 2],
  3: [1, 3],
  4: [0, 1],
  6: [0, 2],
  7: [0, 3],
  8: [0, 3],
  9: [0, 2],
  11: [0, 1],
  12: [1, 3],
  13: [1, 2],
  14: [2, 3],
}

/** Valeur « ronde » juste au-dessus : 1, 2, 2,5 ou 5 × 10ⁿ. */
export function niceCeil(v: number): number {
  const p = 10 ** Math.floor(Math.log10(v))
  for (const m of [1, 2, 2.5, 5, 10]) if (m * p >= v) return m * p
  return 10 * p
}
