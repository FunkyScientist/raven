import { queryOptions, useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@/lib/api/client";

export const configQuery = queryOptions({
  queryKey: ["config"],
  queryFn: () => unwrap(api.GET("/config")),
  staleTime: Infinity,
});

export function useConfig() {
  const { data } = useQuery(configQuery);
  return { apiUrl: data?.apiUrl ?? window.location.origin, dashboardUrl: data?.dashboardUrl ?? "", version: data?.version ?? "" };
}
