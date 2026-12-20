# Selected Take per Storyboard Version, without a new version

**Status:** Accepted · 20 December 2026

**Context.** Plan §3.7 says a change of selection produces a new Storyboard Version, and that an Editor chooses whether a Variant uses a shared Shot's new Take. The code instead stored one Selected Take per Shot, so a new selection on a shared Shot re-assembled every Variant. Takes only exist after a Storyboard Version is locked, so a new version per selection would mean re-locking for every choice.

**Decision.** The Selected Take belongs to one Storyboard Version and one Shot. Choosing it there makes that version's next Video Version and changes no other Storyboard Version. An Editor may apply the same Take to sibling Variants' versions explicitly. Changing a selection does not create a Storyboard Version; Video Versions remain the immutable record of what was assembled.

**Alternatives considered.**
- A new Storyboard Version per selection (plan §3.7 as written): every choice would need a lock and repeat the lock gate for nothing that changed creatively.
- One Selected Take per Shot (the code until now): a new Take for one Variant silently re-assembles the others.
