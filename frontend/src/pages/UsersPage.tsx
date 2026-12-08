import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Pencil, Plus, Search, ShieldCheck, UserRound, XCircle } from "lucide-react";
import { api, errorMessage } from "@/lib/api";
import { toast } from "sonner";
import { cn, initials, roleLabel } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { EmptyState, ErrorState, PageHeader, Pagination, TableSkeleton } from "@/components/common";
import type { UpsertUserInput, User } from "@/types";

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
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<User | null>(null);
  const queryClient = useQueryClient();

  const mutation = useMutation({
    mutationFn: (input: UpsertUserInput) => api.upsertUser(input),
    onSuccess: (data) => {
      toast.success(editing ? "Пользователь обновлён" : "Пользователь создан", {
        description: data.user?.email,
      });
      setDialogOpen(false);
      setEditing(null);
      void queryClient.invalidateQueries({ queryKey: ["users"] });
      void queryClient.invalidateQueries({ queryKey: ["directory-users"] });
    },
  });

  function openCreate() {
    setEditing(null);
    mutation.reset();
    setDialogOpen(true);
  }

  function openEdit(user: User) {
    setEditing(user);
    mutation.reset();
    setDialogOpen(true);
  }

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
        actions={
          <Button size="sm" onClick={openCreate}>
            <Plus className="h-4 w-4" />
            Добавить пользователя
          </Button>
        }
      />

      <Dialog
        open={dialogOpen}
        onOpenChange={(open) => {
          setDialogOpen(open);
          if (!open) {
            setEditing(null);
            mutation.reset();
          }
        }}
      >
        <DialogContent>
          <UserForm
            key={editing?.name ?? "new"}
            editing={editing}
            pending={mutation.isPending}
            error={mutation.isError ? errorMessage(mutation.error) : null}
            onSubmit={(input) => mutation.mutate(input)}
            onCancel={() => setDialogOpen(false)}
          />
        </DialogContent>
      </Dialog>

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
                  <TableHead className="w-12"><span className="sr-only">Действия</span></TableHead>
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
                    <TableCell>
                      <Button variant="ghost" size="icon" onClick={() => openEdit(user)} aria-label={`Редактировать ${user.email}`}>
                        <Pencil className="h-3.5 w-3.5" />
                      </Button>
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

function UserForm({
  editing,
  pending,
  error,
  onSubmit,
  onCancel,
}: {
  editing: User | null;
  pending: boolean;
  error: string | null;
  onSubmit: (input: UpsertUserInput) => void;
  onCancel: () => void;
}) {
  const [email, setEmail] = useState(editing?.email ?? "");
  const [fullName, setFullName] = useState(editing?.full_name ?? "");
  const [password, setPassword] = useState("");
  const [roles, setRoles] = useState<string[]>(
    editing?.roles.filter((role) => ["Access Requester", "Access Approver", "Access Admin"].includes(role)) ?? [
      "Access Requester",
    ],
  );
  const [telegramId, setTelegramId] = useState(editing?.telegram_user_id ?? "");
  const [enabled, setEnabled] = useState(editing?.enabled ?? true);
  const [localError, setLocalError] = useState<string | null>(null);

  function toggleRole(role: string) {
    setRoles((current) => (current.includes(role) ? current.filter((item) => item !== role) : [...current, role]));
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    setLocalError(null);
    if (!roles.length) {
      setLocalError("Выберите хотя бы одну роль AccessFlow.");
      return;
    }
    onSubmit({
      email: email.trim().toLowerCase(),
      full_name: fullName.trim(),
      password: password || undefined,
      roles,
      telegram_user_id: telegramId.trim() || undefined,
      telegram_chat_id: telegramId.trim() || undefined,
      enabled,
    });
  }

  return (
    <form onSubmit={submit} className="space-y-4">
      <DialogHeader>
        <DialogTitle>{editing ? "Редактировать пользователя" : "Новый пользователь"}</DialogTitle>
        <DialogDescription>
          Пользователь создаётся в ERPNext; Telegram ID используется для кнопок согласования.
        </DialogDescription>
      </DialogHeader>

      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor="user-email">Email</Label>
          <Input
            id="user-email"
            type="email"
            required
            autoComplete="off"
            value={email}
            disabled={Boolean(editing) || pending}
            onChange={(event) => setEmail(event.target.value)}
            placeholder="employee@example.com"
          />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="user-name">ФИО</Label>
          <Input
            id="user-name"
            required
            minLength={2}
            value={fullName}
            disabled={pending}
            onChange={(event) => setFullName(event.target.value)}
            placeholder="Иван Петров"
          />
        </div>
      </div>

      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor="user-password">Пароль {editing ? "(опционально)" : ""}</Label>
          <Input
            id="user-password"
            type="password"
            autoComplete="new-password"
            value={password}
            disabled={pending}
            onChange={(event) => setPassword(event.target.value)}
            placeholder={editing ? "Оставьте пустым, чтобы не менять" : "Минимум 8 символов"}
          />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="user-telegram">Telegram user ID</Label>
          <Input
            id="user-telegram"
            inputMode="numeric"
            value={telegramId}
            disabled={pending}
            onChange={(event) => setTelegramId(event.target.value)}
            placeholder="например, 100000001"
          />
        </div>
      </div>

      <div className="space-y-2">
        <Label>Роли AccessFlow</Label>
        <div className="grid gap-2 sm:grid-cols-3">
          {[
            ["Access Requester", "Заявитель"],
            ["Access Approver", "Руководитель"],
            ["Access Admin", "Администратор"],
          ].map(([role, label]) => (
            <label
              key={role}
              className="flex cursor-pointer items-center gap-2 rounded-lg border bg-card px-3 py-2 text-xs"
            >
              <input
                type="checkbox"
                checked={roles.includes(role)}
                disabled={pending}
                onChange={() => toggleRole(role)}
                className="h-3.5 w-3.5 accent-[hsl(var(--primary))]"
              />
              {label}
            </label>
          ))}
        </div>
      </div>

      <label className="flex cursor-pointer items-center gap-2 text-xs text-muted-foreground">
        <input
          type="checkbox"
          checked={enabled}
          disabled={pending}
          onChange={(event) => setEnabled(event.target.checked)}
          className="h-3.5 w-3.5 accent-[hsl(var(--primary))]"
        />
        Учётная запись активна
      </label>

      {localError || error ? (
        <div className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-700">
          {localError || error}
        </div>
      ) : null}

      <DialogFooter>
        <Button type="button" variant="outline" onClick={onCancel} disabled={pending}>
          Отмена
        </Button>
        <Button type="submit" loading={pending}>
          {editing ? "Сохранить" : "Создать пользователя"}
        </Button>
      </DialogFooter>
    </form>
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
