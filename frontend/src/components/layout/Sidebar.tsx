import { NavLink } from "react-router-dom";
import {
  BarChart3,
  ClipboardList,
  LayoutDashboard,
  PlusCircle,
  ShieldCheck,
  Users,
  X,
} from "lucide-react";
import { cn, isAdmin } from "@/lib/utils";
import { useAuthStore } from "@/stores/auth";

interface SidebarProps {
  mobileOpen: boolean;
  onClose: () => void;
}

const navigation = [
  { to: "/", label: "Обзор", icon: LayoutDashboard, end: true },
  { to: "/requests", label: "Заявки", icon: ClipboardList },
  { to: "/requests/new", label: "Новая заявка", icon: PlusCircle },
  { to: "/analytics", label: "Аналитика", icon: BarChart3 },
];

export function Sidebar({ mobileOpen, onClose }: SidebarProps) {
  const user = useAuthStore((state) => state.user);
  const showUsers = user ? isAdmin(user.roles) : false;

  return (
    <>
      <div
        className={cn(
          "fixed inset-0 z-40 bg-slate-950/30 backdrop-blur-[2px] transition-opacity lg:hidden",
          mobileOpen ? "opacity-100" : "pointer-events-none opacity-0",
        )}
        onClick={onClose}
        aria-hidden
      />
      <aside
        className={cn(
          "fixed inset-y-0 left-0 z-50 flex w-[252px] flex-col border-r bg-card transition-transform duration-200 lg:static lg:z-auto lg:translate-x-0",
          mobileOpen ? "translate-x-0" : "-translate-x-full",
        )}
      >
        <div className="flex h-16 items-center gap-3 border-b px-5">
          <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-primary text-primary-foreground shadow-sm">
            <ShieldCheck className="h-5 w-5" />
          </div>
          <div className="min-w-0">
            <div className="text-sm font-semibold tracking-tight">AccessFlow</div>
            <div className="truncate text-[11px] text-muted-foreground">Access Management</div>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="focus-ring ml-auto rounded-md p-1 text-muted-foreground hover:bg-muted lg:hidden"
            aria-label="Закрыть меню"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <nav className="flex-1 space-y-1 overflow-y-auto px-3 py-4 scrollbar-thin">
          <div className="px-2 pb-2 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted-foreground">
            Рабочее пространство
          </div>
          {navigation.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              onClick={onClose}
              className={({ isActive }) =>
                cn(
                  "group flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors",
                  isActive
                    ? "bg-primary/10 text-primary"
                    : "text-muted-foreground hover:bg-muted hover:text-foreground",
                )
              }
            >
              <item.icon className="h-4 w-4" />
              {item.label}
            </NavLink>
          ))}
          {showUsers ? (
            <>
              <div className="px-2 pb-2 pt-6 text-[10px] font-semibold uppercase tracking-[0.12em] text-muted-foreground">
                Администрирование
              </div>
              <NavLink
                to="/users"
                onClick={onClose}
                className={({ isActive }) =>
                  cn(
                    "flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors",
                    isActive
                      ? "bg-primary/10 text-primary"
                      : "text-muted-foreground hover:bg-muted hover:text-foreground",
                  )
                }
              >
                <Users className="h-4 w-4" />
                Пользователи
              </NavLink>
            </>
          ) : null}
        </nav>

        <div className="p-3">
          <div className="rounded-xl border border-primary/15 bg-primary/[0.04] p-3">
            <div className="flex items-center gap-2 text-xs font-semibold text-primary">
              <ShieldCheck className="h-4 w-4" />
              ERPNext — источник истины
            </div>
            <p className="mt-1.5 text-[11px] leading-relaxed text-muted-foreground">
              Заявки и решения хранятся в ERPNext. Activepieces доставляет согласование в Telegram.
            </p>
          </div>
          <div className="px-2 pt-3 text-[10px] text-muted-foreground">v1.0.0 · internal</div>
        </div>
      </aside>
    </>
  );
}
