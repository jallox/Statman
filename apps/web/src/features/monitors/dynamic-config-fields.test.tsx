import { useState, type FormEvent } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { I18nProvider } from "@/lib/i18n";
import { DynamicConfigFields } from "./dynamic-config-fields";
import {
  createDefaultConfig,
  parseConfigSchema,
  validateConfig,
  type ConfigValue,
} from "./config-schema";

const translate = (key: string) => key;

const httpSchema = {
  type: "object",
  additionalProperties: false,
  required: ["url"],
  properties: {
    url: { type: "string", format: "uri", title: "URL" },
    method: { type: "string", enum: ["GET", "HEAD", "POST"], default: "GET", title: "Method" },
    headers: {
      type: "object",
      additionalProperties: { type: "string" },
      title: "Headers",
    },
    follow_redirects: { type: "boolean", default: true, title: "Follow redirects" },
  },
};

const tcpSchema = {
  type: "object",
  additionalProperties: false,
  required: ["host", "port"],
  properties: {
    host: { type: "string", format: "hostname", title: "Host" },
    port: { type: "integer", minimum: 1, maximum: 65535, default: 443, title: "Port" },
  },
};

const icmpSchema = {
  type: "object",
  additionalProperties: false,
  required: ["host"],
  properties: {
    host: { type: "string", format: "hostname", title: "Host" },
  },
};

function Harness({ schema }: { schema: unknown }) {
  const model = parseConfigSchema(schema);
  const [values, setValues] = useState<Record<string, ConfigValue>>(() =>
    createDefaultConfig(model),
  );
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [submitted, setSubmitted] = useState(false);

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const result = validateConfig(model, values, translate);
    setErrors(result.errors);
    setSubmitted(result.success);
  };

  return (
    <I18nProvider>
      <form onSubmit={handleSubmit} noValidate>
        <DynamicConfigFields
          model={model}
          values={values}
          errors={errors}
          onChange={(name, value) => setValues((current) => ({ ...current, [name]: value }))}
        />
        <button type="submit">Submit</button>
        {submitted ? <p>submitted</p> : null}
      </form>
    </I18nProvider>
  );
}

describe("DynamicConfigFields", () => {
  it("renders the HTTP schema fields", () => {
    render(<Harness schema={httpSchema} />);

    expect(screen.getByLabelText(/URL/)).toBeInTheDocument();
    expect(screen.getByLabelText(/Method/)).toBeInTheDocument();
    expect(screen.getByRole("combobox", { name: /Method/ })).toHaveValue("GET");
    expect(screen.getByLabelText(/Follow redirects/)).toBeChecked();
    expect(screen.getByRole("button", { name: "Add header" })).toBeInTheDocument();
  });

  it("renders the TCP schema fields", () => {
    render(<Harness schema={tcpSchema} />);

    expect(screen.getByLabelText(/Host/)).toBeInTheDocument();
    expect(screen.getByLabelText(/Port/)).toBeInTheDocument();
    expect(screen.getByRole("spinbutton", { name: /Port/ })).toHaveValue(443);
  });

  it("renders the ICMP schema fields", () => {
    render(<Harness schema={icmpSchema} />);

    expect(screen.getByLabelText(/Host/)).toBeInTheDocument();
    expect(screen.queryByRole("spinbutton")).not.toBeInTheDocument();
  });

  it("blocks submission while the payload is invalid and allows it once fixed", async () => {
    const user = userEvent.setup();
    render(<Harness schema={httpSchema} />);

    const urlInput = screen.getByLabelText(/URL/);
    await user.type(urlInput, "not-a-url");
    await user.click(screen.getByRole("button", { name: "Submit" }));

    expect(await screen.findByText("validation.url")).toBeInTheDocument();
    expect(screen.queryByText("submitted")).not.toBeInTheDocument();

    await user.clear(urlInput);
    await user.type(urlInput, "https://example.com/health");
    await user.click(screen.getByRole("button", { name: "Submit" }));

    expect(await screen.findByText("submitted")).toBeInTheDocument();
  });
});
