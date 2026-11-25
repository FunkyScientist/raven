import { createStore } from "@/lib/hooks";

/** Per-browser UI preferences, kept in localStorage. */
function persisted<T>(key: string, initial: T) {
  let start = initial;
  try {
    const raw = localStorage.getItem(key);
    if (raw !== null) start = JSON.parse(raw) as T;
  } catch {
    /* ignore */
  }
  const store = createStore<T>(start);
  const set = store.set;
  store.set = (v: T) => {
    set(v);
    try {
      localStorage.setItem(key, JSON.stringify(v));
    } catch {
      /* ignore */
    }
  };
  return store;
}

export const sidebarCollapsed = persisted("raven.sidebarCollapsed", false);
export const reduceMotion = persisted("raven.reduceMotion", false);

function applyMotion(v: boolean) {
  document.documentElement.toggleAttribute("data-reduce-motion", v);
}
applyMotion(reduceMotion.get());
const setMotion = reduceMotion.set;
reduceMotion.set = (v) => {
  setMotion(v);
  applyMotion(v);
};
