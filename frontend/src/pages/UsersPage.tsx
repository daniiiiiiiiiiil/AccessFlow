import { useEffect, useState, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { CheckCircle2, Search, ShieldCheck, UserRound, XCircle } from "lucide-react";
import { api, errorMessage } from "@/lib/api";
import { cn, initials, roleLabel } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { EmptyState, ErrorState, PageHeader, Pagination, TableSkeleton } from "@/components/common";

const roles = [
  { value: "", label: "Все роли" },
  { value: "Access Requester", label: "Заявители" },
  { value: "Access Approver", label: "Руководители" },
  { value: "Access Admin", label: "Администраторы" },
];

export default function UsersPage() {
  const [search, setSearch] = useState("");
  const [debounced, setDebounced] = useState("");
  const [role, setRole] = useState("");
  const [page, setPage] = useState(1);
  const pageSize = 20;

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setDebounced(search.trim());
      setPage(1);
    }, 350);
    return () => window.clearTimeout(timer);
  }, [search]);

  useEffect(() => setPage(1), [role]);

  const query = useQuery({
    queryKey: ["users", { debounced, role, page }],
    queryFn: () => api.users({ search: debounced || undefined, role: role || undefined, page, page_size: pageSize }),
  });

  return (
    <div>
      <PageHeader
        eyebrow="Directory"
        title="Пользователи и роли"
        description="Сотрудники ERPNext, доступные для заявок. Здесь видно, привязан ли Telegram у руководителя."
      />

      <Card>
        <div className="flex flex-col gap-3 border-b p-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="relative w-full sm:w-[300px]">
            <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              placeholder="Поиск по имени или email"
              className="h-9 pl-9"
            />
          </div>
          <select
            value={role}
            onChange={(event) => setRole(event.target.value)}
            className="focus-ring h-9 rounded-lg border border-input bg-card px-2.5 text-xs"
            aria-label="Фильтр по роли"
          >
            {roles.map((item) => (
              <option key={item.value || "all"} value={item.value}>
                {item.label}
              </option>
            ))}
          </select>
        </div>

        {query.isError ? (
          <ErrorState message={errorMessage(query.error)} onRetry={() => void query.refetch()} />
        ) : query.isLoading ? (
          <TableSkeleton rows={8} />
        ) : !query.data?.users?.length ? (
          <EmptyState title="Пользователи не найдены" description="Измените поисковый запрос или фильтр по роли." />
        ) : (
          <>
            <Table>
              <TableHeader>
                <TableRow className="bg-muted/30 hover:bg-muted/30">
                  <TableHead>Сотрудник</TableHead>
                  <TableHead className="hidden md:table-cell">Роли</TableHead>
                  <TableHead>Telegram</TableHead>
                  <TableHead className="hidden sm:table-cell">Статус</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {query.data.users.map((user) => (
                  <TableRow key={user.name}>
                    <TableCell>
                      <div className="flex items-center gap-3">
                        <Avatar className="h-8 w-8">
                          <AvatarFallback>{initials(user.full_name || user.name)}</AvatarFallback>
                        </Avatar>
                        <div className="min-w-0">
                          <div className="truncate text-xs font-semibold">{user.full_name || user.name}</div>
                          <div className="truncate text-[10px] text-muted-foreground">{user.email}</div>
                        </div>
                      </div>
                    </TableCell>
                    <TableCell className="hidden md:table-cell">
                      <div className="flex flex-wrap gap-1">
                        {user.roles
                          .filter((item) => item.startsWith("Access "))
                          .slice(0, 4)
                          .map((item) => (
                            <Badge key={item} variant="secondary" className="rounded-md px-1.5 py-0 text-[10px]">
                              {roleLabel(item)}
                            </Badge>
                          ))}
                        {user.roles.filter((item) => item.startsWith("Access ")).length === 0 ? (
                          <span className="text-[10px] text-muted-foreground">Нет ролей AccessFlow</span>
                        ) : null}
                      </div>
                    </TableCell>
                    <TableCell>
                      <div className={cn("flex items-center gap-1.5 text-[11px]", user.telegram_linked ? "text-emerald-700" : "text-muted-foreground")}>
                        {user.telegram_linked ? <CheckCircle2 className="h-3.5 w-3.5" /> : <XCircle className="h-3.5 w-3.5" />}
                        {user.telegram_linked ? user.telegram_user_id || "привязан" : "не привязан"}
                      </div>
                    </TableCell>
                    <TableCell className="hidden sm:table-cell">
                      <span className={cn("inline-flex items-center gap-1.5 text-[11px]", user.enabled ? "text-emerald-700" : "text-rose-600")}>
                        <span className={cn("h-1.5 w-1.5 rounded-full", user.enabled ? "bg-emerald-500" : "bg-rose-500")} />
                        {user.enabled ? "Активен" : "Отключён"}
                      </span>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            <Pagination page={query.data.page} pageSize={query.data.page_size} total={query.data.total} onPageChange={setPage} />
          </>
        )}
      </Card>

      <div className="mt-4 grid gap-3 sm:grid-cols-3">
        <RoleNote icon={<UserRound />} title="Заявитель" text="Создаёт заявки и видит только свои обращения." />
        <RoleNote icon={<ShieldCheck />} title="Руководитель" text="Видит назначенные заявки и решает их в Telegram." />
        <RoleNote icon={<ShieldCheck />} title="Администратор" text="Управляет справочниками, пользователями и синхронизацией." />
      </div>
    </div>
  );
}

function RoleNote({ icon, title, text }: { icon: ReactNode; title: string; text: string }) {
  return (
    <div className="surface flex gap-3 p-3.5">
      <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-primary/10 text-primary [&_svg]:h-4 [&_svg]:w-4">
        {icon}
      </div>
      <div>
        <div className="text-xs font-semibold">{title}</div>
        <div className="mt-0.5 text-[11px] leading-relaxed text-muted-foreground">{text}</div>
      </div>
    </div>
  );
}
