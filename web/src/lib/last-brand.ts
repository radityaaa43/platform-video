import { useEffect, useState } from "react";

import { api } from "@/api/client";
import type { components } from "@/api/schema";

type MyBrand = components["schemas"]["MyBrand"];

/** localStorage key of one person's last opened Brand: the key carries the email, so two people on one browser never share it. */
const keyOf = (email: string) => `studio-last-brand:${email}`;

function remembered(email: string): number | null {
  try {
    const id = Number(localStorage.getItem(keyOf(email)));
    return Number.isInteger(id) && id > 0 ? id : null;
  } catch {
    return null; // storage blocked: nothing is remembered
  }
}

function remember(email: string, id: number | null) {
  try {
    if (id === null) localStorage.removeItem(keyOf(email));
    else localStorage.setItem(keyOf(email), String(id));
  } catch {
    /* see remembered() */
  }
}

/**
 * While a Brand the person is assigned to is open, remembers it. Elsewhere, returns the remembered Brand with its Client,
 * and only after the Brands this person may open (`GET /brands`) confirm it; if not, it is forgotten.
 */
export function useLastBrand(email: string, open?: { id: number; assigned: boolean }): MyBrand | undefined {
  const [last, setLast] = useState<MyBrand>();
  const openId = open?.id;
  const assigned = open?.assigned;
  useEffect(() => {
    if (openId !== undefined) {
      if (assigned) remember(email, openId);
      return;
    }
    const id = remembered(email);
    if (id === null) return;
    let stale = false;
    void api.GET("/brands").then(({ data }) => {
      if (stale || !data) return;
      const brand = data.brands.find((b) => b.id === id);
      if (!brand) remember(email, null);
      setLast(brand);
    });
    return () => {
      stale = true;
    };
  }, [email, openId, assigned]);
  return last && last.id === remembered(email) ? last : undefined; // not the Brand opened before this one
}
