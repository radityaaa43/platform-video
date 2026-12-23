import { useRef, useState } from "react";

import { Field, FieldError, FieldLabel } from "@/design-system/ui/field";
import { Textarea } from "@/design-system/ui/textarea";
import { reasonNeeded, type Verdict } from "@/routes/qc-form";

/** The note of a QC decision, which a FAIL must have. `lacksReason` says whether a submit has to stop, and then shows the error and moves focus to `field`. */
export function useReviewNotes(id: string, result: Verdict | null) {
  const [notes, setNotes] = useState("");
  const [refused, setRefused] = useState(false);
  const input = useRef<HTMLTextAreaElement>(null);
  const failed = result === "FAIL";
  const missing = failed && !notes.trim();
  const invalid = refused && missing;
  const lacksReason = () => {
    if (!missing) return false;
    setRefused(true);
    input.current?.focus();
    return true;
  };
  const field = (
    <Field data-invalid={invalid ? true : undefined}>
      <FieldLabel htmlFor={id} required={failed}>{failed ? "Alasan gagal" : "Catatan (opsional)"}</FieldLabel>
      <Textarea
        id={id}
        ref={input}
        value={notes}
        onChange={(e) => setNotes(e.target.value)}
        maxLength={1000}
        rows={2}
        aria-required={failed}
        {...(invalid ? { "aria-invalid": true, "aria-describedby": `${id}-error` } : {})}
      />
      {invalid ? <FieldError id={`${id}-error`}>{reasonNeeded}</FieldError> : null}
    </Field>
  );
  return { notes, lacksReason, field };
}
