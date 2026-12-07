import { useMemo } from "react";
import { Link } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Area,
  AreaChart,
  CartesianGrid,
  Cell,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import {
  ArrowRight,
  CheckCircle2,
  Clock3,
  ClipboardList,
  RefreshCw,
  Send,
  ShieldCheck,
  XCircle,
} from "lucide-react";
import { toast } from "sonner";
import { api, errorMessage } from "@/lib/api";
import { cn, formatRelative, isAdmin, statusChartColor, statusLabel, toNumber } from "@/lib/utils";
import { useAuthStore } from "@/stores/auth";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { ErrorState, KpiCard, PageHeader, RequestMiniCard } from "@/components/common";

export default function DashboardPage() {
  const user = useAuthStore((state) => state.user);
  const queryClient = useQueryClient();
  const statsQuery = useQuery({ queryKey: ["dashboard"], queryFn: () => api.dashboard() });
  const recentQuery = useQuery({
    queryKey: ["requests", "recent"],
    queryFn: () => api.listRequests({ page: 1, page_size: 5, sort_by: "created_at", sort_dir: "desc" }),
  });

  const syncMutation = useMutation({
    mutationFn: () => api.syncAll(),
    onSuccess: (result) => {
      toast.success(`Синхронизация завершена: загружено ${result.fetched}, обновлено ${result.updated}`);
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["requests"] });
    },
    onError: (error) => toast.error(errorMessage(error)),
  });

  const stats = statsQuery.data;
  const chartData = useMemo(
    () =>
      (stats?.trend ?? []).map((point) => ({
        date: point.date.slice(5).replace("-", "."),
        created: toNumber(point.created),
        approved: toNumber(point.approved),
        rejected: toNumber(point.rejected),
      })),
    [stats?.trend],
  );

  const pieData = useMemo(
    () =>
      (stats?.by_status ?? [])
        .filter((item) => toNumber(item.count) > 0)
        .map((item) => ({ name: statusLabel(item.status), value: toNumber(item.count), color: statusChartColor[item.status] })),
    [stats?.by_status],
  );

  return (
    <div>
      <PageHeader
        eyebrow="Control room"
        title={`Добрый день, ${user?.full_name?.split(" ")[0] ?? "коллега"}`}
        description="Краткая картина по заявкам на доступы и решениям руководителей."
        actions={
          <>
            <div className="hidden items-center gap-1.5 rounded-lg border bg-card px-3 py-1.5 text-[11px] text-muted-foreground sm:flex">
              <Clock3 className="h-3.5 w-3.5 text-primary" />
              Обновлено {stats?.last_synced_at ? formatRelative(stats.last_synced_at) : "—"}
            </div>
            {user && isAdmin(user.roles) ? (
              <Button
                variant="outline"
                size="sm"
                onClick={() => syncMutation.mutate()}
                disabled={syncMutation.isPending}
              >
                <RefreshCw className={cn("h-3.5 w-3.5", syncMutation.isPending && "animate-spin")} />
                Синхронизировать
              </Button>
            ) : null}
            <Button size="sm" asChild>
              <Link to="/requests/new">
                Новая заявка
                <ArrowRight className="h-3.5 w-3.5" />
              </Link>
            </Button>
          </>
        }
      />

      {statsQuery.isError ? (
        <Card>
          <ErrorState message={errorMessage(statsQuery.error)} onRetry={() => void statsQuery.refetch()} />
        </Card>
      ) : (
        <>
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
            <KpiCard
              label="Всего заявок"
              value={toNumber(stats?.total)}
              hint="за всё время"
              icon={<ClipboardList className="h-4 w-4" />}
              loading={statsQuery.isLoading}
            />
            <KpiCard
              label="На согласовании"
              value={toNumber(stats?.pending)}
              hint="ожидают решения"
              icon={<Clock3 className="h-4 w-4" />}
              accent="warning"
              loading={statsQuery.isLoading}
            />
            <KpiCard
              label="Согласовано"
              value={toNumber(stats?.approved)}
              hint="положительных решений"
              icon={<CheckCircle2 className="h-4 w-4" />}
              accent="success"
              loading={statsQuery.isLoading}
            />
            <KpiCard
              label="Отклонено"
              value={toNumber(stats?.rejected)}
              hint="отрицательных решений"
              icon={<XCircle className="h-4 w-4" />}
              accent="destructive"
              loading={statsQuery.isLoading}
            />
          </div>

          <div className="mt-3 grid gap-3 lg:grid-cols-[1.55fr_1fr]">
            <Card>
              <CardHeader className="flex-row items-center justify-between space-y-0">
                <div>
                  <CardTitle>Динамика заявок</CardTitle>
                  <p className="mt-1 text-xs text-muted-foreground">Создано и решено за последние 14 дней</p>
                </div>
                <div className="hidden items-center gap-3 text-[10px] text-muted-foreground sm:flex">
                  <LegendDot color="#0f766e" label="Создано" />
                  <LegendDot color="#059669" label="Согласовано" />
                  <LegendDot color="#e11d48" label="Отклонено" />
                </div>
              </CardHeader>
              <CardContent>
                {statsQuery.isLoading ? (
                  <Skeleton className="h-[260px] w-full" />
                ) : (
                  <div className="h-[260px] w-full">
                    <ResponsiveContainer width="100%" height="100%">
                      <AreaChart data={chartData} margin={{ top: 8, right: 4, left: -20, bottom: 0 }}>
                        <defs>
                          <linearGradient id="created" x1="0" y1="0" x2="0" y2="1">
                            <stop offset="5%" stopColor="#0f766e" stopOpacity={0.22} />
                            <stop offset="95%" stopColor="#0f766e" stopOpacity={0} />
                          </linearGradient>
                          <linearGradient id="approved" x1="0" y1="0" x2="0" y2="1">
                            <stop offset="5%" stopColor="#059669" stopOpacity={0.14} />
                            <stop offset="95%" stopColor="#059669" stopOpacity={0} />
                          </linearGradient>
                        </defs>
                        <CartesianGrid vertical={false} stroke="#eef1f4" />
                        <XAxis dataKey="date" tickLine={false} axisLine={false} tick={{ fontSize: 10, fill: "#7b8794" }} />
                        <YAxis allowDecimals={false} tickLine={false} axisLine={false} tick={{ fontSize: 10, fill: "#7b8794" }} />
                        <Tooltip
                          contentStyle={{ borderRadius: 10, border: "1px solid #e5e9ee", fontSize: 12 }}
                          labelStyle={{ color: "#334155" }}
                        />
                        <Area type="monotone" dataKey="created" stroke="#0f766e" strokeWidth={2} fill="url(#created)" />
                        <Area type="monotone" dataKey="approved" stroke="#059669" strokeWidth={2} fill="url(#approved)" />
                        <Area type="monotone" dataKey="rejected" stroke="#e11d48" strokeWidth={1.5} fill="transparent" />
                      </AreaChart>
                    </ResponsiveContainer>
                  </div>
                )}
              </CardContent>
            </Card>

            <Card>
              <CardHeader className="flex-row items-center justify-between space-y-0">
                <div>
                  <CardTitle>Статусы</CardTitle>
                  <p className="mt-1 text-xs text-muted-foreground">Распределение заявок</p>
                </div>
                <div className="rounded-lg bg-primary/10 px-2.5 py-1 text-[11px] font-medium text-primary">
                  {toNumber(stats?.total)} всего
                </div>
              </CardHeader>
              <CardContent>
                {statsQuery.isLoading ? (
                  <Skeleton className="h-[210px] w-full" />
                ) : pieData.length === 0 ? (
                  <div className="flex h-[210px] items-center justify-center text-xs text-muted-foreground">
                    Пока нет заявок
                  </div>
                ) : (
                  <>
                    <div className="relative h-[180px]">
                      <ResponsiveContainer width="100%" height="100%">
                        <PieChart>
                          <Pie data={pieData} dataKey="value" nameKey="name" innerRadius={54} outerRadius={76} paddingAngle={3} strokeWidth={0}>
                            {pieData.map((entry) => (
                              <Cell key={entry.name} fill={entry.color} />
                            ))}
                          </Pie>
                          <Tooltip contentStyle={{ borderRadius: 10, border: "1px solid #e5e9ee", fontSize: 12 }} />
                        </PieChart>
                      </ResponsiveContainer>
                      <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center">
                        <div className="text-2xl font-semibold">{toNumber(stats?.pending)}</div>
                        <div className="text-[10px] uppercase tracking-wide text-muted-foreground">в работе</div>
                      </div>
                    </div>
                    <div className="mt-2 grid grid-cols-2 gap-1.5">
                      {pieData.map((entry) => (
                        <div key={entry.name} className="flex items-center gap-1.5 rounded-md bg-muted/40 px-2 py-1.5 text-[10px]">
                          <span className="h-1.5 w-1.5 rounded-full" style={{ background: entry.color }} />
                          <span className="truncate text-muted-foreground">{entry.name}</span>
                          <span className="ml-auto font-semibold">{entry.value}</span>
                        </div>
                      ))}
                    </div>
                  </>
                )}
              </CardContent>
            </Card>
          </div>

          <div className="mt-3 grid gap-3 lg:grid-cols-[1.55fr_1fr]">
            <Card>
              <CardHeader className="flex-row items-center justify-between space-y-0">
                <div>
                  <CardTitle>Последние заявки</CardTitle>
                  <p className="mt-1 text-xs text-muted-foreground">Свежие заявки в контуре</p>
                </div>
                <Button variant="ghost" size="sm" asChild>
                  <Link to="/requests">
                    Все заявки <ArrowRight className="h-3.5 w-3.5" />
                  </Link>
                </Button>
              </CardHeader>
              <CardContent className="pt-1">
                {recentQuery.isLoading ? (
                  <div className="space-y-2">
                    {Array.from({ length: 4 }).map((_, index) => (
                      <Skeleton key={index} className="h-12 w-full" />
                    ))}
                  </div>
                ) : recentQuery.data?.requests?.length ? (
                  <div className="-mx-2 space-y-0.5">
                    {recentQuery.data.requests.map((request) => (
                      <RequestMiniCard key={request.id} request={request} />
                    ))}
                  </div>
                ) : (
                  <div className="px-2 py-10 text-center text-xs text-muted-foreground">
                    Заявок пока нет. Создайте первую заявку на доступ.
                  </div>
                )}
              </CardContent>
            </Card>

            <Card className="bg-gradient-to-br from-primary/[0.055] via-card to-card">
              <CardHeader>
                <CardTitle className="flex items-center gap-2">
                  <ShieldCheck className="h-4 w-4 text-primary" />
                  Как работает процесс
                </CardTitle>
                <p className="mt-1 text-xs text-muted-foreground">Четыре шага, одно решение</p>
              </CardHeader>
              <CardContent>
                <div className="space-y-3">
                  {[
                    ["Заявка", "Инициатор создаёт заявку и выбирает руководителя"],
                    ["ERPNext", "Заявка получает статус Pending и уходит в webhook"],
                    ["Telegram", "Руководитель нажимает Approve или Reject"],
                    ["История", "Решение возвращается в ERPNext и фиксируется"],
                  ].map(([title, text], index) => (
                    <div key={title} className="flex gap-3">
                      <div className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full border border-primary/20 bg-card text-[10px] font-semibold text-primary">
                        {index + 1}
                      </div>
                      <div>
                        <div className="text-xs font-semibold">{title}</div>
                        <div className="text-[11px] leading-relaxed text-muted-foreground">{text}</div>
                      </div>
                    </div>
                  ))}
                </div>
                <div className="mt-4 rounded-lg border border-primary/15 bg-card/70 p-2.5">
                  <div className="flex items-center gap-2 text-[11px] text-muted-foreground">
                    <Send className="h-3.5 w-3.5 text-primary" />
                    Среднее время согласования
                  </div>
                  <div className="mt-1 text-lg font-semibold text-foreground">
                    {statsQuery.isLoading ? <Skeleton className="h-6 w-16" /> : formatAverage(stats?.average_approval_hours)}
                  </div>
                </div>
              </CardContent>
            </Card>
          </div>
        </>
      )}
    </div>
  );
}

function LegendDot({ color, label }: { color: string; label: string }) {
  return (
    <span className="flex items-center gap-1">
      <span className="h-1.5 w-1.5 rounded-full" style={{ background: color }} />
      {label}
    </span>
  );
}

function formatAverage(value?: number): string {
  if (!value) return "—";
  if (value < 1) return `${Math.round(value * 60)} мин`;
  if (value < 24) return `${value.toFixed(1)} ч`;
  return `${(value / 24).toFixed(1)} дн`;
}
