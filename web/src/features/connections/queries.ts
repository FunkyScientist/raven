import { queryOptions } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "@/lib/api/client";

export type Connection = Schemas["Connection"];

export const connectionsQuery = queryOptions({
  queryKey: ["connections"],
  queryFn: () => unwrap(api.GET("/connections")),
});

export const connectionQuery = (id: string) =>
  queryOptions({
    queryKey: ["connections", id],
    queryFn: () => unwrap(api.GET("/connections/{id}", { params: { path: { id } } })),
  });

export const connectionHistoryQuery = (id: string) =>
  queryOptions({
    queryKey: ["connections", id, "history"],
    queryFn: () => unwrap(api.GET("/connections/{id}/history", { params: { path: { id } } })),
  });

export const connectionDestinationsQuery = (id: string) =>
  queryOptions({
    queryKey: ["connections", id, "destinations"],
    queryFn: () => unwrap(api.GET("/connections/{id}/destinations", { params: { path: { id } } })),
  });

export const connectionHeldQuery = (id: string) =>
  queryOptions({
    queryKey: ["connections", id, "held"],
    queryFn: () => unwrap(api.GET("/connections/{id}/held", { params: { path: { id } } })),
  });

export const targetsQuery = (id: string, refresh = false) =>
  queryOptions({
    queryKey: ["connections", id, "targets"],
    queryFn: () => unwrap(api.GET("/connections/{id}/targets", { params: { path: { id }, query: { refresh } } })),
    staleTime: 5 * 60_000,
  });
