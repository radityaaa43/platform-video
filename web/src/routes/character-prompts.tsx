import { CheckIcon, CopyIcon } from "lucide-react";
import { useState } from "react";

import type { components } from "@/api/schema";
import { DataList, DataListRow } from "@/design-system/components/data-list";
import { FoldedGroup } from "@/design-system/components/folded-group";
import { Section } from "@/design-system/components/section";
import { Button } from "@/design-system/ui/button";

type FilledPrompt = components["schemas"]["FilledPrompt"];

/** The Step 01 to 05 Prompt Templates filled for this Character Version, for an operator working outside Studio. The API leaves them out for Client roles. */
export function PromptPanel({ prompts }: { prompts?: FilledPrompt[] }) {
  if (!prompts) return null;
  return (
    <Section title="Prompt Template SOP">
      <p className="max-w-[70ch] text-muted-foreground">
        {prompts.length === 0
          ? "Isi subjek dan kata ganti agar Prompt Template terisi."
          : "Prompt Langkah 01 sampai 05 sudah terisi untuk versi ini, siap disalin ke tool vendor. Ganti [space] dan [place] dengan Scene yang dipakai."}
      </p>
      {prompts.length > 0 ? (
        <FoldedGroup title={`Prompt siap disalin (${prompts.length})`}>
          <DataList>
            {prompts.map((p) => (
              <PromptRow key={`${p.templateId}@${p.version}:${p.text}`} p={p} />
            ))}
          </DataList>
        </FoldedGroup>
      ) : null}
    </Section>
  );
}

export function PromptRow({ p }: { p: FilledPrompt }) {
  const [copied, setCopied] = useState(false);
  const ref = `${p.templateId}@${p.version}`;
  return (
    <DataListRow
      title={
        <span className="flex flex-wrap items-center gap-2">
          <span className="text-meta font-normal text-muted-foreground">Langkah {p.step}</span>
          <span className="font-mono text-sm">{ref}</span>
        </span>
      }
      meta={
        <>
          <span className="block break-words">
            {p.model} · {p.settings}
          </span>
          <span className="mt-2 block whitespace-pre-line break-words text-foreground">{p.text}</span>
        </>
      }
      trailing={
        <Button
          variant="outline"
          size="sm"
          aria-label={`Salin prompt ${ref}`}
          className="max-md:h-11"
          onClick={() => {
            void navigator.clipboard.writeText(p.text).then(() => setCopied(true));
          }}
        >
          {copied ? <CheckIcon data-icon="inline-start" /> : <CopyIcon data-icon="inline-start" />}
          {copied ? "Tersalin" : "Salin"}
        </Button>
      }
    />
  );
}
