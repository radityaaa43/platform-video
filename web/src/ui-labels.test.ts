import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";
import { expect, it } from "vitest";

// Terms the "UI labels" table of GLOSSARY.md replaces on screen. Code, API values and comments keep them.
const replaced =
  /Brand Mandate|Publication (Package|Hold|Intent)|Render Job|Approved Claim|Usage Grant|Segregation of Duties|Production Route|Takedown Task|Auto Publication|Approval Policy|\b(package|keyframe|study|purge|terbit|menerbitkan|dipublikasikan)\b|di-Purge|paket (publikasi|unggah)|\b(PASS|FAIL)\b/i;
/** One word that does not start with a capital, or is all capitals, is a path, a key or an API value ("/purge", "keyframe", "PASS"), not a label. */
const isValue = (text: string) => /^([^A-Z\s]\S*|[A-Z_]+)$/.test(text);

const files = readdirSync(__dirname, { recursive: true, encoding: "utf8" }).filter((f) => /\.tsx?$/.test(f) && !/\.test\.tsx?$|schema\.d\.ts$/.test(f));

function shownText(file: string): string[] {
  const found: string[] = [];
  const visit = (node: ts.Node) => {
    if (ts.isImportDeclaration(node)) return;
    if (ts.isStringLiteralLike(node) || ts.isJsxText(node) || ts.isTemplateHead(node) || ts.isTemplateMiddle(node) || ts.isTemplateTail(node)) found.push(node.text.trim());
    ts.forEachChild(node, visit);
  };
  visit(ts.createSourceFile(file, readFileSync(join(__dirname, file), "utf8"), ts.ScriptTarget.Latest, true, file.endsWith("x") ? ts.ScriptKind.TSX : ts.ScriptKind.TS));
  return found;
}

it("shows no term that the glossary replaces with an Indonesian label", () => {
  const shown = files.flatMap((f) => shownText(f).filter((text) => replaced.test(text) && !isValue(text)).map((text) => `${f}: ${text}`));
  expect(shown).toEqual([]);
});
