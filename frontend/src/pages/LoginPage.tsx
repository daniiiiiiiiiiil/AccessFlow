import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Eye, EyeOff, KeyRound, Loader2, LockKeyhole, ShieldCheck, UserRound } from "lucide-react";
import { toast } from "sonner";
import { api, errorMessage } from "@/lib/api";
import { useAuthStore } from "@/stores/auth";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

const schema = z.object({
  username: z.string().min(1, "Введите логин"),
  password: z.string().min(1, "Введите пароль"),
});

type FormValues = z.infer<typeof schema>;

export default function LoginPage() {
  const navigate = useNavigate();
  const setSession = useAuthStore((state) => state.setSession);
  const [showPassword, setShowPassword] = useState(false);
  const [serverError, setServerError] = useState<string | null>(null);

  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<FormValues>({ resolver: zodResolver(schema), defaultValues: { username: "", password: "" } });

  async function onSubmit(values: FormValues) {
    setServerError(null);
    try {
      const response = await api.login(values.username.trim(), values.password);
      setSession({ token: response.token, user: response.user, expiresAt: response.expires_at });
      toast.success(`Добро пожаловать, ${response.user.full_name || response.user.name}`);
      navigate("/", { replace: true });
    } catch (error) {
      const message = errorMessage(error);
      setServerError(message);
      toast.error(message);
    }
  }

  return (
    <div className="grid min-h-screen bg-white lg:grid-cols-[1.05fr_0.95fr]">
      <section className="relative hidden overflow-hidden bg-[#0b2b2a] p-10 text-white lg:flex lg:flex-col lg:justify-between">
        <div className="absolute inset-0 opacity-40 [background-image:radial-gradient(circle_at_20%_20%,rgba(45,212,191,0.28),transparent_38%),radial-gradient(circle_at_80%_75%,rgba(13,148,136,0.25),transparent_40%)]" />
        <div className="absolute inset-0 opacity-[0.06] [background-image:linear-gradient(rgba(255,255,255,.6)_1px,transparent_1px),linear-gradient(90deg,rgba(255,255,255,.6)_1px,transparent_1px)] [background-size:36px_36px]" />

        <div className="relative">
          <div className="flex items-center gap-3">
            <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-white/10 ring-1 ring-white/15">
              <ShieldCheck className="h-6 w-6 text-teal-200" />
            </div>
            <div>
              <div className="text-lg font-semibold tracking-tight">AccessFlow</div>
              <div className="text-xs text-teal-100/70">Corporate access management</div>
            </div>
          </div>
        </div>

        <div className="relative max-w-lg">
          <div className="mb-5 inline-flex items-center gap-2 rounded-full border border-white/15 bg-white/5 px-3 py-1 text-[11px] text-teal-100/80">
            <LockKeyhole className="h-3.5 w-3.5" />
            Единый контур согласования доступов
          </div>
          <h1 className="text-4xl font-semibold leading-[1.1] tracking-tight">
            Доступы выдаются
            <br />
            <span className="text-teal-200">одной кнопкой.</span>
          </h1>
          <p className="mt-4 max-w-md text-sm leading-relaxed text-teal-50/65">
            Заявка живёт в ERPNext, решение принимает назначенный руководитель в Telegram,
            а статус и история возвращаются в систему автоматически.
          </p>

          <div className="mt-8 grid gap-3 sm:grid-cols-2">
            {[
              ["ERPNext", "Источник истины"],
              ["Activepieces", "Оркестрация процесса"],
              ["Telegram", "Согласование в один клик"],
              ["Audit trail", "История каждого решения"],
            ].map(([title, text]) => (
              <div key={title} className="rounded-xl border border-white/10 bg-white/[0.04] p-3.5">
                <div className="text-xs font-semibold text-white">{title}</div>
                <div className="mt-1 text-[11px] text-teal-100/60">{text}</div>
              </div>
            ))}
          </div>
        </div>

        <div className="relative text-[11px] text-teal-100/40">
          Внутренняя система · доступ только для сотрудников компании
        </div>
      </section>

      <section className="flex items-center justify-center px-5 py-12 sm:px-10">
        <div className="w-full max-w-[400px]">
          <div className="mb-8 flex items-center gap-3 lg:hidden">
            <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-primary text-primary-foreground">
              <ShieldCheck className="h-5 w-5" />
            </div>
            <div>
              <div className="text-base font-semibold">AccessFlow</div>
              <div className="text-[11px] text-muted-foreground">Corporate access management</div>
            </div>
          </div>

          <div className="mb-7">
            <div className="mb-2 inline-flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-[0.12em] text-primary">
              <KeyRound className="h-3.5 w-3.5" /> Вход в систему
            </div>
            <h2 className="text-2xl font-semibold tracking-tight">Войдите под учётной записью ERPNext</h2>
            <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
              Используются корпоративные логин и пароль. Пароль не сохраняется в AccessFlow.
            </p>
          </div>

          <form onSubmit={handleSubmit(onSubmit)} className="space-y-4" noValidate>
            <div className="space-y-1.5">
              <Label htmlFor="username">Логин или email</Label>
              <div className="relative">
                <UserRound className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                  id="username"
                  autoComplete="username"
                  placeholder="name@company.com"
                  className="h-10 pl-9"
                  aria-invalid={Boolean(errors.username)}
                  {...register("username")}
                />
              </div>
              {errors.username ? <p className="text-xs text-rose-600">{errors.username.message}</p> : null}
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="password">Пароль</Label>
              <div className="relative">
                <LockKeyhole className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                  id="password"
                  type={showPassword ? "text" : "password"}
                  autoComplete="current-password"
                  placeholder="••••••••"
                  className="h-10 pl-9 pr-10"
                  aria-invalid={Boolean(errors.password)}
                  {...register("password")}
                />
                <button
                  type="button"
                  onClick={() => setShowPassword((value) => !value)}
                  className="focus-ring absolute right-2 top-1/2 -translate-y-1/2 rounded p-1 text-muted-foreground hover:text-foreground"
                  aria-label={showPassword ? "Скрыть пароль" : "Показать пароль"}
                >
                  {showPassword ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </button>
              </div>
              {errors.password ? <p className="text-xs text-rose-600">{errors.password.message}</p> : null}
            </div>

            {serverError ? (
              <div className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs leading-relaxed text-rose-700">
                {serverError}
              </div>
            ) : null}

            <Button type="submit" className="h-10 w-full" disabled={isSubmitting}>
              {isSubmitting ? <Loader2 className="animate-spin" /> : <ShieldCheck />}
              {isSubmitting ? "Проверяем..." : "Войти"}
            </Button>
          </form>

          <div className="mt-6 rounded-lg border bg-muted/30 px-3 py-2.5 text-[11px] leading-relaxed text-muted-foreground">
            Если учётная запись недоступна, обратитесь к администратору ERPNext. Демонстрационные
            учётные записи и пароли описаны в <span className="font-medium text-foreground">README.md</span>.
          </div>
        </div>
      </section>
    </div>
  );
}
