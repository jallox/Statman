import { cva, type VariantProps } from "class-variance-authority";
import { forwardRef, type ButtonHTMLAttributes } from "react";
import { cn } from "@/lib/utils";

const buttonVariants = cva(
  "inline-flex items-center justify-center gap-1.5 whitespace-nowrap border text-[13px] font-medium transition-colors disabled:pointer-events-none disabled:opacity-40 focus-visible:z-10",
  {
    variants: {
      variant: {
        primary: "border-sky-600 bg-sky-600 text-white hover:border-sky-700 hover:bg-sky-700",
        secondary: "border-slate-300 bg-white text-slate-700 hover:bg-slate-50",
        outline: "border-slate-300 bg-white text-slate-700 hover:border-slate-400 hover:bg-slate-50",
        ghost: "border-transparent bg-transparent text-slate-600 hover:bg-slate-100 hover:text-slate-900",
        danger: "border-rose-600 bg-rose-600 text-white hover:border-rose-700 hover:bg-rose-700",
        link: "border-transparent bg-transparent text-sky-700 underline underline-offset-4 hover:text-sky-900",
      },
      size: {
        sm: "h-7 px-2.5 text-xs",
        md: "h-8 px-3",
        lg: "h-9 px-4",
        icon: "size-8",
      },
    },
    defaultVariants: { variant: "primary", size: "md" },
  },
);

export type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> &
  VariantProps<typeof buttonVariants>;

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(
  ({ className, variant, size, type = "button", ...props }, ref) => (
    <button
      ref={ref}
      type={type}
      className={cn(buttonVariants({ variant, size }), className)}
      {...props}
    />
  ),
);
Button.displayName = "Button";

export { buttonVariants };
