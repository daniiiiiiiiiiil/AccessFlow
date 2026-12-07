import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  Bar,
  BarChart,
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { Activity, Clock3, Layers3, ShieldCheck, TrendingUp } from "lucide-react";
import { api, errorMessage } from "@/lib/api";
import { formatHours, toNumber } from "@/lib/utils";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { ErrorState, KpiCard, PageHeader } from "@/components/common";

export default function AnalyticsPage() {
  const [days, setDays] = useState(30);
  const query = useQuery({ queryKey: ["analytics", days], queryFn: () => api.analytics(days) });
  const data = query.data;

  const trend = (data?.trend ?? []).map((point) => ({
    date: point.date.slice(5).replace("-", "."),
    created: toNumber(point.created),
    approved: toNumber(point.approved),
    rejected: toNumber(point.rejected),
  }));
  const services = (data?.by_service ?? []).map((item) => ({
    name: item.name || item.code,
    value: toNumber(item.count),
  }));

  return (
    <div>
      <PageHeader
        eyebrow="Analytics"
        title="Аналитика доступов"
        description="Сколько заявок приходит, какие сервисы востребованы и как быстро руководители принимают решения."
        actions={
          <select
            value={days}
            onChange={(event) => setDays(Number(event.target.value))}
            className="focus-ring h-9 rounded-lg border border-input bg-card px-2.5 text-xs"
            aria-label="Период аналитики"
          >
            <option value={7}>7 дней</option>
            <option value={30}>30 дней</option>
            <option value={90}>90 дней</option>
          </select>
        }
      />

      {query.isError ? (
        <Card>
          <ErrorState message={errorMessage(query.error)} onRetry={() => void query.refetch()} />
        </Card>
      ) : (
        <>
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
            <KpiCard
              label="Всего заявок"
              value={toNumber(data?.total)}
              hint={`за ${days} дней`}
              icon={<Layers3 className="h-4 w-4" />}
              loading={query.isLoading}
            />
            <KpiCard
              label="Среднее согласование"
              value={formatHours(data?.average_approval_hours)}
              hint="от создания до решения"
              icon={<Clock3 className="h-4 w-4" />}
              loading={query.isLoading}
            />
            <KpiCard
              label="Сервисов в спросе"
              value={services.length}
              hint="уникальных направлений"
              icon={<Activity className="h-4 w-4" />}
              loading={query.isLoading}
            />
            <KpiCard
              label="Руководителей"
              value={data?.by_approver?.length ?? 0}
              hint="принимали решения"
              icon={<ShieldCheck className="h-4 w-4" />}
              loading={query.isLoading}
            />
          </div>

          <div className="mt-3 grid gap-3 lg:grid-cols-[1.4fr_1fr]">
            <Card>
              <CardHeader className="flex-row items-center justify-between space-y-0">
                <div>
                  <CardTitle>Поток заявок</CardTitle>
                  <p className="mt-1 text-xs text-muted-foreground">Создание и решения по дням</p>
                </div>
                <TrendingUp className="h-4 w-4 text-primary" />
              </CardHeader>
              <CardContent>
                {query.isLoading ? (
                  <Skeleton className="h-[280px] w-full" />
                ) : (
                  <div className="h-[280px]">
                    <ResponsiveContainer width="100%" height="100%">
                      <LineChart data={trend} margin={{ top: 10, right: 8, left: -20, bottom: 0 }}>
                        <CartesianGrid vertical={false} stroke="#eef1f4" />
                        <XAxis dataKey="date" tickLine={false} axisLine={false} tick={{ fontSize: 10, fill: "#7b8794" }} />
                        <YAxis allowDecimals={false} tickLine={false} axisLine={false} tick={{ fontSize: 10, fill: "#7b8794" }} />
                        <Tooltip contentStyle={{ borderRadius: 10, border: "1px solid #e5e9ee", fontSize: 12 }} />
                        <Line type="monotone" dataKey="created" stroke="#0f766e" strokeWidth={2.5} dot={false} />
                        <Line type="monotone" dataKey="approved" stroke="#059669" strokeWidth={2} dot={false} />
                        <Line type="monotone" dataKey="rejected" stroke="#e11d48" strokeWidth={1.5} dot={false} />
                      </LineChart>
                    </ResponsiveContainer>
                  </div>
                )}
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle>Востребованные сервисы</CardTitle>
                <p className="mt-1 text-xs text-muted-foreground">Количество заявок по сервисам</p>
              </CardHeader>
              <CardContent>
                {query.isLoading ? (
                  <Skeleton className="h-[280px] w-full" />
                ) : services.length === 0 ? (
                  <div className="flex h-[280px] items-center justify-center text-xs text-muted-foreground">Нет данных</div>
                ) : (
                  <div className="h-[280px]">
                    <ResponsiveContainer width="100%" height="100%">
                      <BarChart data={services} layout="vertical" margin={{ top: 4, right: 12, left: 8, bottom: 0 }}>
                        <CartesianGrid horizontal={false} stroke="#eef1f4" />
                        <XAxis type="number" allowDecimals={false} tickLine={false} axisLine={false} tick={{ fontSize: 10, fill: "#7b8794" }} />
                        <YAxis dataKey="name" type="category" width={92} tickLine={false} axisLine={false} tick={{ fontSize: 10, fill: "#475569" }} />
                        <Tooltip contentStyle={{ borderRadius: 10, border: "1px solid #e5e9ee", fontSize: 12 }} />
                        <Bar dataKey="value" fill="#0f766e" radius={[0, 5, 5, 0]} barSize={16} />
                      </BarChart>
                    </ResponsiveContainer>
                  </div>
                )}
              </CardContent>
            </Card>
          </div>

          <Card className="mt-3">
            <CardHeader>
              <CardTitle>Эффективность руководителей</CardTitle>
              <p className="mt-1 text-xs text-muted-foreground">Количество решений и среднее время согласования</p>
            </CardHeader>
            <CardContent>
              {query.isLoading ? (
                <Skeleton className="h-36 w-full" />
              ) : !data?.by_approver?.length ? (
                <div className="py-10 text-center text-xs text-muted-foreground">Пока нет решений</div>
              ) : (
                <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                  {data.by_approver.map((approver) => (
                    <div key={approver.approver} className="flex items-center gap-3 rounded-lg border bg-muted/20 p-3">
                      <div className="flex h-9 w-9 items-center justify-center rounded-full bg-primary/10 text-xs font-semibold text-primary">
                        {(approver.approver_name || approver.approver).slice(0, 2).toUpperCase()}
                      </div>
                      <div className="min-w-0 flex-1">
                        <div className="truncate text-xs font-semibold">{approver.approver_name || approver.approver}</div>
                        <div className="text-[10px] text-muted-foreground">
                          {toNumber(approver.count)} решений · {formatHours(approver.average_hours)}
                        </div>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </CardContent>
          </Card>
        </>
      )}
    </div>
  );
}
