import { toast } from 'sonner'
import { tr } from '@/lib/i18n'

/** Delete then show an 'Undo' toast (~8 seconds). `mutate` from useApp (reloads automatically). */
export async function deleteWithUndo(o: {
  label: string
  remove: () => Promise<unknown>
  restore: () => Promise<unknown>
  mutate: (fn: () => Promise<unknown>, okMsg?: string) => Promise<boolean>
}): Promise<boolean> {
  const ok = await o.mutate(o.remove)
  if (ok) {
    toast.success(tr(o.label + ' dihapus') !== o.label + ' dihapus' ? tr(o.label + ' dihapus') : tr('{label} dihapus', { label: tr(o.label) }), {
      duration: 8000,
      action: { label: tr('Urungkan'), onClick: () => { void o.mutate(o.restore, tr('Dipulihkan')) } },
    })
  }
  return ok
}
