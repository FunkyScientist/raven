import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "@/lib/api/client";

export type AlertSummary = Schemas["AlertSummary"];
export type AlertDetail = Schemas["AlertDetail"];

export type AlertFilters = {
  project?: string;
  level?: "info" | "warning" | "critical";
  status?: "pending" | "sending" | "held" | "sent" | "failed" | "expired" | "suppressed" | "cancelled";
  q?: string;
};

export const alertsQuery = (f: AlertFilters) =>
  infiniteQueryOptions({
    queryKey: ["alerts", f],
    initialPageParam: "",
    queryFn: ({ pageParam }) => unwrap(api.GET("/alerts", { params: { query: { ...f, cursor: pageParam || undefined, limit: 50 } } })),
    getNextPageParam: (last) => last.nextCursor || undefined,
    staleTime: 10_000,
  });

export const alertQuery = (id: string) =>
  queryOptions({
    queryKey: ["alert", id],
    queryFn: () => unwrap(api.GET("/alerts/{id}", { params: { path: { id } } })),
  });
