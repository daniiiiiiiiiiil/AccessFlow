import { useMemo, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { AlertTriangle, ArrowLeft, CalendarDays, Check, Send, ShieldCheck, Users } from "lucide-react";
import { toast } from "sonner";
import { api, errorMessage, newIdempotencyKey } from "@/lib/api";
import { canCreate, cn, formatDate, isAdmin } from "@/lib/utils";
import { useAuthStore } from "@/stores/auth";
import type { Service, User } from "@/types";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { Skeleton } from "@/components/ui/skeleton";
import { ErrorState, PageHeader } from "@/components/common";

function addDays(days: number): string {
  const date = new Date();
  date.setDate(date.getDate() + days);
  return date.toISOString().slice(0, 10);
}

const schema = z
  .object({
    employee: z.string().min(1, "Выберите сотрудника"),
    approver: z.string().min(1, "Выберите руководителя"),
    services: z.array(z.string()).min(1, "Выберите хотя бы один сервис"),
    reason: z
      .string()
      .trim()
      .min(10, "Опишите причину — минимум 10 символов")
      .max(2000, "Причина слишком длинная"),
    start_date: z.string().min(1, "Укажите дату начала"),
    end_date: z.string().min(1, "Укажите дату окончания"),
  })
  .refine((values) => values.end_date >= values.start_date, {
    path: ["end_date"],
    message: "Дата окончания не может быть раньше даты начала",
  });

type FormValues = z.infer<typeof schema>;

export default function CreateRequestPage() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const currentUser = useAuthStore((state) => state.user);
  const [idempotencyKey] = useState(() => newIdempotencyKey());
  const [services, setServices] = useState<string[]>([]);

  const usersQuery = useQuery({ queryKey: ["directory-users", "form"], queryFn: () => api.directoryUsers() });
  const servicesQuery = useQuery({ queryKey: ["services"], queryFn: () => api.services() });

  const {
    register,
    handleSubmit,
    setValue,
    watch,
    formState: { errors, isSubmitting },
  } = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: {
      employee: currentUser?.name ?? "",
      approver: "",
      services: [],
      reason: "",
      start_date: addDays(1),
      end_date: addDays(30),
    },
  });

  const employee = watch("employee");
  const approver = watch("approver");
  const reason = watch("reason");
  const startDate = watch("start_date");
  const endDate = watch("end_date");

  const users = usersQuery.data?.users ?? [];
  const activeServices = (servicesQuery.data?.services ?? []).filter((service) => service.active);
  const approvers = useMemo(
    () =>
      users.filter((user) =>
        user.roles.some((role) => ["Access Approver", "Access Admin", "System Manager", "Administrator"].includes(role)),
      ),
    [users],
  );

  const mutation = useMutation({
    mutationFn: (values: FormValues) => api.createRequest(values, idempotencyKey),
    onSuccess: (response) => {
      void queryClient.invalidateQueries({ queryKey: ["requests"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      if (!response.telegram_linked) {
        toast.warning("Заявка создана, но у руководителя не привязан Telegram — уведомление не уйдёт.");
      } else {
        toast.success("Заявка создана и отправлена руководителю");
      }
      navigate(`/requests/${encodeURIComponent(response.request.id)}`);
    },
    onError: (error) => toast.error(errorMessage(error)),
  });

  function toggleService(service: Service) {
    setServices((current) => {
      const next = current.includes(service.code)
        ? current.filter((code) => code !== service.code)
        : [...current, service.code];
      setValue("services", next, { shouldValidate: true, shouldDirty: true });
      return next;
    });
  }

  const onSubmit = (values: FormValues) => {
    if (values.approver === currentUser?.name) {
      toast.error("Инициатор не может быть согласующим — выберите другого руководителя.");
      return;
    }
    mutation.mutate(values);
  };

  if (!currentUser || !canCreate(currentUser.roles)) {
    return (
      <Card>
        <ErrorState message="Ваша роль не позволяет создавать заявки. Обратитесь к администратору AccessFlow." />
      </Card>
    );
  }

  return (
    <div>
      <PageHeader
        eyebrow="New request"
        title="Новая заявка на доступ"
        description="Заявка будет создана в ERPNext со статусом Pending и отправлена руководителю в Telegram."
        actions={
          <Button variant="outline" size="sm" asChild>
            <Link to="/requests">
              <ArrowLeft className="h-3.5 w-3.5" />
              К списку
            </Link>
          </Button>
        }
      />

      <form onSubmit={handleSubmit(onSubmit)} className="grid gap-4 lg:grid-cols-[1.55fr_1fr]">
        <div className="space-y-4">
          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2">
                <Users className="h-4 w-4 text-primary" />
                Кому и кто согласует
              </CardTitle>
              <p className="text-xs text-muted-foreground">Сотрудник получает доступы, руководитель принимает решение.</p>
            </CardHeader>
            <CardContent className="grid gap-4 sm:grid-cols-2">
              {usersQuery.isError ? (
                <div className="sm:col-span-2">
                  <ErrorState message={errorMessage(usersQuery.error)} onRetry={() => void usersQuery.refetch()} />
                </div>
              ) : usersQuery.isLoading ? (
                <>
                  <Skeleton className="h-16" />
                  <Skeleton className="h-16" />
                </>
              ) : (
                <>
                  <div className="space-y-1.5">
                    <Label htmlFor="employee">Сотрудник</Label>
                    <select
                      id="employee"
                      className="focus-ring h-10 w-full rounded-lg border border-input bg-card px-3 text-sm"
                      {...register("employee")}
                    >
                      <option value="">Выберите сотрудника</option>
                      {users.map((user) => (
                        <option key={user.name} value={user.name}>
                          {user.full_name || user.name}
                          {user.email ? ` · ${user.email}` : ""}
                        </option>
                      ))}
                    </select>
                    {errors.employee ? <p className="text-xs text-rose-600">{errors.employee.message}</p> : null}
                  </div>
                  <div className="space-y-1.5">
                    <Label htmlFor="approver">Руководитель</Label>
                    <select
                      id="approver"
                      className="focus-ring h-10 w-full rounded-lg border border-input bg-card px-3 text-sm"
                      {...register("approver")}
                    >
                      <option value="">Выберите руководителя</option>
                      {approvers.map((user) => (
                        <option key={user.name} value={user.name} disabled={user.name === currentUser.name}>
                          {user.full_name || user.name}
                          {user.telegram_linked ? " · Telegram ✓" : " · Telegram не привязан"}
                        </option>
                      ))}
                    </select>
                    {errors.approver ? <p className="text-xs text-rose-600">{errors.approver.message}</p> : null}
                    {approver && approver === currentUser.name ? (
                      <p className="flex items-center gap-1 text-xs text-amber-700">
                        <AlertTriangle className="h-3 w-3" /> Нельзя согласовать собственную заявку
                      </p>
                    ) : null}
                  </div>
                </>
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader className="flex-row items-center justify-between space-y-0">
              <div>
                <CardTitle>Запрашиваемые сервисы</CardTitle>
                <p className="mt-1 text-xs text-muted-foreground">Можно выбрать несколько систем.</p>
              </div>
              <span className="rounded-full bg-primary/10 px-2.5 py-1 text-[11px] font-medium text-primary">
                {services.length} выбрано
              </span>
            </CardHeader>
            <CardContent>
              {servicesQuery.isError ? (
                <ErrorState message={errorMessage(servicesQuery.error)} onRetry={() => void servicesQuery.refetch()} />
              ) : servicesQuery.isLoading ? (
                <div className="grid gap-2 sm:grid-cols-2">
                  {Array.from({ length: 6 }).map((_, index) => (
                    <Skeleton key={index} className="h-16" />
                  ))}
                </div>
              ) : activeServices.length === 0 ? (
                <div className="rounded-lg border border-dashed p-6 text-center text-xs text-muted-foreground">
                  Каталог сервисов пуст. Администратор может синхронизировать справочник из ERPNext.
                </div>
              ) : (
                <div className="grid gap-2 sm:grid-cols-2">
                  {activeServices.map((service) => {
                    const selected = services.includes(service.code);
                    return (
                      <button
                        key={service.code}
                        type="button"
                        onClick={() => toggleService(service)}
                        className={cn(
                          "focus-ring flex items-start gap-3 rounded-lg border p-3 text-left transition-all",
                          selected
                            ? "border-primary/40 bg-primary/[0.045] shadow-sm"
                            : "bg-card hover:border-primary/25 hover:bg-muted/30",
                        )}
                      >
                        <span
                          className={cn(
                            "mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded border",
                            selected ? "border-primary bg-primary text-primary-foreground" : "border-input bg-card",
                          )}
                        >
                          {selected ? <Check className="h-3 w-3" /> : null}
                        </span>
                        <span className="min-w-0">
                          <span className="block text-xs font-semibold">{service.name}</span>
                          <span className="mt-0.5 block text-[10px] text-muted-foreground">
                            {service.category || "Сервис"} · {service.code}
                          </span>
                        </span>
                      </button>
                    );
                  })}
                </div>
              )}
              {errors.services ? <p className="mt-2 text-xs text-rose-600">{errors.services.message}</p> : null}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2">
                <CalendarDays className="h-4 w-4 text-primary" />
                Срок и обоснование
              </CardTitle>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="grid gap-4 sm:grid-cols-2">
                <div className="space-y-1.5">
                  <Label htmlFor="start_date">Дата начала</Label>
                  <Input id="start_date" type="date" {...register("start_date")} />
                  {errors.start_date ? <p className="text-xs text-rose-600">{errors.start_date.message}</p> : null}
                </div>
                <div className="space-y-1.5">
                  <Label htmlFor="end_date">Дата окончания</Label>
                  <Input id="end_date" type="date" {...register("end_date")} />
                  {errors.end_date ? <p className="text-xs text-rose-600">{errors.end_date.message}</p> : null}
                </div>
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="reason">Причина запроса</Label>
                <Textarea
                  id="reason"
                  placeholder="Например: сотрудник выходит на проект и ему нужны Jira и GitLab для работы с задачами и репозиториями."
                  className="min-h-[120px]"
                  {...register("reason")}
                />
                <div className="flex items-center justify-between">
                  {errors.reason ? <p className="text-xs text-rose-600">{errors.reason.message}</p> : <span />}
                  <span className="text-[10px] text-muted-foreground">{reason.length}/2000</span>
                </div>
              </div>
            </CardContent>
          </Card>
        </div>

        <div className="space-y-4">
          <Card className="sticky top-20">
            <CardHeader>
              <CardTitle>Сводка заявки</CardTitle>
              <p className="text-xs text-muted-foreground">Проверьте перед отправкой</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <div className="rounded-lg border bg-muted/30 p-3">
                <div className="text-[10px] font-semibold uppercase tracking-wide text-muted-foreground">Сотрудник</div>
                <div className="mt-1 text-sm font-medium">{findName(users, employee) || "Не выбран"}</div>
              </div>
              <div className="rounded-lg border bg-muted/30 p-3">
                <div className="text-[10px] font-semibold uppercase tracking-wide text-muted-foreground">Согласующий</div>
                <div className="mt-1 text-sm font-medium">{findName(users, approver) || "Не выбран"}</div>
                <div className="mt-0.5 text-[10px] text-muted-foreground">
                  {approver ? (findUser(users, approver)?.telegram_linked ? "Получит карточку в Telegram" : "Telegram не привязан") : "—"}
                </div>
              </div>
              <div className="rounded-lg border bg-muted/30 p-3">
                <div className="text-[10px] font-semibold uppercase tracking-wide text-muted-foreground">Сервисы</div>
                <div className="mt-1 flex flex-wrap gap-1">
                  {services.length === 0 ? (
                    <span className="text-xs text-muted-foreground">Не выбраны</span>
                  ) : (
                    services.map((code) => {
                      const service = activeServices.find((item) => item.code === code);
                      return (
                        <span key={code} className="rounded-md bg-card px-1.5 py-0.5 text-[10px] font-medium shadow-sm ring-1 ring-border">
                          {service?.name ?? code}
                        </span>
                      );
                    })
                  )}
                </div>
              </div>
              <div className="rounded-lg border bg-muted/30 p-3">
                <div className="text-[10px] font-semibold uppercase tracking-wide text-muted-foreground">Срок</div>
                <div className="mt-1 text-xs">
                  {startDate ? formatDate(startDate) : "—"} — {endDate ? formatDate(endDate) : "—"}
                </div>
              </div>

              <div className="rounded-lg border border-primary/15 bg-primary/[0.04] p-3 text-[11px] leading-relaxed text-muted-foreground">
                <div className="mb-1 flex items-center gap-1.5 font-semibold text-primary">
                  <ShieldCheck className="h-3.5 w-3.5" /> Что произойдёт дальше
                </div>
                Заявка появится в ERPNext со статусом Pending. Activepieces отправит руководителю карточку с кнопками
                Approve / Reject. Решение вернётся в эту же заявку.
              </div>

              <Button type="submit" className="h-10 w-full" disabled={isSubmitting || mutation.isPending || activeServices.length === 0}>
                <Send className="h-4 w-4" />
                {isSubmitting || mutation.isPending ? "Создаём..." : "Отправить на согласование"}
              </Button>
              <p className="text-center text-[10px] text-muted-foreground">
                Заявка создаётся в ERPNext — источнике истины.
              </p>
            </CardContent>
          </Card>

          {isAdmin(currentUser.roles) && servicesQuery.data?.services?.length === 0 ? (
            <Card>
              <CardContent className="p-4 text-xs text-muted-foreground">
                Справочник сервисов пуст. Выполните синхронизацию на странице заявок.
              </CardContent>
            </Card>
          ) : null}
        </div>
      </form>
    </div>
  );
}

function findUser(users: User[], name: string): User | undefined {
  return users.find((user) => user.name === name);
}

function findName(users: User[], name: string): string {
  const user = findUser(users, name);
  return user?.full_name || user?.name || "";
}
