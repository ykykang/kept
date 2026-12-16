import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { useApp } from '@/lib/app-context'
import { monthLabel, shiftMonth } from '@/lib/format'
import { useT } from '@/lib/i18n'

export function MonthPicker() {
  const { t } = useT()
  const { month, setMonth } = useApp()
  return (
    <div className="flex items-center gap-1">
      <Button variant="outline" size="icon" aria-label={t('Bulan sebelumnya')} onClick={() => setMonth(shiftMonth(month, -1))}><ChevronLeftIcon /></Button>
      <span className="min-w-36 whitespace-nowrap px-2 text-center text-sm font-medium capitalize">{monthLabel(month)}</span>
      <Button variant="outline" size="icon" aria-label={t('Bulan berikutnya')} onClick={() => setMonth(shiftMonth(month, 1))}><ChevronRightIcon /></Button>
    </div>
  )
}
