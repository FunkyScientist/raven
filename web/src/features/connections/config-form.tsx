import { useState } from "react";
import { Field, Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Button } from "@/components/ui/button";
import { dateTime } from "@/lib/format";
import { cn } from "@/lib/utils";
import { fieldsByKind } from "./fields";
import type { Kind } from "./kinds";

export function ConfigFields({
  kind,
  values,
  onChange,
  secretSetAt,
}: {
  kind: Kind;
  values: Record<string, unknown>;
  onChange: (key: string, v: unknown) => void;
  /** when set, secret fields start locked with a Replace button */
  secretSetAt?: string | null;
}) {
  const [replacing, setReplacing] = useState<Record<string, boolean>>({});
  return (
    <div className="grid gap-4 sm:grid-cols-2">
      {fieldsByKind[kind].map((f) => {
        const v = values[f.key];
        const span = f.half ? "" : "sm:col-span-2";
        if (f.type === "switch") {
          return (
            <label key={f.key} className={cn("flex items-center justify-between gap-4 rounded-md border border-border bg-surface px-3 py-2.5", span)}>
              <span className="text-[13px] font-medium">{f.label}</span>
              <Switch checked={!!v} onCheckedChange={(c) => onChange(f.key, c)} />
            </label>
          );
        }
        if (f.secret && secretSetAt && !replacing[f.key]) {
          return (
            <Field key={f.key} label={f.label} className={span}>
              <div className="flex h-9 items-center justify-between gap-2 rounded-md border border-border bg-bg pl-3 pr-1">
                <span className="truncate text-[13px] text-fg-muted">
                  <span className="tracking-widest">••••••</span> <span className="text-fg-subtle">set {dateTime(secretSetAt)}</span>
                </span>
                <Button type="button" size="sm" variant="ghost" onClick={() => setReplacing({ ...replacing, [f.key]: true })}>
                  Replace
                </Button>
              </div>
            </Field>
          );
        }
        return (
          <Field key={f.key} label={f.label} hint={f.hint} className={span}>
            {f.type === "select" ? (
              <Select value={(v as string) ?? f.options?.[0]?.value} onValueChange={(x) => onChange(f.key, x)} options={f.options ?? []} />
            ) : (
              <Input
                type={f.type === "number" ? "number" : f.type === "password" ? "password" : f.type === "email" ? "email" : "text"}
                value={(v as string | number | undefined) ?? ""}
                onChange={(e) => onChange(f.key, e.target.value)}
                placeholder={f.placeholder}
                required={f.required && !(f.secret && secretSetAt)}
                className={f.mono ? "font-mono text-[12.5px]" : undefined}
                autoComplete={f.secret ? "new-password" : "off"}
                spellCheck={false}
                autoFocus={f.secret && !!secretSetAt}
              />
            )}
          </Field>
        );
      })}
    </div>
  );
}
