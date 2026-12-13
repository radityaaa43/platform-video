import { useSyncExternalStore } from "react";

const visibleMs = 4000;
const listeners = new Set<() => void>();
let current = "";
let timer: ReturnType<typeof setTimeout> | undefined;

function show(message: string) {
  current = message;
  listeners.forEach((listener) => listener());
}

/** Says that something was saved. One message at a time, announced politely and gone after a few seconds. */
export function toast(message: string) {
  show(message);
  clearTimeout(timer);
  timer = setTimeout(() => show(""), visibleMs);
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

export function useToast(): string {
  return useSyncExternalStore(subscribe, () => current, () => "");
}
