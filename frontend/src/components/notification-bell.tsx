import { useMemo, useState } from 'react'
import { usePref } from '@/lib/prefs'
import { BellIcon, CheckCheckIcon, CheckIcon } from 'lucide-react'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { useApp } from '@/lib/app-context'
import { tr, useT } from '@/lib/i18n'
import { requestInboxPanel, useInbox } from '@/lib/inbox'
import { notifications, type Notice } from '@/lib/notifications'
import { cn } from '@/lib/utils'

const NO_SEEN: string[] = []

/** Lonceng notifikasi di samping logo. Titik/angka = notifikasi yang belum dilihat. */
export function NotificationBell() {
  const { t } = useT()
  const { S, features, setView } = useApp()
  const { pending } = useInbox()
  const items = useMemo<(Notice & { action?: () => void })[]>(() => [
    ...(pending > 0 ? [{ key: 'inbox' + pending, title: tr('{n} transaksi dari email menunggu', { n: pending }), sub: tr('Ketuk untuk meninjau'), view: 'dashboard' as const, action: requestInboxPanel }] : []),
    ...notifications(S, features),
  ], [S, features, pending])
  const [seen, setSeen] = usePref<string[]>('general', 'notifSeen', NO_SEEN)
  const [open, setOpen] = useState(false)
  const unread = items.filter(i => !seen.includes(i.key)).length
  const save = (keys: string[]) => setSeen(keys.slice(-200))
  const markRead = (key: string) => { if (!seen.includes(key)) save([...seen, key]) }
  const markAll = () => save(items.map(i => i.key))

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        data-tour="bell"
        aria-label={unread ? t('Notifikasi, {n} baru', { n: unread }) : t('Notifikasi')}
        className="relative flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors outline-none hover:bg-sidebar-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
      >
        <BellIcon className="size-4" />
        {unread > 0 && (
          <span className="num absolute top-0.5 right-0.5 flex min-w-4 items-center justify-center rounded-full bg-expense px-1 text-[10px] leading-4 font-medium text-white">
            {unread > 9 ? '9+' : unread}
          </span>
        )}
      </PopoverTrigger>
      <PopoverContent align="start" side="bottom" sideOffset={8} className="w-80 gap-0 p-0">
        <div className="flex items-center justify-between border-b px-4 py-3">
          <p className="font-medium">{t('Notifikasi')}</p>
          {items.length > 0 && (
            <button type="button" onClick={markAll} disabled={unread === 0}
              className="flex items-center gap-1 text-xs text-muted-foreground transition-colors hover:text-foreground disabled:pointer-events-none disabled:opacity-50">
              <CheckCheckIcon className="size-3.5" />{t('Tandai semua dibaca')}
            </button>
          )}
        </div>
        {items.length === 0 ? (
          <div className="flex flex-col items-center gap-1 px-4 py-10 text-center text-sm text-muted-foreground">
            <CheckIcon className="size-5" />
            <p className="font-medium text-foreground">{t('Semua beres')}</p>
            <p>{t('Belum ada yang perlu diperhatikan.')}</p>
          </div>
        ) : (
          <ul className="max-h-96 divide-y overflow-y-auto">
            {items.map(i => {
              const read = seen.includes(i.key)
              return (
                <li key={i.key} className="group relative">
                  <button type="button" onClick={() => { markRead(i.key); setOpen(false); setView(i.view); i.action?.() }}
                    className={cn('flex w-full items-start gap-3 px-4 py-3 pr-11 text-left transition-colors hover:bg-muted/50', read && 'opacity-60')}>
                    <span className={cn('mt-1.5 size-1.5 shrink-0 rounded-full', read ? 'bg-transparent ring-1 ring-muted-foreground/40' : i.urgent ? 'bg-expense' : 'bg-foreground')} />
                    <span className="min-w-0">
                      <span className={cn('block truncate text-sm', read ? 'font-normal' : 'font-medium')}>{i.title}</span>
                      <span className="num block text-xs text-muted-foreground">{i.sub}</span>
                    </span>
                  </button>
                  {!read && (
                    <button type="button" aria-label={t('Tandai dibaca')} title={t('Tandai dibaca')} onClick={() => markRead(i.key)}
                      className="absolute top-1/2 right-3 flex size-7 -translate-y-1/2 items-center justify-center rounded-md text-muted-foreground opacity-0 transition-opacity group-hover:opacity-100 hover:bg-muted hover:text-foreground focus-visible:opacity-100">
                      <CheckIcon className="size-4" />
                    </button>
                  )}
                </li>
              )
            })}
          </ul>
        )}
      </PopoverContent>
    </Popover>
  )
}
