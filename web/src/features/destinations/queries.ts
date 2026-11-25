import { queryOptions } from "@tanstack/react-query";
import { api, unwrap } from "@/lib/api/client";

export const destinationsQuery = (slug: string) =>
  queryOptions({
    queryKey: ["projects", slug, "destinations"],
    queryFn: () => unwrap(api.GET("/projects/{project}/destinations", { params: { path: { project: slug } } })),
  });

export const rulesQuery = (slug: string) =>
  queryOptions({
    queryKey: ["projects", slug, "rules"],
    queryFn: () => unwrap(api.GET("/projects/{project}/rules", { params: { path: { project: slug } } })),
  });

export function targetSummary(kind: string, t: Record<string, unknown>): string {
  switch (kind) {
    case "smtp":
    case "graph": {
      const to = (t.to as string[] | undefined) ?? [];
      const cc = (t.cc as string[] | undefined) ?? [];
      const all = [...to, ...cc];
      if (!all.length) return "no recipients";
      return all.length > 2 ? `${all.slice(0, 2).join(", ")} +${all.length - 2}` : all.join(", ");
    }
    case "whatsapp":
      return (t.display as string) || (t.jid as string) || "—";
    case "discord":
      return t.mention_role_id ? `webhook channel · mentions role` : "webhook channel";
  }
  return "";
}
