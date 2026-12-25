# Design references for Studio

Research date: 2026-12-14. Purpose: ground Studio's design system in public documentation of
professional tools whose problems overlap ours. We borrow principles, never identity: no brand
typefaces, logos, signature colours or distinctive layouts of any product.

Legend: **[verified]** read on the cited page; **[unverified]** from memory or a search snippet,
not confirmed on the page. Numbers in brackets refer to the citations list.

## 1. Frame.io — video review and approval

**Informs:** Brand Approver review of Publication Packages, QC Reviewer notes on Takes.

**Foundations:** Frame.io publishes no design system; no visual foundations could be verified.

**Patterns worth borrowing [verified 1, 2]:**
- Comment on timecode: pausing and typing creates a comment pinned to the frame; typing
  auto-pauses playback. Clicking a comment card seeks the player to that frame. Range comments
  span two timecodes.
- Comments panel sorts by Timecode (default), Newest, Oldest, Commenter or Completed; filters by
  annotations, attachments, unread, hashtag or person; each comment can be "Marked As Complete".
- Internal vs public comments: internal comments are never visible to external reviewers and
  show a lock icon. This maps directly to Agency-internal QC notes vs Brand Approver feedback.
- Frame annotations (drawing on the paused frame) attached to a comment.

**Do not copy:** the dark purple-tinted player chrome, logo, or the exact comment-bubble styling.

## 2. Linear — dense, keyboard-first work tool

**Informs:** Editor and Account Manager long sessions; Shot and Take lists; bulk actions.

**Foundations [verified 3]:** Inter for UI text and Inter Display for headings. The 2024 redesign
moved theme generation from HSL to LCH and defines a theme from three inputs (base colour, accent
colour, contrast) instead of 98 variables; the contrast input yields high-contrast themes for
accessibility. They "limited how much chrome (blue)" entered the palette to return to "a more
neutral and timeless appearance", and darkened text in light mode / lightened it in dark mode.
Spacing unit, radius values and base font size are not published **[unverified]**.

**Patterns worth borrowing [verified 4]:**
- Selection model: X selects the highlighted row, Shift+arrow extends, Cmd/Ctrl+A selects the
  filtered set, Esc clears. With a selection, Cmd/Ctrl+K opens a command bar of actions;
  right-click gives the same actions; common bulk actions appear in a bottom toolbar.
- Views as saved filters over the same objects (list, board, split) without changing the data.

**Do not copy:** Linear's dark theme, marketing look, logo or icons.

## 3. Vercel Geist — minimal neutral-first system

**Informs:** overall minimal aesthetic, colour step semantics, elevation presets.

**Foundations [verified 5, 6, 7]:**
- Type is consumed as Tailwind classes that bundle size, line height, tracking and weight.
  `text-copy-14` is the "most commonly used text style"; `text-label-14` the "most common text
  style of all. Used in many menus"; 13px label/copy for secondary text "where space is a
  premium"; 12px for tertiary text in busy views; tabular numerals for numbers.
- 10 colour scales (gray, gray-alpha, blue, red, amber, green, teal, purple, pink), P3 on
  supported displays. Each scale has 10 steps with fixed roles: 1–3 component backgrounds
  (default/hover/active), 4–6 borders (default/hover/active), 7–8 high-contrast backgrounds,
  9–10 secondary/primary text. Two page backgrounds. Solid gray by default; gray-alpha only when
  the surface must show through. "Draw each border once."
- Materials bundle radius, fill, stroke and shadow by elevation: base/small 6px, medium/large
  12px, tooltip 6px, menu and modal 12px, fullscreen 16px. "Favor the lowest elevation that
  still reads as elevated"; "don't rely on shadow alone".

**Do not copy:** the Geist typeface pairing as a signature, the black-and-white Vercel brand
look, the triangle mark.

## 4. GitHub Primer — accessible product system

**Informs:** colour roles, status vocabulary, responsive split-page layout.

**Foundations [verified 8, 9, 10]:**
- Body medium is 0.875rem (14px) at line height 1.5; body large 1rem; small 0.75rem. Title
  medium 1.25rem/600, title large 2rem/600. Tokens in rem for zoom; line heights align to a
  4px grid.
- Colour: base → functional → component tokens. Semantic roles: accent (links, selected, focus),
  success, attention (warnings, in-progress), danger, open, closed, done. Background and border
  have `muted` and `emphasis` variants. Borders use steps 7–8; high-contrast themes target 7:1.
- Layout viewport ranges: narrow < 768px (1 column), regular ≥ 768px (up to 2), wide ≥ 1400px
  (up to 3). Split page: left pane with its own scroll for list-detail; on narrow screens the
  list and detail become separate pages.

**Pattern worth borrowing:** list-detail split page that collapses to drill-in on phones —
exactly the Brand Approver mobile case.

**Do not copy:** Mona Sans (GitHub's brand face), Octicons, GitHub's green primary button.

## 5. Atlassian Design System — workflow and approvals at scale

**Informs:** spacing tokens, radius by role, elevation, focus ring.

**Foundations [verified 11, 12, 13, 14]:**
- 8px base unit; `space.100` = 8px, suffix is percent of base (`space.050` = 4px). 0–8px for
  compact UI, 12–24px for less dense UI; scale to 80px.
- `font.body` 14px/20px is the in-component default; body small 12/16; body large 16/24 for
  long-form.
- Radius by role: 2px badges/checkboxes, 4px tags/lozenges/compact buttons, 6px buttons and
  inputs, 8px cards and menus, 12px modals and tables, 16px video player containers, full for
  avatars.
- Focus ring sits 2px outside the component with radius = component radius + 2px.
- Elevation: sunken, default, raised (movable cards only), overlay (menus, dialogs). In dark
  theme higher surfaces are lighter, still paired with shadows. "Avoid excessive use of raised
  and overlay."

**Do not copy:** Atlassian Sans, Charlie Sans, the Atlassian blue, Jira's lozenge styling.

## 6. IBM Carbon — data-dense enterprise tables and status

**Informs:** Shot/Take/Campaign tables, status indicators for QC and job state.

**Foundations [verified 15, 16, 17, 18]:**
- IBM Plex; "productive" type set for product UI (condensed, task-focused) vs "expressive" for
  editorial. Scale starts at 12px: 12, 14, 16, 18, 20, 24, 28, 32…
- Spacing tokens: 2, 4, 8, 12, 16, 24, 32, 40, 48, 64, 80, 96, 160px.
- Four themes (White, Gray 10, Gray 90, Gray 100) share tokens and roles; only values change.
- Data table: five row sizes (xs–xl); header, toolbar, batch-action bar and pagination heights
  match row height. Batch action bar replaces the toolbar when rows are selected and disables
  per-row actions. Skeleton states instead of spinners. Row hover always on. Fewer than three row
  actions stay inline as icon buttons. Exact pixel heights (believed 24/32/40/48/64)
  **[unverified]**.
- Status indicators: at least two of colour, shape, symbol; WCAG compliance wants three of
  symbol, shape, colour, type; pair shapes with text labels.

**Do not copy:** IBM Plex as identity, the square zero-radius IBM look, IBM blue 60.

## 7. Adobe Spectrum — creative tools across desktop and mobile

**Informs:** desktop vs phone density for Approvers; type for media tools.

**Foundations [verified 19, 20]:** Major Second scale (1.125); `font-size-100` = 14px, with 10,
11, 12, 16, 18, 20… Body and code use 1.5× line height; component and detail text uses ~130%
at small sizes down to 115% at large. Adobe Clean Spectrum VF is the default face. Separate
desktop and mobile scales, with mobile components 1.25× larger and mobile at ≤ 768px
**[unverified: from search snippet, platform-scale page has been restructured]**.

**Pattern worth borrowing:** one token set, two scales — a "medium" desktop density and a
"large" touch density, rather than two designs.

**Do not copy:** Adobe Clean, Adobe red, Creative Cloud app chrome.

## 8. shadcn/ui — our component baseline

**Informs:** how every principle above lands in our stack.

**Foundations [verified 21]:** semantic CSS variables in `:root` and `.dark`, exposed via
Tailwind `@theme inline`; `background`/`foreground` pairs (`primary` + `primary-foreground`).
Default `--radius: 0.625rem` (10px) with derived `--radius-sm` (×0.6) through `--radius-4xl`.
Default palette is achromatic OKLCH neutrals; `--ring` drives focus; dark borders use
`oklch(1 0 0 / 10%)`. New tokens (e.g. `--warning`) are added the same way.

**Implication:** tune tokens, not component classes; lower the 10px default radius (Geist and
Atlassian controls use 6px).

## Not used

- **Shopify Polaris:** token pages failed to load; the site now redirects to shopify.dev. A search
  snippet reports a 4px space base **[unverified]**.
- Descript, Runway, Figma, Notion, Raycast, Height, Attio: no comparable public foundations docs.

## What designers recommend for dashboards

**Method and limits.** Reddit is blocked for our search and fetch tools, so no subreddit thread
could be read: **all Reddit input is missing**. Designer News returned no relevant results.
Hacker News threads were read directly; component.gallery [27] and designsystemsrepo.com [28]
were read but only catalogue systems (both list Carbon, Atlassian, Primer, Polaris, Spectrum,
Ant Design) without ranking them. adele.uxpin.com was not checked. The sample is small and
anecdotal.

**Mentions in threads read:**

| System | Threads (date) | Reasons given | Criticisms |
|---|---|---|---|
| IBM Carbon | [22] May 2025 | "the most encompassing one", icons, pictograms and patterns integrated; modern styling architecture | "tons of bugs", had to fork packages and write glue code; "IBM cloud PTSD" association |
| Ant Design | [23] Oct 2018, [24] Dec 2022, [22] May 2025 | breadth of components, admin-oriented Ant Pro; "quite good for building dense UIs and data visualisation" | none recorded in these threads |
| Blueprint (Palantir) | [22] May 2025, [23] Oct 2018 | "very functional, dense UIs"; desktop-app feel | "lacks a lot of built-in components" vs Ant; desktop-only, not responsive **[unverified: 2016–2018 search snippets]** |
| shadcn/ui (Radix, now Base UI) | [25] Sep 2024, [26] ~May 2026 | easy to re-theme for a brand, Figma integration, sensible for small teams; headless primitives "will save your bacon" | projects are "nearly immediately identifiable" because teams keep defaults; "makes mine look LLM generated"; reply: it is "a design system for design systems", meant to be customised |
| PatternFly, Cloudscape, Atlaskit | [24] Dec 2022 | PatternFly "good for dashboards and administration"; Cloudscape "surprisingly practical" | single mentions only |

Mantine and Tremor were reported in an HN search summary but the threads were not read
**[unverified]**. Recurring reasons across threads: component breadth (especially tables),
density, and theming; accessibility and docs quality were rarely the stated reason.

**Ranking by how often recommended for dense dashboards (this sample):**
1. Carbon — most complete, but heavy and IBM-flavoured.
2. Ant Design — broadest admin component set; distinctive look.
3. Blueprint — the "dense desktop" choice; weak on mobile.
4. shadcn/ui over a headless layer — favoured for theming freedom; criticised for sameness.

**Fit for Studio.** Our stack is already shadcn/ui on Base UI with Tailwind 4, so the practical
answer is to keep shadcn as the implementation and borrow *patterns* from the top three: Carbon's
table sizes, batch-action bar and status rules; Ant Design's table feature checklist (filter,
sort, column settings); Blueprint's desktop density for Editor and QC views. Blueprint's
desktop-only stance does not fit Brand Approvers on phones. The main community criticism of
shadcn — default sameness — is addressed by the token work in the principles below (radius,
neutrals, accent, density), not by switching libraries. None of the threads discussed
localisation, so Indonesian-UI fit is untested by this evidence.

## Second pass: wider search (Dec 2026)

**Method and limits.** A second search looked for any ranked list of dashboard design systems. None
exists: results are template-seller roundups [29] and editorial lists. The zeroheight Design System
Awards [32] judge adoption, documentation and governance, not dashboard UI, so they do not rank
candidates for Studio. Reddit is still blocked for our tools; the one usable proxy is a roundup that
cites eight Reddit threads (r/DesignSystems, r/UXDesign, r/UI_Design, r/FigmaDesign, r/nextjs,
r/PowerBI) [30]. Its publisher sells a DESIGN.md library, so treat its verdicts as one author's
synthesis, not a survey.

**What the wider search adds:**

- **No single winner.** The Reddit roundup says so outright [30]; it maps Radix + shadcn/ui to React
  flexibility, IBM Carbon to "data visualization depth" (quoting r/UI_Design: "IBM carbon and other
  data heavy design systems would be a good starting point"), and AWS Cloudscape to "enterprise
  console patterns".
- **AWS Cloudscape** [31] is new to this file and fits our Operate screens: two densities
  (comfortable default, compact on a 4px base, per table not per page, user-switchable and
  remembered), a compact status indicator for tables and headers, and loading guidance (pending
  indicator after about 1–10 s, warning on partial failure). [verified on the search index; the
  component API pages were not read]
- **Products to study, not systems to adopt:** Linear, Stripe, Ramp and Vercel recur as references
  for restraint and tables [29][30]. Linear and Vercel are already covered above.
- **Generic kits miss dashboard needs.** A UI kit is "not a substitute for written spacing/color/type
  decisions" [30], which matches the shadcn "sameness" complaint in the forum section.

**Updated ranking for Studio (both passes):** IBM Carbon and AWS Cloudscape lead for dense
production screens; Ant Design follows for table features; shadcn/ui on Base UI stays our
implementation, with our own tokens. Nothing here argues for switching libraries.

## Cross-cutting principles for Studio

1. **Neutral first, one accent, semantic status colours.** Geist, Linear and shadcn all keep
   chrome achromatic; Linear deliberately reduced chroma. Use one accent for primary action,
   selection and focus (Primer's `accent` role); reserve success/attention/danger for state.
   Disagreement: Primer uses green for primary buttons; Geist and shadcn use near-black. For
   Studio, near-black primary plus one accent avoids clashing with PASS green.
2. **14px body, 13px dense secondary, 12px floor.** Primer, Atlassian, Spectrum and Geist all
   centre on 14px; Geist adds 13px for "space is a premium" views. Use 14px default, 13px in
   Shot/Take tables and metadata, 12px only for tertiary labels. Tabular numerals for cost,
   duration and timecode. On phones (Approver) step up to 16px body (Spectrum's two scales).
3. **4px grid, 8px rhythm.** Carbon and Polaris use 2/4px increments; Atlassian's base is 8px
   with 4px half-steps. These agree in practice: use Tailwind's 4px spacing, prefer multiples of
   8 between blocks.
4. **Restrained, role-based radius.** Atlassian 2/4/6/8/12; Geist 6/12/16; Carbon near zero.
   Choose 4px tags, 6px controls, 8px cards and menus, 12px dialogs; never pill buttons except
   avatars. Video frames: small radius only on the container, never cropping the 9:16 image.
5. **Borders over shadows; shadows only for floating layers.** Geist ("lowest elevation that
   still reads"), Atlassian ("avoid excessive raised and overlay"). Cards and panels sit on
   borders; menus, popovers and dialogs get one shadow. In dark mode raise surfaces by lightness.
6. **Status is text plus colour plus shape.** Carbon requires at least two cues, three for WCAG;
   Primer separates roles. Take QC PASS/FAIL, render job state and approval state always carry an
   Indonesian label (e.g. "Lulus" — "Passed") plus icon, never colour alone. QC and approval use
   visually distinct indicators, mirroring the domain rule that they are separate.
7. **Keyboard-first selection and a command menu for production staff.** Linear's X /
   Shift-extend / Cmd+K and Carbon's batch-action bar converge: select rows, then act in bulk.
   Bulk paid operations must still confirm cost (domain rule: never blindly retry paid calls).
8. **Review on the media, not beside it.** Frame.io's timecode-anchored comments, internal vs
   external visibility and mark-complete fit Take QC and Package approval; Primer's split page
   collapses to drill-in for the Approver on a phone.

**Focus style:** Atlassian (2px offset, radius + 2px) and shadcn (`ring` token) agree on a
visible offset ring; use a 2px accent ring with offset to meet WCAG 2.2 focus-appearance intent.
**Light/dark:** all systems theme by token swap; ship light first, add dark as a second token
set for long editing sessions.

## Citations

1. https://help.frame.io/en/articles/9105251-commenting-on-your-media
2. https://help.frame.io/en/articles/9105278-comments-panel-overview
3. https://linear.app/now/how-we-redesigned-the-linear-ui
4. https://linear.app/docs/creating-issues (redirect target of /docs/select-issues)
5. https://vercel.com/geist/typography
6. https://vercel.com/geist/colors
7. https://vercel.com/geist/materials
8. https://primer.style/product/primitives/typography/
9. https://primer.style/product/getting-started/foundations/color-usage/
10. https://primer.style/product/getting-started/foundations/layout/
11. https://atlassian.design/foundations/spacing
12. https://atlassian.design/foundations/typography
13. https://atlassian.design/foundations/radius
14. https://atlassian.design/foundations/elevation
15. https://www.carbondesignsystem.com/building-blocks/foundations/typography/overview
16. https://www.carbondesignsystem.com/building-blocks/foundations/spacing/overview
17. https://www.carbondesignsystem.com/building-blocks/foundations/themes/overview
18. https://www.carbondesignsystem.com/building-blocks/core/components/data-table/guidelines and
    https://www.carbondesignsystem.com/building-blocks/core/patterns/status-indicators
19. https://spectrum.adobe.com/foundations/typography/typography-system
20. https://spectrum.adobe.com/page/typography/ and https://spectrum.adobe.com/page/platform-scale
    (scale ratio from search snippet only)
21. https://ui.shadcn.com/docs/theming
22. https://news.ycombinator.com/item?id=43925732 (Ask HN: high-information density UIs, May 2025)
23. https://news.ycombinator.com/item?id=18236022 (Blueprint vs Ant Design assessment, Oct 2018)
24. https://news.ycombinator.com/item?id=33945219 (Elastic UI thread, alternatives, Dec 2022)
25. https://news.ycombinator.com/item?id=41579014 (Ask HN: internal UI component library, Sep 2024)
26. https://news.ycombinator.com/item?id=47984512 (shadcn/ui thread, about May 2026)
27. https://component.gallery/design-systems/
28. https://designsystemsrepo.com/design-systems/
29. https://adminlte.io/blog/saas-dashboard-design-examples/ and https://wrappixel.com/blog/best-dashboard-designs (template-seller roundups, 2026)
30. https://duply.ai/blog/best-design-systems-for-dashboards-reddit (21 Aug 2026; vendor-published). Reddit threads cited there include r/UI_Design "good resources on designing dashboards for saas" (gnafzi) and r/DesignSystems "Recommendation Design System" (1pzj3yx)
31. https://cloudscape.design/foundation/visual-foundation/content-density/ and https://cloudscape.design/components/status-indicator
32. https://awards.zeroheight.com/
