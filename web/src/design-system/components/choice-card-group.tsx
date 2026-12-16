import { Field, FieldContent, FieldDescription, FieldLabel, FieldTitle } from "@/design-system/ui/field";
import { RadioGroup, RadioGroupItem } from "@/design-system/ui/radio-group";

type Choice = { value: string; title: string; description: React.ReactNode; disabled?: boolean };

/**
 * One choice among two or three that need a sentence each: the options as cards, the whole card is the target, the
 * chosen one has the primary border. A RadioGroup underneath, so arrow keys, Tab and form submission work as usual.
 * Name it with `label`.
 */
export function ChoiceCardGroup({ name, label, choices, defaultValue, idPrefix }: { name: string; label: string; choices: Choice[]; defaultValue: string; idPrefix: string }) {
  return (
    <RadioGroup name={name} defaultValue={defaultValue} aria-label={label} className="grid gap-3 sm:grid-cols-2">
      {choices.map((c) => (
        <FieldLabel key={c.value} htmlFor={`${idPrefix}-${c.value}`}>
          <Field orientation="horizontal" data-disabled={c.disabled ? true : undefined}>
            <FieldContent>
              <FieldTitle>{c.title}</FieldTitle>
              <FieldDescription>{c.description}</FieldDescription>
            </FieldContent>
            <RadioGroupItem id={`${idPrefix}-${c.value}`} value={c.value} disabled={c.disabled} />
          </Field>
        </FieldLabel>
      ))}
    </RadioGroup>
  );
}
