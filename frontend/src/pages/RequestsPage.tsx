import { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowDownUp, ChevronRight, Plus, RefreshCw, Search, SlidersHorizontal } from "lucide-react";
import { toast } from "sonner";
import { api, errorMessage } from "@/lib/api";
import { cn, formatDate, isAdmin, toNumber } from "@/lib/utils";
import { useAuthStore } from "@/stores/auth";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import {
  EmptyState,
  ErrorState,
  PageHeader,
  Pagination,
  ServiceTags,
  StatusBadge,
  TableSkeleton,
} from "@/components/common";

const statusFilters = [
  { value: "", label: "Все" },
  { value: "Pending", label: "На согласовании" },
  { value: "Approved", label: "Согласованы" },
  { value: "Rejected", label: "Отклонены" },
];

export default function RequestsPage() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const user = useAuthStore((state) => state.user);
  const [status, setStatus] = useState("");
  const [search, setSearch] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [page, setPage] = useState(1);
  const [sortBy, setSortBy] = useState("created_at");
  const [sortDir, setSortDir] = useState("desc");
  const pageSize = 12;

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setDebouncedSearch(search.trim());
      setPage(1);
    }, 350);
    return () => window.clearTimeout(timer);
  }, [search]);

  useEffect(() => {
    setPage(1);
  }, [status, sortBy, sortDir]);

  const query = useQuery({
    queryKey: ["requests", { status, search: debouncedSearch, page, sortBy, sortDir }],
    queryFn: () =>
      api.listRequests({
        status: status || undefined,
        search: debouncedSearch || undefined,
        page,
        page_size: pageSize,
        sort_by: sortBy,
        sort_dir: sortDir,
      }),
    placeholderData: keepPreviousData,
  });

  const syncMutation = useMutation({
    mutationFn: () => api.syncAll(),
    onSuccess: (result) => {
      toast.success(`Загружено ${result.fetched}, обновлено ${result.updated}`);
      void queryClient.invalidateQueries({ queryKey: ["requests"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
    },
    onError: (error) => toast.error(errorMessage(error)),
  });

  return (
    <div>
      <PageHeader
        eyebrow="Request register"
        title="Заявки на доступы"
        description="Все заявки, которые доступны вашей роли. Решение по заявке принимается в Telegram."
        actions={
          <>
            {user && isAdmin(user.roles) ? (
              <Button variant="outline" size="sm" onClick={() => syncMutation.mutate()} disabled={syncMutation.isPending}>
                <RefreshCw className={cn("h-3.5 w-3.5", syncMutation.isPending && "animate-spin")} />
                Обновить из ERPNext
              </Button>
            ) : null}
            <Button size="sm" asChild>
              <Link to="/requests/new">
                <Plus className="h-3.5 w-3.5" />
                Создать заявку
              </Link>
            </Button>
          </>
        }
      />

      <Card>
        <div className="flex flex-col gap-3 border-b p-4 xl:flex-row xl:items-center xl:justify-between">
          <div className="flex flex-wrap items-center gap-1 rounded-lg bg-muted p-1">
            {statusFilters.map((item) => (
              <button
                key={item.value || "all"}
                type="button"
                onClick={() => setStatus(item.value)}
                className={cn(
                  "focus-ring rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
                  status === item.value
                    ? "bg-card text-foreground shadow-sm"
                    : "text-muted-foreground hover:text-foreground",
                )}
              >
                {item.label}
              </button>
            ))}
          </div>

          <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
            <div className="relative min-w-0 sm:w-[260px]">
              <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                placeholder="Поиск по номеру, сотруднику, причине"
                className="h-9 pl-9"
              />
            </div>
            <div className="flex items-center gap-1.5">
              <SlidersHorizontal className="h-3.5 w-3.5 text-muted-foreground" />
              <select
                value={`${sortBy}:${sortDir}`}
                onChange={(event) => {
                  const [nextBy, nextDir] = event.target.value.split(":");
                  setSortBy(nextBy);
                  setSortDir(nextDir);
                }}
                className="focus-ring h-9 rounded-lg border border-input bg-card px-2 text-xs text-foreground"
                aria-label="Сортировка"
              >
                <option value="created_at:desc">Сначала новые</option>
                <option value="created_at:asc">Сначала старые</option>
                <option value="status:asc">По статусу</option>
                <option value="employee_name:asc">По сотруднику</option>
                <option value="approved_at:desc">По дате решения</option>
              </select>
            </div>
          </div>
        </div>

        {query.isError ? (
          <ErrorState message={errorMessage(query.error)} onRetry={() => void query.refetch()} />
        ) : query.isLoading ? (
          <TableSkeleton rows={7} />
        ) : !query.data?.requests?.length ? (
          <EmptyState
            title={debouncedSearch || status ? "Ничего не найдено" : "Заявок пока нет"}
            description={
              debouncedSearch || status
                ? "Попробуйте изменить фильтр или поисковый запрос."
                : "Создайте первую заявку — она появится здесь и уйдёт руководителю в Telegram."
            }
            action={
              !debouncedSearch && !status ? (
                <Button size="sm" asChild>
                  <Link to="/requests/new">Создать заявку</Link>
                </Button>
              ) : undefined
            }
          />
        ) : (
          <>
            <Table>
              <TableHeader>
                <TableRow className="bg-muted/30 hover:bg-muted/30">
                  <TableHead className="w-[150px]">Заявка</TableHead>
                  <TableHead>Сотрудник</TableHead>
                  <TableHead className="hidden lg:table-cell">Сервисы</TableHead>
                  <TableHead className="hidden md:table-cell">Руководитель</TableHead>
                  <TableHead>Статус</TableHead>
                  <TableHead className="hidden xl:table-cell">Срок</TableHead>
                  <TableHead className="hidden sm:table-cell">Создана</TableHead>
                  <TableHead className="w-8" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {query.data.requests.map((request) => (
                  <TableRow
                    key={request.id}
                    className="cursor-pointer"
                    onClick={() => navigate(`/requests/${encodeURIComponent(request.id)}`)}
                  >
                    <TableCell>
                      <span className="font-mono text-[11px] font-medium text-foreground">{request.id}</span>
                    </TableCell>
                    <TableCell>
                      <div className="text-xs font-medium">{request.employee_name || request.employee}</div>
                      <div className="mt-0.5 text-[10px] text-muted-foreground">{request.employee}</div>
                    </TableCell>
                    <TableCell className="hidden lg:table-cell">
                      <ServiceTags services={request.services} max={2} />
                    </TableCell>
                    <TableCell className="hidden md:table-cell">
                      <div className="text-xs">{request.approver_name || request.approver}</div>
                      <div className="mt-0.5 flex items-center gap-1 text-[10px] text-muted-foreground">
                        <span className={cn("h-1.5 w-1.5 rounded-full", request.telegram_linked ? "bg-emerald-500" : "bg-slate-300")} />
                        {request.telegram_linked ? "Telegram привязан" : "Telegram не привязан"}
                      </div>
                    </TableCell>
                    <TableCell>
                      <StatusBadge status={request.status} />
                    </TableCell>
                    <TableCell className="hidden xl:table-cell">
                      <div className="text-xs">{formatDate(request.start_date)}</div>
                      <div className="text-[10px] text-muted-foreground">до {formatDate(request.end_date)}</div>
                    </TableCell>
                    <TableCell className="hidden sm:table-cell">
                      <div className="text-xs">{formatDate(request.created_at)}</div>
                    </TableCell>
                    <TableCell>
                      <ChevronRight className="h-4 w-4 text-muted-foreground" />
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            <Pagination
              page={query.data.page}
              pageSize={query.data.page_size}
              total={query.data.total}
              onPageChange={setPage}
            />
          </>
        )}
      </Card>

      <div className="mt-3 flex items-center gap-2 text-[11px] text-muted-foreground">
        <ArrowDownUp className="h-3.5 w-3.5" />
        Показано {toNumber(query.data?.total)} заявок в доступном вам контуре
      </div>
    </div>
  );
}
