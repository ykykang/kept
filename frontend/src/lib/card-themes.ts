import { useCallback } from 'react'
import { usePref } from '@/lib/prefs'

export interface CardTheme { id: string; label: string; bg: string; art: string; light?: boolean; chip: string }

const svg = (w: number, h: number, body: string) =>
  `url("data:image/svg+xml,${encodeURIComponent(`<svg xmlns='http://www.w3.org/2000/svg' width='${w}' height='${h}' viewBox='0 0 ${w} ${h}'>${body}</svg>`)}")`

const W = (o: number) => `fill='none' stroke='white' stroke-opacity='${o}'`
const B = (o: number) => `fill='none' stroke='black' stroke-opacity='${o}'`

const scales = svg(44, 22, `<g ${W(0.11)}><circle cx='0' cy='0' r='22'/><circle cx='44' cy='0' r='22'/><circle cx='22' cy='22' r='22'/></g>`)
const waves = svg(64, 24, `<path d='M0 12 Q16 0 32 12 T64 12' ${W(0.12)}/>`)
const hex = svg(28, 49, `<path d='M13.99 9.25l13 7.5v15l-13 7.5L1 31.75v-15l12.99-7.5z' ${W(0.1)}/>`)
const stars = svg(120, 120, `<g fill='white'><circle cx='14' cy='22' r='1.2' fill-opacity='.5'/><circle cx='70' cy='12' r='.9' fill-opacity='.4'/><circle cx='104' cy='48' r='1.4' fill-opacity='.55'/><circle cx='40' cy='70' r='.8' fill-opacity='.35'/><circle cx='88' cy='96' r='1.1' fill-opacity='.45'/><circle cx='20' cy='108' r='1' fill-opacity='.4'/></g>`)
const grid = svg(24, 24, `<path d='M24 0H0V24' ${B(0.07)}/>`)
const zig = svg(32, 16, `<path d='M0 12 L8 4 L16 12 L24 4 L32 12' ${W(0.1)}/>`)
const diamonds = svg(24, 24, `<path d='M12 2 L22 12 L12 22 L2 12 Z' ${W(0.09)}/>`)

const GOLD = 'from-amber-100/85 to-amber-500/40'
const SILVER = 'from-slate-100/85 to-slate-400/35'
const DARKCHIP = 'from-amber-500/55 to-amber-800/25'
const circles = svg(48, 48, `<g ${W(0.1)}><circle cx='24' cy='24' r='8'/><circle cx='24' cy='24' r='16'/><circle cx='24' cy='24' r='24'/></g>`)
const plus = svg(28, 28, `<path d='M14 9v10M9 14h10' ${W(0.12)}/>`)
const chevrons = svg(32, 20, `<path d='M0 4 L16 14 L32 4' ${W(0.1)}/>`)
const dots = svg(16, 16, `<circle cx='8' cy='8' r='1.3' fill='white' fill-opacity='.18'/>`)
const stripesD = 'repeating-linear-gradient(115deg, rgb(255 255 255 / 0.07) 0 10px, transparent 10px 22px)'
const stripesL = 'repeating-linear-gradient(115deg, rgb(0 0 0 / 0.05) 0 10px, transparent 10px 22px)'

export const CARD_THEMES: CardTheme[] = [
  { id: 'emerald', label: 'Emerald', bg: 'linear-gradient(135deg, oklch(0.4 0.11 165), oklch(0.27 0.07 170))', art: scales, chip: GOLD },
  { id: 'midnight', label: 'Midnight', bg: 'radial-gradient(circle at 80% 0%, oklch(0.45 0.17 280 / .6), transparent 55%), oklch(0.22 0.06 265)', art: stars, chip: SILVER },
  { id: 'ocean', label: 'Ocean', bg: 'linear-gradient(135deg, oklch(0.5 0.13 230), oklch(0.3 0.09 250))', art: waves, chip: GOLD },
  { id: 'violet', label: 'Violet', bg: 'linear-gradient(135deg, oklch(0.46 0.18 300), oklch(0.28 0.11 290))', art: hex, chip: GOLD },
  { id: 'ember', label: 'Ember', bg: 'linear-gradient(120deg, oklch(0.55 0.17 45), oklch(0.4 0.15 25))', art: zig, chip: GOLD },
  { id: 'rose', label: 'Rose', bg: 'linear-gradient(135deg, oklch(0.55 0.17 8), oklch(0.36 0.12 355))', art: diamonds, chip: GOLD },
  { id: 'graphite', label: 'Graphite', bg: 'linear-gradient(135deg, oklch(0.32 0.01 260), oklch(0.18 0.01 260))', art: 'repeating-linear-gradient(90deg, rgb(255 255 255 / 0.035) 0 1px, transparent 1px 3px)', chip: SILVER },
  { id: 'crimson', label: 'Crimson', bg: 'linear-gradient(135deg, oklch(0.5 0.2 25), oklch(0.32 0.14 22))', art: chevrons, chip: GOLD },
  { id: 'sunset', label: 'Sunset', bg: 'linear-gradient(135deg, oklch(0.68 0.17 55), oklch(0.58 0.2 15) 55%, oklch(0.42 0.17 330))', art: stripesD, chip: GOLD },
  { id: 'gold', label: 'Gold', bg: 'linear-gradient(135deg, oklch(0.8 0.12 85), oklch(0.62 0.12 70) 50%, oklch(0.74 0.11 82))', art: scales.replace(/white/g, 'black'), light: true, chip: DARKCHIP },
  { id: 'teal', label: 'Teal', bg: 'linear-gradient(135deg, oklch(0.55 0.11 195), oklch(0.33 0.08 205))', art: circles, chip: GOLD },
  { id: 'indigo', label: 'Indigo', bg: 'linear-gradient(135deg, oklch(0.45 0.19 268), oklch(0.27 0.12 275))', art: diamonds, chip: SILVER },
  { id: 'forest', label: 'Forest', bg: 'linear-gradient(135deg, oklch(0.42 0.1 145), oklch(0.26 0.06 150))', art: plus, chip: GOLD },
  { id: 'magenta', label: 'Magenta', bg: 'linear-gradient(135deg, oklch(0.55 0.23 340), oklch(0.36 0.16 320))', art: dots, chip: GOLD },
  { id: 'sky', label: 'Sky', bg: 'linear-gradient(135deg, oklch(0.86 0.08 230), oklch(0.74 0.11 245))', art: waves.replace(/white/g, 'black'), light: true, chip: DARKCHIP },
  { id: 'peach', label: 'Peach', bg: 'linear-gradient(135deg, oklch(0.9 0.07 55), oklch(0.8 0.11 35))', art: stripesL, light: true, chip: DARKCHIP },
  { id: 'lavender', label: 'Lavender', bg: 'linear-gradient(135deg, oklch(0.88 0.07 305), oklch(0.78 0.11 290))', art: hex.replace(/white/g, 'black'), light: true, chip: DARKCHIP },
  { id: 'platinum', label: 'Platinum', bg: 'linear-gradient(135deg, oklch(0.96 0.003 260), oklch(0.8 0.01 260) 55%, oklch(0.92 0.005 260))', art: 'repeating-linear-gradient(90deg, rgb(0 0 0 / 0.03) 0 1px, transparent 1px 3px)', light: true, chip: DARKCHIP },
  { id: 'sand', label: 'Sand', bg: 'oklch(0.92 0.035 85)', art: grid, light: true, chip: DARKCHIP },
  { id: 'mint', label: 'Mint', bg: 'linear-gradient(135deg, oklch(0.92 0.07 165), oklch(0.82 0.1 175))', art: scales.replace(/white/g, 'black'), light: true, chip: DARKCHIP },
]

export const themeById = (id: string | undefined) => CARD_THEMES.find(t => t.id === id)

/** Default theme stable from the account id; cash is always Sand. */
export function defaultTheme(id: string, type: string): CardTheme {
  if (type === 'cash') return themeById('sand')!
  let h = 0
  for (const c of id) h = (h * 31 + c.charCodeAt(0)) >>> 0
  return CARD_THEMES[h % CARD_THEMES.length]
}

/** Design choice per account, stored on the server (accounts scope). */
const NONE: Record<string, string> = {}

export function useCardThemes(_userId?: string | number) {
  const [map, setMap] = usePref<Record<string, string>>('accounts', 'themes', NONE)
  const set = useCallback((acc: string, theme: string) => setMap({ ...map, [acc]: theme }), [map, setMap])
  return [map, set] as const
}
