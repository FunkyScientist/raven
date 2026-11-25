import { useEffect } from "react";
import type { QueryClient } from "@tanstack/react-query";
import type { Connection } from "@/features/connections/queries";
import { createStore } from "@/lib/hooks";

/** Whether the live event stream is connected. */
export const liveStatus = createStore<"connecting" | "live" | "offline">("connecting");

type Listener = (type: string, data: unknown) => void;
const listeners = new Set<Listener>();

/** Subscribe to raw SSE events (e.g. WhatsApp QR codes). */
export function onEvent(fn: Listener) {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
}

const TYPES = ["connection.status", "delivery.updated", "alert.created", "alert.deduplicated", "wa.qr", "wa.pair_code", "wa.linked", "wa.link_failed"];

/** Streams admin events and keeps the query cache fresh. */
export function useEventStream(qc: QueryClient) {
  useEffect(() => {
    let es: EventSource | null = null;
    let retry: ReturnType<typeof setTimeout>;
    let debounce: ReturnType<typeof setTimeout> | undefined;
    const pending = new Set<string>();

    const invalidate = (...keys: string[]) => {
      keys.forEach((k) => pending.add(k));
      clearTimeout(debounce);
      debounce = setTimeout(() => {
        pending.forEach((k) => qc.invalidateQueries({ queryKey: k.split("|") }));
        pending.clear();
      }, 250);
    };

    const handle = (type: string, data: Record<string, unknown>) => {
      listeners.forEach((l) => l(type, data));
      switch (type) {
        case "connection.status": {
          const id = data.id as string;
          const patch = { status: data.status as Connection["status"], statusReason: data.reason as string, statusChangedAt: data.at as string };
          qc.setQueryData<Connection[]>(["connections"], (old) => old?.map((c) => (c.id === id ? { ...c, ...patch } : c)));
          qc.setQueryData<Connection>(["connections", id], (old) => (old ? { ...old, ...patch } : old));
          invalidate(`connections|${id}|history`, "overview");
          break;
        }
        case "delivery.updated":
          invalidate(`alert|${data.alertId}`, "alerts", "overview");
          if (data.connectionId) invalidate(`connections|${data.connectionId}|held`, "connections");
          break;
        case "alert.created":
        case "alert.deduplicated":
          invalidate("alerts", "overview", "projects");
          break;
      }
    };

    const connect = () => {
      es = new EventSource("/admin/api/events");
      es.onopen = () => liveStatus.set("live");
      TYPES.forEach((t) =>
        es!.addEventListener(t, (e) => {
          try {
            handle(t, JSON.parse((e as MessageEvent).data));
          } catch {
            /* ignore malformed */
          }
        }),
      );
      es.onerror = () => {
        liveStatus.set("offline");
        es?.close();
        retry = setTimeout(connect, 3000);
      };
    };
    connect();
    return () => {
      clearTimeout(retry);
      clearTimeout(debounce);
      es?.close();
    };
  }, [qc]);
}
