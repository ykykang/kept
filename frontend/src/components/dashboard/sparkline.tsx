/** Sparkline tipis tanpa sumbu; garis memakai text-brand. */
export function Sparkline({ values, className = 'h-12 w-full' }: { values: number[]; className?: string }) {
  if (values.length < 2) return null
  const min = Math.min(...values), max = Math.max(...values)
  const span = max - min || 1
  const W = 200, H = 48, p = 3
  const pts = values.map((v, i) => [p + (i / (values.length - 1)) * (W - 2 * p), p + (1 - (v - min) / span) * (H - 2 * p)])
  const last = pts[pts.length - 1]
  return (
    <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" className={`text-brand ${className}`} aria-hidden>
      <polyline points={pts.map(q => q.join(',')).join(' ')} fill="none" stroke="currentColor" strokeWidth={1.75}
        strokeLinejoin="round" strokeLinecap="round" vectorEffect="non-scaling-stroke" />
      <circle cx={last[0]} cy={last[1]} r={2.5} fill="currentColor" />
    </svg>
  )
}
