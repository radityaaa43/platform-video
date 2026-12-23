import { useEffect, useImperativeHandle, useLayoutEffect, useRef, useState, type Ref } from "react";
import { useBlocker, useRouteLoaderData, type BlockerFunction } from "react-router";

import { ConfirmDialog } from "@/design-system/components/confirm-dialog";
import { Alert, AlertDescription, AlertTitle } from "@/design-system/ui/alert";
import type { appLoader } from "@/routes/app-layout";

/** sessionStorage keys carry the person's email, so two people in one tab never see each other's values. */
const prefix = "studio-unsaved:";
type Owner = { email: string; item: string };
const keyOf = ({ email, item }: Owner) => `${prefix}${email}:${item}`;

/** What a form held when the session ended, and the values it had opened with, which "changed" is measured against. */
export type Kept = { opened: string; values: URLSearchParams };

export function keep(owner: Owner, opened: string, values: string) {
  try {
    sessionStorage.setItem(keyOf(owner), JSON.stringify([opened, values]));
  } catch {
    /* storage blocked or full: nothing is kept */
  }
}

export function recall(owner: Owner): Kept | null {
  try {
    const kept = sessionStorage.getItem(keyOf(owner));
    if (!kept) return null;
    const [opened, values] = JSON.parse(kept) as [string, string];
    return { opened, values: new URLSearchParams(values) };
  } catch {
    return null; // see keep()
  }
}

export function forget(owner: Owner) {
  try {
    sessionStorage.removeItem(keyOf(owner));
  } catch {
    /* see keep() */
  }
}

/** Signing out leaves nobody's values behind in this tab. */
export function forgetAll() {
  try {
    const keys = Array.from({ length: sessionStorage.length }, (_, i) => sessionStorage.key(i));
    for (const key of keys) if (key?.startsWith(prefix)) sessionStorage.removeItem(key);
  } catch {
    /* see keep() */
  }
}

const useEmail = () => useRouteLoaderData<typeof appLoader>("app")?.user.email ?? "";

/** The values this person had typed for `item` when their session ended. UnsavedWork, once it guards the form, lets go of the stored copy. */
export function useKept(item: string): Kept | null {
  const email = useEmail();
  const [kept] = useState(() => recall({ email, item }));
  return kept;
}

/** Sorted, because a list of choices may load after the form opens and bring its fields in another order. */
const read = (form: HTMLFormElement) =>
  new URLSearchParams(
    [...new FormData(form)].map(([name, value]) => [name, String(value)]).sort((a, b) => (a.join("=") < b.join("=") ? -1 : 1)),
  ).toString();

type Guard = { changed: () => boolean; discard: () => void; leave: (then: () => void) => void };
export type UnsavedWorkRef = Pick<Guard, "leave">;

/** The guarded forms on screen. The router takes one blocker only, and a page can hold several forms. */
const guards = new Set<Guard>();
const changed = () => [...guards].filter((g) => g.changed());

/**
 * Put inside a form: asks before its unsaved changes are discarded, and keeps them in this tab when the session ends.
 * `ref.leave(then)` is for closing it: runs `then` at once when nothing changed, else after the person agrees. `kept` comes from
 * useKept and must already be in the fields; a new `saved` value means the last submit was stored.
 */
export function UnsavedWork({ ref, item, kept, saved }: { ref?: Ref<UnsavedWorkRef>; item: string; kept: Kept | null; saved?: unknown }) {
  const email = useEmail();
  const marker = useRef<HTMLInputElement>(null);
  const guard = useRef<Guard>(null);
  const opened = useRef("");
  const submitted = useRef<string>(null);
  const [asking, setAsking] = useState<{ then: () => void } | null>(null);

  useLayoutEffect(() => {
    const form = marker.current!.form!;
    const owner = { email, item };
    opened.current = kept?.opened ?? read(form);
    forget(owner);
    const current: Guard = {
      changed: () => read(form) !== opened.current,
      discard: () => {
        opened.current = read(form);
      },
      leave: (then) => (current.changed() ? setAsking({ then }) : then()),
    };
    const onSubmit = () => {
      submitted.current = read(form);
    };
    guard.current = current;
    guards.add(current);
    form.addEventListener("submit", onSubmit);
    return () => {
      guards.delete(current);
      form.removeEventListener("submit", onSubmit);
      // The person did not choose to leave: a 401 took the page to the sign-in page.
      if (window.location.pathname === "/login" && current.changed()) keep(owner, opened.current, read(form));
    };
  }, [email, item, kept]);

  // What was submitted is stored; anything typed since is still unsaved.
  useEffect(() => {
    if (saved && submitted.current !== null) opened.current = submitted.current;
  }, [saved]);

  useImperativeHandle(ref, () => ({ leave: (then) => guard.current?.leave(then) }), []);

  return (
    <>
      <input ref={marker} type="hidden" />
      {kept && !saved ? (
        <Alert role="status">
          <AlertTitle>Isian Anda dipulihkan</AlertTitle>
          <AlertDescription>Sesi Anda berakhir sebelum perubahan ini tersimpan. Periksa isiannya, lalu simpan.</AlertDescription>
        </Alert>
      ) : null}
      <ConfirmDialog
        open={asking !== null}
        onOpenChange={(open) => {
          if (!open) setAsking(null);
        }}
        title="Buang perubahan yang belum disimpan?"
        description="Isian Anda belum tersimpan dan akan hilang. Pilih Batal untuk kembali mengisi."
        confirmLabel="Buang perubahan"
        onConfirm={() => {
          guard.current?.discard();
          asking?.then();
        }}
      />
    </>
  );
}

// Another query is another Variant or tab, which takes the form off the page. A new hash only scrolls.
const leavesPage: BlockerFunction = ({ currentLocation: a, nextLocation: b }) => a.pathname + a.search !== b.pathname + b.search && changed().length > 0;

/** One per app: asks before a link, the Back button or closing the tab discards what a form on screen holds. */
export function LeaveGuard() {
  const blocker = useBlocker(leavesPage);
  useEffect(() => {
    if (blocker.state !== "blocked") return;
    // Staying needs no reset: the next navigation replaces this one.
    changed()[0]?.leave(() => {
      for (const guard of changed()) guard.discard();
      blocker.proceed();
    });
  }, [blocker]);
  useEffect(() => {
    const ask = (event: BeforeUnloadEvent) => {
      if (changed().length > 0) event.preventDefault();
    };
    window.addEventListener("beforeunload", ask);
    return () => window.removeEventListener("beforeunload", ask);
  }, []);
  return null;
}
