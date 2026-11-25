import { queryOptions } from "@tanstack/react-query";
import { api, unwrap } from "@/lib/api/client";

export const authStateQuery = queryOptions({
  queryKey: ["auth", "state"],
  queryFn: () => unwrap(api.GET("/auth/state")),
  staleTime: 0,
});

export const meQuery = queryOptions({
  queryKey: ["auth", "me"],
  queryFn: () => unwrap(api.GET("/auth/me")),
  staleTime: 60_000,
});
