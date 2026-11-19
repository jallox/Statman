import { Loader2 } from "lucide-react";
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
    <div className="flex min-h-dvh items-center justify-center bg-slate-50 px-4 py-10">
      <LoginRedirect />
      <div className="w-full max-w-sm">
        <div className="mb-6 flex items-center gap-2.5 border-b border-slate-200 pb-4">
          <span className="flex size-8 items-center justify-center border border-slate-300 bg-white font-mono text-xs font-semibold text-slate-700">
            SM
          </span>
          <div>
            <p className="text-sm font-semibold text-slate-900">{t("app.name")}</p>
            <p className="meta-text">{t("app.tagline")}</p>
          </div>
        </div>

        <h1 className="text-balance text-xl font-semibold text-slate-900">{t("login.title")}</h1>
        <p className="mt-1 text-[13px] text-slate-500">{t("login.subtitle")}</p>

        <Card className="mt-5">
          <CardContent>
            <form className="space-y-4" onSubmit={onSubmit} noValidate>
              {formError ? (
                <div
                  role="alert"
                  className="border border-l-2 border-l-rose-500 border-slate-200 bg-rose-50 px-3 py-2 text-[13px] text-rose-700"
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
                    <Loader2 aria-hidden="true" className="size-4 animate-spin" />
                    {t("login.submitting")}
                  </>
                ) : (
                  t("login.submit")
                )}
              </Button>
            </form>
          </CardContent>
        </Card>

        <p className="meta-text mt-4 text-center">{t("login.demoHint")}</p>
      </div>
    </div>
  );
}
