import { cva } from 'class-variance-authority'

export const badgeVariants = cva(
  'group/badge inline-flex h-5.5 w-fit shrink-0 items-center justify-center gap-1.5 overflow-hidden rounded-full border-0 px-2.5 text-[11.5px] font-medium whitespace-nowrap transition-colors [&>svg]:pointer-events-none [&>svg]:size-3!',
  {
    variants: {
      variant: {
        default: 'bg-(--status-info-bg) text-(--status-info-fg)',
        secondary: 'bg-(--fill-2) text-foreground',
        destructive: 'bg-(--status-danger-bg) text-(--status-danger-fg)',
        outline: 'bg-(--fill-2) text-muted-foreground',
        ghost: 'bg-transparent text-muted-foreground',
        link: 'text-(--accent-text) underline-offset-4 hover:underline',
      },
    },
    defaultVariants: {
      variant: 'default',
    },
  },
)
