import { InfoIcon } from 'lucide-react'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { useT } from '@/lib/i18n'
import { cn } from '@/lib/utils'

/** Ikon (i) kecil; klik untuk penjelasan singkat sebuah kartu. */
export function InfoHint({ text, className }: { text: string; className?: string }) {
  const { t } = useT()
  return (
    <Popover>
      <PopoverTrigger aria-label={t('Penjelasan')} title={t('Penjelasan')}
        className={cn('inline-flex size-5 shrink-0 items-center justify-center rounded-full text-muted-foreground/70 transition-colors outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring data-popup-open:text-foreground', className)}>
        <InfoIcon className="size-3.5" />
      </PopoverTrigger>
      <PopoverContent side="bottom" align="start" className="w-72 gap-0 p-3 text-sm text-popover-foreground">{t(text)}</PopoverContent>
    </Popover>
  )
}
