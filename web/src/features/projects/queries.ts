import { queryOptions } from "@tanstack/react-query";
import { api, unwrap, type Schemas } from "@/lib/api/client";

export type Project = Schemas["Project"];
export type APIKey = Schemas["APIKey"];

export const projectsQuery = queryOptions({
  queryKey: ["projects"],
  queryFn: () => unwrap(api.GET("/projects")),
});

export const projectQuery = (slug: string) =>
  queryOptions({
    queryKey: ["projects", slug],
    queryFn: () => unwrap(api.GET("/projects/{project}", { params: { path: { project: slug } } })),
  });

export const apiKeysQuery = (slug: string) =>
  queryOptions({
    queryKey: ["projects", slug, "api-keys"],
    queryFn: () => unwrap(api.GET("/projects/{project}/api-keys", { params: { path: { project: slug } } })),
  });
