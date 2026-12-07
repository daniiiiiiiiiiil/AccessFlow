import { useLocation, useNavigate } from "react-router-dom";
import { ChevronDown, ExternalLink, LogOut, Menu, ShieldCheck, UserRound } from "lucide-react";
import { toast } from "sonner";
import { api } from "@/lib/api";
import { cn, initials, roleLabel } from "@/lib/utils";
import { useAuthStore } from "@/stores/auth";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Button } from "@/components/ui/button";

interface TopbarProps {
  onMenuClick: () => void;
}

const titles: Record<string, { title: string; subtitle: string }> = {
  "/": { title: "Обзор", subtitle: "Состояние процесса согласования доступов" },
  "/requests": { title: "Заявки", subtitle: "Все заявки, доступные вашей роли" },
  "/requests/new": { title: "Новая заявка", subtitle: "Создание заявки на корпоративный доступ" },
  "/analytics": { title: "Аналитика", subtitle: "Нагрузка, сроки и распределение доступов" },
  "/users": { title: "Пользователи", subtitle: "Сотрудники, роли и привязка Telegram" },
};

export function Topbar({ onMenuClick }: TopbarProps) {
  const user = useAuthStore((state) => state.user);
  const clear = useAuthStore((state) => state.clear);
  const location = useLocation();
  const navigate = useNavigate();

  const detail = location.pathname.startsWith("/requests/") && location.pathname !== "/requests/new";
  const meta = detail
    ? { title: "Детали заявки", subtitle: "Полная история и результат согласования" }
    : titles[location.pathname] ?? { title: "AccessFlow", subtitle: "" };

  async function handleLogout() {
    await api.logout();
    clear();
    navigate("/login", { replace: true });
    toast.success("Вы вышли из системы");
  }

  return (
    <header className="sticky top-0 z-30 flex h-16 items-center gap-3 border-b bg-background/85 px-4 backdrop-blur-md sm:px-6">
      <Button
        variant="ghost"
        size="icon"
        className="lg:hidden"
        onClick={onMenuClick}
        aria-label="Открыть меню"
      >
        <Menu className="h-5 w-5" />
      </Button>
      <div className="min-w-0 flex-1">
        <h1 className="truncate text-[15px] font-semibold tracking-tight">{meta.title}</h1>
        <p className="hidden truncate text-xs text-muted-foreground sm:block">{meta.subtitle}</p>
      </div>

      <a
        href={import.meta.env.VITE_ERPNEXT_PUBLIC_URL ?? "http://localhost:8080"}
        target="_blank"
        rel="noreferrer"
        className="focus-ring hidden items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground sm:flex"
      >
        <ShieldCheck className="h-3.5 w-3.5 text-primary" />
        ERPNext
        <ExternalLink className="h-3 w-3" />
      </a>

      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button
            type="button"
            className="focus-ring flex items-center gap-2 rounded-full border bg-card p-1 pr-2 text-left transition-colors hover:bg-muted"
            aria-label="Меню пользователя"
          >
            <Avatar className="h-7 w-7">
              <AvatarFallback>{initials(user?.full_name ?? user?.name)}</AvatarFallback>
            </Avatar>
            <div className="hidden min-w-0 sm:block">
              <div className="max-w-[150px] truncate text-xs font-semibold">{user?.full_name ?? user?.name}</div>
              <div className="max-w-[150px] truncate text-[10px] text-muted-foreground">
                {user?.roles?.find((role) => role.startsWith("Access ")) ?? user?.roles?.[0] ?? ""}
              </div>
            </div>
            <ChevronDown className="hidden h-3.5 w-3.5 text-muted-foreground sm:block" />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-64">
          <DropdownMenuLabel className="font-normal">
            <div className="flex items-center gap-3 py-1">
              <Avatar className="h-10 w-10">
                <AvatarFallback>{initials(user?.full_name ?? user?.name)}</AvatarFallback>
              </Avatar>
              <div className="min-w-0">
                <div className="truncate text-sm font-semibold text-foreground">{user?.full_name ?? user?.name}</div>
                <div className="truncate text-xs text-muted-foreground">{user?.email}</div>
              </div>
            </div>
          </DropdownMenuLabel>
          <DropdownMenuSeparator />
          <div className="px-2 py-1.5">
            <div className="mb-1 flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-wide text-muted-foreground">
              <UserRound className="h-3 w-3" /> Роли
            </div>
            <div className="flex flex-wrap gap-1">
              {(user?.roles ?? []).slice(0, 4).map((role) => (
                <span key={role} className={cn("rounded-full border px-1.5 py-0.5 text-[10px] text-muted-foreground")}>
                  {roleLabel(role)}
                </span>
              ))}
            </div>
          </div>
          <DropdownMenuSeparator />
          <DropdownMenuItem onSelect={() => void handleLogout()} className="text-rose-600 focus:bg-rose-50 focus:text-rose-700">
            <LogOut className="h-4 w-4" />
            Выйти
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </header>
  );
}
