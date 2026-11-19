import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs));
}

export function formatDateTime(value: string | null | undefined, locale: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat(locale, {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(date);
}

export function formatDate(value: string | null | undefined, locale: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat(locale, { dateStyle: "medium" }).format(date);
}

export function formatNumber(value: number | null | undefined, locale: string): string {
  if (value === null || value === undefined || Number.isNaN(value)) return "—";
  return new Intl.NumberFormat(locale).format(value);
}

export function formatPercent(value: number | null | undefined, locale: string): string {
  if (value === null || value === undefined || Number.isNaN(value)) return "—";
  return `${new Intl.NumberFormat(locale, { maximumFractionDigits: 2 }).format(value)}%`;
}

export function formatLatency(value: number | null | undefined, locale: string): string {
  if (value === null || value === undefined) return "—";
  return `${formatNumber(value, locale)} ms`;
}

export function parseTags(input: string): string[] {
  const seen = new Set<string>();
  const tags: string[] = [];
  for (const raw of input.split(",")) {
    const tag = raw.trim();
    if (tag && !seen.has(tag)) {
      seen.add(tag);
      tags.push(tag);
    }
  }
  return tags;
}

export function joinTags(tags: string[] | null | undefined): string {
  return (tags ?? []).join(", ");
}

export function uptimeTone(pct: number, totalChecks: number): string {
  if (totalChecks === 0) return "bg-slate-200";
  if (pct >= 99.9) return "bg-emerald-500";
  if (pct >= 99) return "bg-emerald-400";
  if (pct >= 95) return "bg-amber-500";
  return "bg-rose-500";
}

export function uptimeTextTone(pct: number, totalChecks: number): string {
  if (totalChecks === 0) return "text-slate-500";
  if (pct >= 99) return "text-emerald-700";
  if (pct >= 95) return "text-amber-700";
  return "text-rose-700";
}

export function toIsoDate(value: Date): string {
  return value.toISOString();
}
