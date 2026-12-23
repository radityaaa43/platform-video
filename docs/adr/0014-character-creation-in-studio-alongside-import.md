# Character creation in Studio alongside import

**Status:** Accepted · 20 December 2026, amended 24 December 2026 for the Scene test of an Agency-owned Character

**Context.** Plan §3.3 has operators run Production SOP Steps 01–05 (master portrait, realistic skin, reference angles, Scene test, voice design, lip-sync test) outside Studio in vendor tools, and import the results into a draft Character Version. The Agency wants both: operators may keep working outside Studio, and Editors may run the same steps inside Studio with the SOP's Prompt Templates.

**Decision.** Both paths end in the same Character acceptance gate. Each in-Studio result is a **Character Study**: an immutable record with its Render Job, Prompt Template, model and settings. An Editor chooses a Study as the master portrait, an angle, a Voice Version or gate evidence, exactly as an imported file would serve. For the outside path, Studio shows the same Prompt Templates filled for the Character, to copy.

- Generating Studies needs the same permission as editing a Character Version (`ManageCatalog`). Client roles never see prompts.
- A reference photo of a real person (Step 01 on an existing image, Step 02 trait extraction) requires a recorded licence or consent note, audited like a Real Footage import, and the Step 02 prompt asks for a new fictional adult, not a likeness.
- Studies are outside the Generation Limit, which is defined per Shot. Each action asks for 1 to 4 results and shows its estimate.
- A Study's Cost Entry is attributed to the Character's Brand, or to Agency Overhead for an Agency-owned Character, and to the Character Version; it has no Campaign, Variant or Shot (ADR-0013).
- A cross-scene Study (café, beach) is only compared for a Brand's Character, whose Scene test names a Scene. For an Agency-owned Character it can be chosen as the Scene test, because that test names a setting (ADR-0008).

**Alternatives considered.**
- Outside only (plan §3.3 as written): keeps the SOP's vendor UIs but leaves no record of prompts, models or costs, and every operator retypes the prompts.
- Inside only: forces the Agency to drop vendor tools it already uses well.

**Consequences.** Render Jobs and Cost Entries are no longer always owned by a Shot. Plan §3.3 is superseded where it says the steps happen outside the platform.
