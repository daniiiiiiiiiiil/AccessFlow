import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useParams } from "react-router-dom";
import {
  ArrowLeft,
  CalendarDays,
  CheckCircle2,
  Clock3,
  ExternalLink,
  FilePlus2,
  MessageSquare,
  RefreshCw,
  Send,
  ShieldCheck,
  UserRound,
  XCircle,
} from "lucide-react";
import { toast } from "sonner";
import { api, errorMessage } from "@/lib/api";
import { cn, formatDate, formatDateTime, formatRelative, statusMeta } from "@/lib/utils";
import type { HistoryEntry, RequestStatus } from "@/types";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { EmptyState, ErrorState, StatusBadge } from "@/components/common";

export default function RequestDetailPage() {
  const { id = "" } = useParams();
  const queryClient = useQueryClient();
  const query = useQuery({
    queryKey: ["request", id],
    queryFn: () => api.getRequest(id),
    enabled: Boolean(id),
  });
  const request = query.data;

  async function sync() {
    try {
      const result = await api.syncRequest(id);
      queryClient.setQueryData(["request", id], result.request);
      void queryClient.invalidateQueries({ queryKey: ["requests"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      toast.success(result.changed ? "Заявка обновлена из ERPNext" : "Изменений нет");
    } catch (error) {
      toast.error(errorMessage(error));
    }
  }

  if (query.isError) {
    return (
      <Card>
        <ErrorState message={errorMessage(query.error)} onRetry={() => void query.refetch()} />
      </Card>
    );
  }

  if (query.isLoading || !request) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-12 w-72" />
        <div className="grid gap-4 lg:grid-cols-[1.55fr_1fr]">
          <Skeleton className="h-[420px]" />
          <Skeleton className="h-[280px]" />
        </div>
      </div>
    );
  }

  const meta = statusMeta[request.status as RequestStatus] ?? statusMeta.Draft;

  return (
    <div>
      <div className="mb-5 flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <Link to="/requests" className="mb-2 inline-flex items-center gap-1.5 text-xs text-muted-foreground hover:text-foreground">
            <ArrowLeft className="h-3.5 w-3.5" /> Все заявки
          </Link>
          <div className="flex flex-wrap items-center gap-3">
            <h2 className="font-mono text-lg font-semibold tracking-tight sm:text-xl">{request.id}</h2>
            <StatusBadge status={request.status} />
          </div>
          <p className="mt-1 text-xs text-muted-foreground">
            Создана {formatDateTime(request.created_at)} · обновлена {formatRelative(request.last_synced_at)}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button variant="outline" size="sm" onClick={() => void sync()}>
            <RefreshCw className="h-3.5 w-3.5" />
            Синхронизировать
          </Button>
          <Button variant="outline" size="sm" asChild>
            <a
              href={`${import.meta.env.VITE_ERPNEXT_PUBLIC_URL ?? "http://localhost:8080"}/app/access-request/${encodeURIComponent(request.id)}`}
              target="_blank"
              rel="noreferrer"
            >
              <ExternalLink className="h-3.5 w-3.5" />
              ERPNext
            </a>
          </Button>
        </div>
      </div>

      <div className="grid gap-4 lg:grid-cols-[1.55fr_1fr]">
        <div className="space-y-4">
          <Card>
            <CardHeader>
              <CardTitle>Параметры заявки</CardTitle>
            </CardHeader>
            <CardContent className="space-y-5">
              <div className="grid gap-4 sm:grid-cols-2">
                <InfoBlock icon={<UserRound />} label="Сотрудник" value={request.employee_name || request.employee} hint={request.employee} />
                <InfoBlock icon={<UserRound />} label="Инициатор" value={request.requester_name || request.requester} hint={request.requester} />
                <InfoBlock
                  icon={<ShieldCheck />}
                  label="Согласующий"
                  value={request.approver_name || request.approver}
                  hint={request.telegram_linked ? "Telegram привязан" : "Telegram не привязан"}
                  hintClassName={request.telegram_linked ? "text-emerald-600" : "text-amber-600"}
                />
                <InfoBlock
                  icon={<CalendarDays />}
                  label="Срок доступа"
                  value={`${formatDate(request.start_date)} — ${formatDate(request.end_date)}`}
                  hint="запрошенный период"
                />
              </div>

              <div>
                <div className="mb-2 text-[10px] font-semibold uppercase tracking-[0.1em] text-muted-foreground">
                  Запрашиваемые сервисы
                </div>
                <div className="flex flex-wrap gap-1.5">
                  {request.services.map((service) => (
                    <span key={service.code} className="rounded-lg border bg-muted/30 px-2.5 py-1 text-xs font-medium">
                      {service.name}
                    </span>
                  ))}
                </div>
              </div>

              <div>
                <div className="mb-2 flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-[0.1em] text-muted-foreground">
                  <MessageSquare className="h-3 w-3" /> Причина запроса
                </div>
                <div className="rounded-lg border bg-muted/20 p-3 text-sm leading-relaxed">{request.reason}</div>
              </div>
            </CardContent>
          </Card>

          {request.status === "Pending" ? (
            <Card className={cn("border-amber-200/70 bg-amber-50/40")}>
              <CardContent className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between">
                <div className="flex items-start gap-3">
                  <div className="mt-0.5 flex h-8 w-8 items-center justify-center rounded-lg bg-amber-100 text-amber-700">
                    <Clock3 className="h-4 w-4" />
                  </div>
                  <div>
                    <div className="text-sm font-semibold">Ожидает решения руководителя</div>
                    <p className="mt-0.5 max-w-xl text-xs leading-relaxed text-muted-foreground">
                      Карточка согласования отправлена в Telegram. Решение принимается кнопкой Approve / Reject
                      назначенным руководителем; в интерфейсе AccessFlow кнопок согласования нет.
                    </p>
                  </div>
                </div>
                {request.telegram_message_id ? (
                  <span className="shrink-0 rounded-full border border-amber-200 bg-white/60 px-2.5 py-1 text-[10px] text-amber-700">
                    message #{request.telegram_message_id}
                  </span>
                ) : null}
              </CardContent>
            </Card>
          ) : null}

          {request.status === "Approved" || request.status === "Rejected" ? (
            <Card>
              <CardHeader>
                <CardTitle className="flex items-center gap-2">
                  {request.status === "Approved" ? (
                    <CheckCircle2 className="h-4 w-4 text-emerald-600" />
                  ) : (
                    <XCircle className="h-4 w-4 text-rose-600" />
                  )}
                  Решение руководителя
                </CardTitle>
              </CardHeader>
              <CardContent className="space-y-3">
                <div className="grid gap-3 sm:grid-cols-2">
                  <InfoBlock label="Решение" value={request.status === "Approved" ? "Согласовано" : "Отклонено"} hint={request.decision_source || "Telegram"} />
                  <InfoBlock label="Когда" value={formatDateTime(request.approved_at || request.rejected_at)} hint="зафиксировано в ERPNext" />
                </div>
                <div>
                  <div className="mb-1 text-[10px] font-semibold uppercase tracking-[0.1em] text-muted-foreground">Комментарий</div>
                  <div className="rounded-lg border bg-muted/20 p-3 text-sm">
                    {request.decision_comment || "Комментарий не указан"}
                  </div>
                </div>
              </CardContent>
            </Card>
          ) : null}

          <Card>
            <CardHeader>
              <CardTitle>История изменений</CardTitle>
              <p className="text-xs text-muted-foreground">Аудит решений и служебных действий</p>
            </CardHeader>
            <CardContent>
              {request.history?.length ? (
                <Timeline entries={request.history} />
              ) : (
                <EmptyState title="История пуста" description="Для этой заявки ещё нет записей." />
              )}
            </CardContent>
          </Card>
        </div>

        <div className="space-y-4">
          <Card>
            <CardHeader>
              <CardTitle>Состояние процесса</CardTitle>
            </CardHeader>
            <CardContent className="space-y-3">
              <div className="rounded-xl border p-3">
                <div className="flex items-center justify-between">
                  <span className="text-xs text-muted-foreground">Текущий статус</span>
                  <span className={cn("h-2 w-2 rounded-full", meta.dot)} />
                </div>
                <div className="mt-1 text-sm font-semibold">{meta.label}</div>
              </div>
              <ProcessItem done label="Заявка создана" hint={formatDateTime(request.created_at)} />
              <ProcessItem
                done={Boolean(request.notification_sent_at || request.telegram_message_id)}
                label="Уведомление в Telegram"
                hint={
                  request.notification_sent_at
                    ? formatDateTime(request.notification_sent_at)
                    : request.telegram_message_id
                      ? "сообщение отправлено"
                      : "ожидает отправки"
                }
              />
              <ProcessItem
                done={request.status === "Approved" || request.status === "Rejected"}
                label="Решение зафиксировано"
                hint={
                  request.status === "Approved"
                    ? formatDateTime(request.approved_at)
                    : request.status === "Rejected"
                      ? formatDateTime(request.rejected_at)
                      : "ожидает решения"
                }
              />
              <ProcessItem done={request.status !== "Pending"} label="История сохранена" hint="ERPNext audit trail" />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Идентификаторы</CardTitle>
            </CardHeader>
            <CardContent className="space-y-2 text-xs">
              <IdRow label="Request ID" value={request.id} />
              <IdRow label="ERPNext doc" value={request.request_id} />
              <IdRow label="Telegram message" value={request.telegram_message_id || "—"} />
              <IdRow label="Telegram chat" value={request.telegram_chat_id || "—"} />
              <IdRow label="Last synced" value={formatDateTime(request.last_synced_at)} />
            </CardContent>
          </Card>
        </div>
      </div>
    </div>
  );
}

function InfoBlock({
  icon,
  label,
  value,
  hint,
  hintClassName,
}: {
  icon?: React.ReactNode;
  label: string;
  value: string;
  hint?: string;
  hintClassName?: string;
}) {
  return (
    <div>
      <div className="flex items-center gap-1.5 text-[10px] font-semibold uppercase tracking-[0.1em] text-muted-foreground">
        {icon ? <span className="[&_svg]:h-3 [&_svg]:w-3">{icon}</span> : null}
        {label}
      </div>
      <div className="mt-1 text-sm font-medium">{value || "—"}</div>
      {hint ? <div className={cn("mt-0.5 text-[10px] text-muted-foreground", hintClassName)}>{hint}</div> : null}
    </div>
  );
}

function ProcessItem({ done, label, hint }: { done: boolean; label: string; hint: string }) {
  return (
    <div className="flex gap-2.5">
      <div
        className={cn(
          "mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full border",
          done ? "border-emerald-200 bg-emerald-50 text-emerald-600" : "border-border bg-muted text-muted-foreground",
        )}
      >
        {done ? <CheckCircle2 className="h-3 w-3" /> : <Clock3 className="h-3 w-3" />}
      </div>
      <div className="min-w-0">
        <div className="text-xs font-medium">{label}</div>
        <div className="text-[10px] text-muted-foreground">{hint}</div>
      </div>
    </div>
  );
}

function IdRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-start justify-between gap-3 border-b border-dashed pb-2 last:border-0 last:pb-0">
      <span className="text-muted-foreground">{label}</span>
      <span className="max-w-[190px] truncate font-mono text-[10px]">{value}</span>
    </div>
  );
}

function Timeline({ entries }: { entries: HistoryEntry[] }) {
  const sorted = [...entries].sort((a, b) => new Date(b.timestamp).getTime() - new Date(a.timestamp).getTime());
  return (
    <div className="space-y-4">
      {sorted.map((entry, index) => {
        const isDecision = ["Approved", "Rejected"].includes(entry.action);
        return (
          <div key={`${entry.timestamp}-${index}`} className="flex gap-3">
            <div className="relative flex w-7 shrink-0 justify-center">
              <div
                className={cn(
                  "z-10 flex h-7 w-7 items-center justify-center rounded-full border bg-card",
                  isDecision
                    ? entry.action === "Approved"
                      ? "border-emerald-200 text-emerald-600"
                      : "border-rose-200 text-rose-600"
                    : "border-border text-muted-foreground",
                )}
              >
                {entry.action === "Approved" ? (
                  <CheckCircle2 className="h-3.5 w-3.5" />
                ) : entry.action === "Rejected" ? (
                  <XCircle className="h-3.5 w-3.5" />
                ) : entry.action.toLowerCase().includes("notification") ? (
                  <Send className="h-3.5 w-3.5" />
                ) : entry.action.toLowerCase().includes("creat") ? (
                  <FilePlus2 className="h-3.5 w-3.5" />
                ) : (
                  <Clock3 className="h-3.5 w-3.5" />
                )}
              </div>
              {index < sorted.length - 1 ? <div className="absolute top-7 h-full w-px bg-border" /> : null}
            </div>
            <div className="min-w-0 flex-1 pb-1">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-xs font-semibold">{entry.action}</span>
                <span className="text-[10px] text-muted-foreground">{formatDateTime(entry.timestamp)}</span>
              </div>
              <div className="mt-0.5 text-[10px] text-muted-foreground">
                {entry.actor || "system"} · {entry.source || "ERPNext"}
              </div>
              {entry.comment ? <div className="mt-1 text-xs leading-relaxed text-muted-foreground">{entry.comment}</div> : null}
            </div>
          </div>
        );
      })}
    </div>
  );
}
