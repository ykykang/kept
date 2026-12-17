import { cn } from '@/lib/utils'

/** Kept logo: a dark square with the letter "k". */
export function LogoMark({ className }: { className?: string }) {
  return (
    <span className={cn('flex aspect-square size-6 items-center justify-center rounded-md bg-primary text-primary-foreground', className)}>
      <svg viewBox="0 0 24 24" className="size-[70%]" fill="none" stroke="currentColor" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
        <path d="M8 5v14M8 13l7-7M10.5 11.5L16 19" />
      </svg>
    </span>
  )
}
