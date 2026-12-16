import { useTheme } from "next-themes"
import { Toaster as Sonner, type ToasterProps } from "sonner"
import { CircleCheckIcon, InfoIcon, TriangleAlertIcon, OctagonXIcon, Loader2Icon } from "lucide-react"

const Toaster = ({ ...props }: ToasterProps) => {
  const { theme = "system" } = useTheme()

  return (
    <Sonner
      theme={theme as ToasterProps["theme"]}
      className="toaster group"
      icons={{
        success: (
          <CircleCheckIcon className="size-[18px] text-brand" />
        ),
        info: (
          <InfoIcon className="size-[18px] text-muted-foreground" />
        ),
        warning: (
          <TriangleAlertIcon className="size-[18px] text-warn" />
        ),
        error: (
          <OctagonXIcon className="size-[18px] text-expense" />
        ),
        loading: (
          <Loader2Icon className="size-[18px] animate-spin text-muted-foreground" />
        ),
      }}
      style={
        {
          "--normal-bg": "var(--popover)",
          "--normal-text": "var(--popover-foreground)",
          "--normal-border": "var(--border)",
          "--border-radius": "0.75rem",
        } as React.CSSProperties
      }
      toastOptions={{
        classNames: {
          toast: "!items-center !gap-3 !rounded-xl !border !border-border !bg-popover !px-4 !py-3 !text-popover-foreground !shadow-lg",
          title: "!text-sm !font-medium",
          description: "!text-xs !text-muted-foreground",
          icon: "!m-0 !size-[18px] !shrink-0",
          actionButton: "!h-7 !rounded-md !bg-foreground !px-2.5 !text-xs !font-medium !text-background",
          cancelButton: "!h-7 !rounded-md !bg-muted !px-2.5 !text-xs !font-medium !text-foreground",
        },
      }}
      {...props}
    />
  )
}

export { Toaster }
