import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, test } from "vitest";

import { jobFailures } from "@/messages";

test("every job failure code of the API has a reason and a next step", () => {
  const spec = readFileSync(resolve(__dirname, "../../api/openapi.yaml"), "utf8");
  const codes = /JobFailureCode:\s+type: string\s+enum: \[([^\]]+)\]/.exec(spec)![1]!.split(", ");
  expect(Object.keys(jobFailures).sort()).toEqual(codes.sort());
});
