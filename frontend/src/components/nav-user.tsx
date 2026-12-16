import { ChevronsUpDownIcon, CompassIcon, LogOutIcon, MoonIcon, Settings2Icon, SunIcon } from 'lucide-react'
import { toggleTheme, useTheme } from '@/lib/dark'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import {
  DropdownMenu, DropdownMenuContent, DropdownMenuGroup, DropdownMenuItem, DropdownMenuLabel,
  DropdownMenuSeparator, DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { SidebarMenu, SidebarMenuButton, SidebarMenuItem, useSidebar } from '@/components/ui/sidebar'
import { startTour } from '@/components/product-tour'
import { useApp } from '@/lib/app-context'
import { useT } from '@/lib/i18n'

const initials = (s: string) => s.trim().split(/\s+/).slice(0, 2).map(w => w[0]?.toUpperCase()).join('') || '?'

export function NavUser() {
  const { t } = useT()
  const { isMobile } = useSidebar()
  const { user, logout, setView } = useApp()
  const { dark } = useTheme()
  if (!user) return null
  const name = user.name || user.email
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger render={<SidebarMenuButton size="lg" className="aria-expanded:bg-muted" />}>
            <Avatar><AvatarFallback>{initials(name)}</AvatarFallback></Avatar>
            <div className="grid flex-1 text-left text-sm leading-tight">
              <span className="truncate font-medium">{name}</span>
              <span className="truncate text-xs">{user.email}</span>
            </div>
            <ChevronsUpDownIcon className="ml-auto size-4" />
          </DropdownMenuTrigger>
          <DropdownMenuContent className="min-w-56 rounded-lg" side={isMobile ? 'bottom' : 'right'} align="end" sideOffset={4}>
            <DropdownMenuGroup>
              <DropdownMenuLabel className="p-0 font-normal">
                <div className="flex items-center gap-2 px-1 py-1.5 text-left text-sm">
                  <Avatar><AvatarFallback>{initials(name)}</AvatarFallback></Avatar>
                  <div className="grid flex-1 text-left text-sm leading-tight">
                    <span className="truncate font-medium">{name}</span>
                    <span className="truncate text-xs">{user.email}</span>
                  </div>
                </div>
              </DropdownMenuLabel>
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <DropdownMenuGroup>
              <DropdownMenuItem onClick={() => setView('profile')}><Settings2Icon />{t('Pengaturan akun')}</DropdownMenuItem>
              <DropdownMenuItem onClick={() => startTour()}><CompassIcon />{t('Tur fitur')}</DropdownMenuItem>
              <DropdownMenuItem onClick={toggleTheme}>{dark ? <SunIcon /> : <MoonIcon />}{dark ? t('Mode terang') : t('Mode gelap')}</DropdownMenuItem>
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <DropdownMenuItem onClick={() => logout()}><LogOutIcon />{t('Keluar‖logout')}</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </SidebarMenuItem>
    </SidebarMenu>
  )
}
