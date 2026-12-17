import { fmt } from '@/lib/format'
import { cn } from '@/lib/utils'

/** Rupiah amount with a soft semantic color. tone: auto = green when positive, red when negative. */
export function Amount({ value, tone = 'none', sign = false, className, cur }: {
  value: number; tone?: 'none' | 'auto' | 'income' | 'expense'; sign?: boolean; className?: string
  /** currency (default: base currency) */ cur?: string
}) {
  const t = tone === 'auto' ? (value > 0 ? 'income' : value < 0 ? 'expense' : 'none') : tone
  const text = (sign && value > 0 ? '+' : '') + fmt(value, cur)
  return <span className={cn('num', t === 'income' && 'text-income', t === 'expense' && 'text-expense', className)}>{text}</span>
}
