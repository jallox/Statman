import type { FieldErrors, FieldValues, Resolver } from "react-hook-form";
import type { ZodType } from "zod";

function messageFromIssue(issue: { message: string; path: (string | number)[] }): string {
  return issue.message;
}

export function zodResolver<T extends FieldValues>(schema: ZodType<T>): Resolver<T> {
  return async (values) => {
    const result = await schema.safeParseAsync(values);
    if (result.success) {
      return { values: result.data, errors: {} };
    }

    const errors: Record<string, { type: string; message: string }> = {};
    for (const issue of result.error.issues) {
      const path = issue.path
        .map((part) => (typeof part === "number" ? String(part) : part))
        .join(".");
      if (!(path in errors)) {
        errors[path] = { type: issue.code, message: messageFromIssue(issue) };
      }
    }

    return { values: {}, errors: errors as unknown as FieldErrors<T> };
  };
}
