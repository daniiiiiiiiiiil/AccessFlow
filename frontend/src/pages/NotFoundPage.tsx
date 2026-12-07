import { Link } from "react-router-dom";
import { ArrowLeft, ShieldQuestion } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";

export default function NotFoundPage() {
  return (
    <div className="flex min-h-[60vh] items-center justify-center">
      <Card className="w-full max-w-md p-8 text-center">
        <div className="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-xl bg-primary/10 text-primary">
          <ShieldQuestion className="h-6 w-6" />
        </div>
        <div className="text-[11px] font-semibold uppercase tracking-[0.14em] text-primary">404</div>
        <h1 className="mt-1 text-xl font-semibold">Страница не найдена</h1>
        <p className="mt-2 text-sm text-muted-foreground">
          Возможно, ссылка устарела или у вашей роли нет доступа к этому разделу.
        </p>
        <Button className="mt-5" asChild>
          <Link to="/">
            <ArrowLeft className="h-4 w-4" />
            На главную
          </Link>
        </Button>
      </Card>
    </div>
  );
}
