import type { Kind } from "./kinds";

export type FieldDef = {
  key: string;
  label: string;
  type?: "text" | "password" | "number" | "email" | "select" | "switch" | "url";
  secret?: boolean;
  placeholder?: string;
  hint?: string;
  required?: boolean;
  options?: { value: string; label: string }[];
  half?: boolean;
  mono?: boolean;
};

export const fieldsByKind: Record<Kind, FieldDef[]> = {
  discord: [
    {
      key: "webhook_url",
      label: "Webhook URL",
      type: "password",
      secret: true,
      required: true,
      mono: true,
      placeholder: "https://discord.com/api/webhooks/…",
      hint: "Channel settings → Integrations → Webhooks → New Webhook → Copy URL.",
    },
    { key: "username", label: "Bot name", placeholder: "Raven", hint: "Shown as the sender in Discord.", half: true },
    { key: "avatar_url", label: "Avatar URL", type: "url", placeholder: "https://…", half: true },
  ],
  smtp: [
    { key: "host", label: "Host", required: true, placeholder: "smtp.gmail.com", half: true, mono: true },
    { key: "port", label: "Port", type: "number", required: true, placeholder: "587", half: true },
    {
      key: "security",
      label: "Security",
      type: "select",
      options: [
        { value: "starttls", label: "STARTTLS" },
        { value: "tls", label: "TLS" },
        { value: "none", label: "None" },
      ],
      half: true,
    },
    { key: "username", label: "Username", placeholder: "you@gmail.com", half: true },
    { key: "password", label: "Password", type: "password", secret: true, hint: "For Gmail, use an app password.", half: true },
    { key: "from_address", label: "From address", type: "email", required: true, placeholder: "alerts@example.com", half: true },
    { key: "from_name", label: "From name", placeholder: "Raven", half: true },
  ],
  graph: [
    { key: "tenant_id", label: "Tenant ID", required: true, mono: true, placeholder: "00000000-0000-…", half: true },
    { key: "client_id", label: "Client ID", required: true, mono: true, placeholder: "00000000-0000-…", half: true },
    { key: "client_secret", label: "Client secret", type: "password", secret: true, required: true, half: true },
    { key: "sender", label: "Send as", type: "email", required: true, placeholder: "alerts@yourcompany.com", hint: "Mailbox UPN or ID.", half: true },
    { key: "save_to_sent_items", label: "Save to Sent Items", type: "switch" },
  ],
  whatsapp: [],
};

export const smtpPresets = {
  gmail: { host: "smtp.gmail.com", port: 587, security: "starttls" },
  outlook: { host: "smtp.office365.com", port: 587, security: "starttls" },
  custom: {},
} as const;

export function splitValues(kind: Kind, values: Record<string, unknown>) {
  const config: Record<string, unknown> = {};
  const secret: Record<string, unknown> = {};
  for (const f of fieldsByKind[kind]) {
    let v = values[f.key];
    if (v === undefined || v === "") continue;
    if (f.type === "number") v = Number(v);
    (f.secret ? secret : config)[f.key] = v;
  }
  return { config, secret };
}
