import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

// Keeps the design system honest: every shared component is on the /design-system page and in the README.
const root = __dirname;
const showcase = readFileSync(join(root, "showcase/showcase-page.tsx"), "utf8");
const readme = readFileSync(join(root, "README.md"), "utf8").toLowerCase();

/** Frames of the page itself: the showcase is rendered inside them, so they appear on it by being around it. */
const frame = new Set(["components/app-shell", "components/auth-shell", "ui/sidebar", "ui/sonner"]); // sonner: the AppShell mounts the one Toaster; the page has a Toast button

const files = (dir: string) => readdirSync(join(root, dir)).filter((f) => f.endsWith(".tsx")).map((f) => `${dir}/${f.replace(/\.tsx$/, "")}`);

describe("design system inventory", () => {
  for (const name of [...files("ui"), ...files("components")]) {
    it(`${name} is documented and shown`, () => {
      expect(readme, "listed in README.md").toContain(name.split("/")[1]!.replaceAll("-", ""));
      if (!frame.has(name)) expect(showcase, "imported by the showcase").toContain(`@/design-system/${name}"`);
    });
  }
});
