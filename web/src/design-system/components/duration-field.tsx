import { useId, useRef, useState } from "react";

import { Button } from "@/design-system/ui/button";
import { Field, FieldError, FieldLabel } from "@/design-system/ui/field";
import { Input } from "@/design-system/ui/input";

type Props = { label: string; seconds: number; min: number; max: number; onSave: (seconds: number) => void; saving?: boolean; error?: string; onReload?: () => void };

/**
 * The duration of one part of a video, edited in place. It saves on Enter or when the field loses focus, and only a changed
 * whole number within range; otherwise it says what is allowed. While `saving` it keeps the focus but takes no input.
 * `onReload` marks a save refused because the value changed meanwhile: `seconds` is then what was typed, until the person loads the latest.
 */
export function DurationField({ label, seconds, min, max, onSave, saving = false, error, onReload }: Props) {
  const id = useId();
  const input = useRef<HTMLInputElement>(null);
  // `onSave` as it was when typing began: the value may be reloaded meanwhile, and the save must still name what the person saw.
  // Text refused as out of range was never sent, so correcting it starts again from the current value.
  const [draft, setDraft] = useState<{ text: string; onSave: Props["onSave"]; refused?: boolean }>();
  const message = draft?.refused ? `Isi ${min} sampai ${max} detik.` : error;
  const save = () => {
    if (!draft || saving || onReload) return;
    const next = Number(draft.text);
    if (draft.text === "" || !Number.isInteger(next) || next < min || next > max) return setDraft({ ...draft, refused: true });
    setDraft(undefined);
    if (next !== seconds) draft.onSave(next);
  };
  return (
    <Field data-invalid={message ? true : undefined}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Input
        ref={input}
        id={id}
        aria-label={`${label}, durasi dalam detik`}
        type="number"
        inputMode="numeric"
        min={min}
        max={max}
        value={draft?.text ?? seconds}
        readOnly={saving || onReload !== undefined}
        aria-busy={saving || undefined}
        aria-invalid={message ? true : undefined}
        aria-describedby={message ? `${id}-error` : undefined}
        onChange={(e) => setDraft({ text: e.target.value, onSave: draft && !draft.refused ? draft.onSave : onSave, refused: draft?.refused })}
        onBlur={save}
        onKeyDown={(e) => e.key === "Enter" && save()}
        className="max-md:h-11"
      />
      {message ? <FieldError id={`${id}-error`}>{message}</FieldError> : null}
      {onReload ? (
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="max-md:h-11"
          loading={saving}
          onClick={() => {
            input.current?.focus(); // this button goes away with the refused value
            onReload();
          }}
        >
          Muat versi terbaru
        </Button>
      ) : null}
    </Field>
  );
}
