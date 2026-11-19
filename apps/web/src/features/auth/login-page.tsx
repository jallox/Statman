import { AlertTriangle, Loader2 } from "lucide-react";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { useLocation, useNavigate } from "react-router-dom";
import { z } from "zod";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { FieldError, Input, Label } from "@/components/ui/input";
import { ApiError } from "@/lib/api";
import { LoginRedirect, useAuth } from "@/lib/auth";
import { zodResolver } from "@/lib/form";
import { useI18n } from "@/lib/i18n";

export function LoginPage() {
  const { t } = useI18n();
  const { login } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  const [formError, setFormError] = useState<string | null>(null);

  const schema = z.object({
    email: z.string().min(1, t("validation.required")).email(t("validation.email")),
    password: z.string().min(1, t("validation.required")),
  });

  type LoginValues = z.infer<typeof schema>;

  const {
    register,
    handleSubmit,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<LoginValues>({
    resolver: zodResolver(schema),
    defaultValues: { email: "", password: "" },
  });

  const onSubmit = handleSubmit(async (values) => {
    setFormError(null);
    try {
      await login(values.email.trim(), values.password);
      const state = location.state as { from?: string } | null;
      const target = state?.from && state.from.startsWith("/") ? state.from : "/";
      navigate(target, { replace: true });
    } catch (error) {
      if (error instanceof ApiError && error.status === 422) {
        const fieldErrors = error.fieldErrors;
        let matched = false;
        for (const field of ["email", "password"] as const) {
          if (fieldErrors[field]) {
            setError(field, { message: fieldErrors[field] });
            matched = true;
          }
        }
        if (!matched) setFormError(error.detail ?? t("login.invalid"));
        return;
      }
      if (error instanceof ApiError && (error.status === 401 || error.status === 403)) {
        setFormError(t("login.invalid"));
        return;
      }
      setFormError(t("login.failed"));
    }
  });

  return (
    <div className="grid min-h-screen bg-slate-100 lg:grid-cols-[1.15fr_1fr]">
      <LoginRedirect />

      <section className="relative hidden flex-col justify-between overflow-hidden border-r border-slate-200 bg-slate-900 p-10 text-white lg:flex">
        <div className="absolute left-0 top-0 h-1 w-full bg-sky-600" aria-hidden="true" />
        <div>
          <div className="flex items-center gap-3">
            <span className="flex h-10 w-10 items-center justify-center bg-sky-600 font-mono text-sm font-bold">
              SM
            </span>
            <p className="font-mono text-sm font-bold uppercase tracking-[0.2em]">
              {t("app.name")}
            </p>
          </div>
          <div className="mt-20 max-w-md">
            <p className="font-mono text-[10px] uppercase tracking-[0.24em] text-slate-400">
              Infrastructure / Observability
            </p>
            <h2 className="mt-4 font-mono text-4xl font-semibold leading-[1.05] tracking-tight">
              KNOW
              <br />
              THE STATE
              <br />
              OF EVERYTHING.
            </h2>
            <p className="mt-6 max-w-sm text-sm leading-relaxed text-slate-300">
              Checks, latency and availability in one operational surface. No noise, no guesswork.
            </p>
          </div>
        </div>
        <div className="grid grid-cols-3 gap-px border border-slate-700 bg-slate-700 font-mono text-[10px] uppercase tracking-wider">
          <div className="bg-slate-900 p-3">
            <p className="text-slate-500">Protocol</p>
            <p className="mt-1 text-slate-200">HTTP/TCP/ICMP</p>
          </div>
          <div className="bg-slate-900 p-3">
            <p className="text-slate-500">Region</p>
            <p className="mt-1 text-slate-200">LOCAL</p>
          </div>
          <div className="bg-slate-900 p-3">
            <p className="text-slate-500">Mode</p>
            <p className="mt-1 text-slate-200">SELF-HOSTED</p>
          </div>
        </div>
      </section>

      <section className="flex items-center justify-center px-4 py-12">
        <div className="w-full max-w-sm">
          <div className="mb-6 flex items-center gap-3 lg:hidden">
            <span className="flex h-10 w-10 items-center justify-center bg-sky-600 text-white">
              <AlertTriangle aria-hidden="true" className="h-5 w-5" />
            </span>
            <p className="font-mono text-sm font-bold uppercase tracking-[0.18em] text-slate-900">
              {t("app.name")}
            </p>
          </div>

          <div className="mb-6">
            <p className="label-mono mb-2">Secure access / console</p>
            <h1 className="text-xl font-semibold tracking-tight text-slate-900">
              {t("login.title")}
            </h1>
            <p className="mt-1 text-sm text-slate-600">{t("login.subtitle")}</p>
          </div>

          <Card>
            <CardContent>
              <form className="space-y-4" onSubmit={onSubmit} noValidate>
                {formError ? (
                  <div
                    role="alert"
                    className="border border-l-4 border-l-rose-600 border-slate-200 bg-rose-50 px-3 py-2 text-sm text-rose-800"
                  >
                    {formError}
                  </div>
                ) : null}

                <div>
                  <Label htmlFor="login-email">{t("login.email")}</Label>
                  <Input
                    id="login-email"
                    type="email"
                    autoComplete="username"
                    aria-invalid={Boolean(errors.email)}
                    aria-describedby={errors.email ? "login-email-error" : undefined}
                    {...register("email")}
                  />
                  <FieldError id="login-email-error">{errors.email?.message}</FieldError>
                </div>

                <div>
                  <Label htmlFor="login-password">{t("login.password")}</Label>
                  <Input
                    id="login-password"
                    type="password"
                    autoComplete="current-password"
                    aria-invalid={Boolean(errors.password)}
                    aria-describedby={errors.password ? "login-password-error" : undefined}
                    {...register("password")}
                  />
                  <FieldError id="login-password-error">{errors.password?.message}</FieldError>
                </div>

                <Button type="submit" className="w-full" disabled={isSubmitting}>
                  {isSubmitting ? (
                    <>
                      <Loader2 aria-hidden="true" className="h-4 w-4 animate-spin" />
                      {t("login.submitting")}
                    </>
                  ) : (
                    t("login.submit")
                  )}
                </Button>
              </form>
            </CardContent>
          </Card>

          <p className="tech-meta mt-4 text-center">{t("login.demoHint")}</p>
        </div>
      </section>
    </div>
  );
}
