import { cva, type VariantProps } from "class-variance-authority";
import type { HTMLAttributes } from "react";
import { cn } from "@/lib/utils";

const badgeVariants = cva(
  "inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium",
  {
    variants: {
      variant: {
        neutral: "bg-slate-100 text-slate-700",
        success: "bg-emerald-50 text-emerald-700",
        warning: "bg-amber-50 text-amber-700",
        danger: "bg-rose-50 text-rose-700",
        info: "bg-sky-50 text-sky-700",
        outline: "border border-slate-300 text-slate-700",
      },
    },
    defaultVariants: {
      variant: "neutral",
    },
  },
);

export type BadgeProps = HTMLAttributes<HTMLSpanElement> & VariantProps<typeof badgeVariants>;

export function Badge({ className, variant, ...props }: BadgeProps) {
  return <span className={cn(badgeVariants({ variant }), className)} {...props} />;
}

const statusDot: Record<string, string> = {
  up: "bg-emerald-500",
  degraded: "bg-amber-500",
  down: "bg-rose-500",
  unknown: "bg-slate-400",
};

const statusVariant: Record<string, "success" | "warning" | "danger" | "neutral"> = {
  up: "success",
  degraded: "warning",
  down: "danger",
  unknown: "neutral",
};

export function StatusBadge({ status, label }: { status: string; label: string }) {
  return (
    <Badge variant={statusVariant[status] ?? "neutral"}>
      <span
        aria-hidden="true"
        className={cn("h-1.5 w-1.5 rounded-full", statusDot[status] ?? "bg-slate-400")}
      />
      {label}
    </Badge>
  );
}
