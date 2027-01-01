import type { VariantProps } from 'class-variance-authority'
import { cva } from 'class-variance-authority'

export { default as Button } from './Button.vue'

export const buttonVariants = cva(
  'focus-visible:border-ring focus-visible:ring-ring/50 aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40 aria-invalid:border-destructive dark:aria-invalid:border-destructive/50 rounded-lg border border-transparent bg-clip-padding text-sm font-medium focus-visible:ring-3 aria-invalid:ring-3 active:not-aria-[haspopup]:translate-y-px [&_svg:not([class*=size-])]:size-4 group/button inline-flex shrink-0 items-center justify-center whitespace-nowrap transition-all outline-none select-none disabled:pointer-events-none disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:shrink-0',
  {
    variants: {
      variant: {
        // The main action of a page, card or dialog
        default: 'bg-primary bg-clip-border text-primary-foreground hover:bg-primary/88',
        // Neutral: cancel, refresh, previous
        outline: 'border-control-border bg-control text-foreground hover:bg-control-hover aria-expanded:bg-control-hover',
        secondary: 'bg-control text-foreground hover:bg-control-hover aria-expanded:bg-control-hover',
        // Edit, details and other ways into an item
        info: 'border-info/50 bg-info-soft text-info hover:border-info aria-expanded:border-info',
        // Start, enable
        success: 'border-success/35 bg-success-soft text-success hover:border-success/70 focus-visible:ring-success/30',
        // Stop, disable
        warning: 'border-warning/35 bg-warning-soft text-warning hover:border-warning/70 focus-visible:ring-warning/30',
        // Delete. The soft one is for rows and next to a main action.
        destructive: 'bg-danger bg-clip-border text-danger-foreground hover:bg-danger/88 focus-visible:ring-destructive/40',
        'destructive-soft': 'border-destructive/35 bg-destructive-soft text-destructive hover:border-destructive/70 focus-visible:ring-destructive/30',
        // Only for icons in the navigation and in the corner of a dialog
        ghost: 'hover:bg-muted hover:text-foreground aria-expanded:bg-muted aria-expanded:text-foreground',
        link: 'text-primary underline-offset-4 hover:underline',
      },
      size: {
        'default': 'h-10 gap-2 px-4 has-data-[icon=inline-end]:pr-3 has-data-[icon=inline-start]:pl-3.5',
        'xs': 'h-7 gap-1 rounded-md px-2.5 text-xs in-data-[slot=button-group]:rounded-lg has-data-[icon=inline-end]:pr-1.5 has-data-[icon=inline-start]:pl-1.5 [&_svg:not([class*=size-])]:size-3',
        'sm': 'h-9 gap-1.5 px-3 text-[0.8125rem] in-data-[slot=button-group]:rounded-lg has-data-[icon=inline-end]:pr-2.5 has-data-[icon=inline-start]:pl-2.5',
        'lg': 'h-11 gap-2 px-5',
        'icon': 'size-10',
        'icon-xs': 'size-6 rounded-[min(var(--radius-md),10px)] in-data-[slot=button-group]:rounded-lg [&_svg:not([class*=size-])]:size-3',
        'icon-sm': 'size-9 in-data-[slot=button-group]:rounded-lg',
        'icon-lg': 'size-11',
      },
    },
    defaultVariants: {
      variant: 'default',
      size: 'default',
    },
  },
)
export type ButtonVariants = VariantProps<typeof buttonVariants>
