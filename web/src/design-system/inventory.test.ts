import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

// Keeps the design system honest: every shared component is on the /design-system page and in the README.
const root = __dirname;
const showcase = readFileSync(join(root, "showcase/showcase-page.tsx"), "utf8");
const readme = readFileSync(join(root, "README.md"), "utf8");

/** Frames of the page itself: the showcase is rendered inside them, so they appear on it by being around it. */
const frame = new Set(["components/app-shell", "components/auth-shell", "ui/sidebar", "ui/sonner"]); // sonner: the AppShell mounts the one Toaster; the page has a Toast button

const pascal = (file: string) => file.split("-").map((w) => w[0]!.toUpperCase() + w.slice(1)).join("");

const files = (dir: string) => readdirSync(join(root, dir)).filter((f) => f.endsWith(".tsx")).map((f) => `${dir}/${f.replace(/\.tsx$/, "")}`);

describe("design system inventory", () => {
  for (const name of [...files("ui"), ...files("components")]) {
    it(`${name} is documented and shown`, () => {
      const component = pascal(name.split("/")[1]!);
      expect(readme, "a README table row named in bold").toMatch(new RegExp(`\\*\\*[^*]*${component}[^*]*\\*\\*`));
      if (!frame.has(name)) expect(showcase, "rendered by the showcase").toContain(`<${component}`);
    });
  }
});
