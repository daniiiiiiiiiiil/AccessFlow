import { clsx, type ClassValue } from "clsx";
import { format, formatDistanceToNow, parseISO } from "date-fns";
import { ru } from "date-fns/locale";
import { twMerge } from "tailwind-merge";
import type { RequestStatus } from "@/types";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

export function toNumber(value: number | string | undefined | null): number {
  if (value === undefined || value === null || value === "") return 0;
  const parsed = typeof value === "number" ? value : Number(value);
  return Number.isFinite(parsed) ? parsed : 0;
}

export function formatDate(value?: string): string {
  if (!value) return "—";
  try {
    return format(parseISO(value), "dd.MM.yyyy", { locale: ru });
  } catch {
    return value;
  }
}

export function formatDateTime(value?: string): string {
  if (!value) return "—";
  try {
    return format(parseISO(value), "dd.MM.yyyy, HH:mm", { locale: ru });
  } catch {
    return value;
  }
}

export function formatRelative(value?: string): string {
  if (!value) return "—";
  try {
    return formatDistanceToNow(parseISO(value), { addSuffix: true, locale: ru });
  } catch {
    return value;
  }
}

export function formatHours(value: number | string | undefined): string {
  const hours = toNumber(value);
  if (!hours) return "—";
  if (hours < 1) return `${Math.round(hours * 60)} мин`;
  if (hours < 24) return `${hours.toFixed(1)} ч`;
  return `${(hours / 24).toFixed(1)} дн`;
}

export function initials(name?: string): string {
  if (!name) return "?";
  return name
    .split(/[\s@._-]+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase())
    .join("");
}

export const statusMeta: Record<
  RequestStatus,
  { label: string; className: string; dot: string }
> = {
  Draft: {
    label: "Черновик",
    className: "border-slate-200 bg-slate-50 text-slate-600",
    dot: "bg-slate-400",
  },
  Pending: {
    label: "На согласовании",
    className: "border-amber-200 bg-amber-50 text-amber-700",
    dot: "bg-amber-500",
  },
  Approved: {
    label: "Согласована",
    className: "border-emerald-200 bg-emerald-50 text-emerald-700",
    dot: "bg-emerald-500",
  },
  Rejected: {
    label: "Отклонена",
    className: "border-rose-200 bg-rose-50 text-rose-700",
    dot: "bg-rose-500",
  },
};

export const statusChartColor: Record<string, string> = {
  Pending: "#d97706",
  Approved: "#059669",
  Rejected: "#e11d48",
  Draft: "#94a3b8",
};

export function statusLabel(status: string): string {
  return statusMeta[status as RequestStatus]?.label ?? status;
}

export const roleLabels: Record<string, string> = {
  "Access Requester": "Заявитель",
  "Access Approver": "Руководитель",
  "Access Admin": "Администратор",
  "Access Integration": "Интеграция",
  "System Manager": "System Manager",
  Administrator: "Administrator",
};

export function roleLabel(role: string): string {
  return roleLabels[role] ?? role;
}

export function isAdmin(roles: string[]): boolean {
  return roles.some((role) => ["Access Admin", "System Manager", "Administrator"].includes(role));
}

export function isApprover(roles: string[]): boolean {
  return roles.includes("Access Approver");
}

export function canCreate(roles: string[]): boolean {
  return roles.some((role) =>
    ["Access Requester", "Access Approver", "Access Admin", "System Manager", "Administrator"].includes(role),
  );
}

export function shortName(name?: string): string {
  if (!name) return "—";
  const [local] = name.split("@");
  const parts = local.split(/[._-]+/).filter(Boolean);
  if (parts.length >= 2) return `${capitalize(parts[0])} ${capitalize(parts[1][0])}.`;
  return capitalize(local);
}

function capitalize(value: string): string {
  return value ? value[0].toUpperCase() + value.slice(1) : value;
}
