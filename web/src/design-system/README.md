# Studio design system

The Studio web app for the Agency production team. The names in examples are fictitious. Domain terms follow GLOSSARY.md and the accepted ADRs. The tokens live in `tokens.css` next to this file; this file explains them, and a mismatch between the two is a bug in one of them. `DESIGN.md` at the repo root holds the visual direction in brief and points here.

## Overview

The visual direction ("The Grading Suite"), its key characteristics and the accepted automated findings are in `DESIGN.md` at the repo root. This README holds the values and the components that implement it.

## Colors

Graphite with a single cyan voice. Values are exact; every pair below was measured with the WCAG relative-luminance formula.

### Neutral

- **Chrome** (dark `#0F0F0F`, light `#E7E7E5`): the frame around the working panel and the sidebar. CSS `--sidebar`; also the page background behind the auth card.
- **Panel** (dark `#151515`, light `#F5F5F4`): the working surface that holds pages. CSS `--background`.
- **Surface** (dark `#1C1C1C`, light `#FFFFFF`): cards, lists, dialogs, inputs. CSS `--card`, `--popover`.
- **Surface raised** (dark `#262626`, light `#EFEFED`): hover, selected row, muted fills, disabled controls. CSS `--muted`, `--secondary`, `--accent`.
- **Line** (dark `#2B2B2B`, light `#E0E0DD`): decorative dividers and card borders. CSS `--border`. It is never the only thing that identifies a control.
- **Line strong** (dark `#3D3D3D`, light `#C9C9C5`): outline-button borders, scrollbar thumbs. CSS `--border-strong`.
- **Control border** (dark `#6B6B6B`, light `#85857F`): borders of text fields, the only boundary a field has; also the shade of `scroll-cue`. CSS `--input`.
- **Text** (dark `#EDEDED`, light `#141414`) and **Text muted** (dark `#A3A3A3`, light `#5B5B57`): CSS `--foreground`, `--muted-foreground`.

### Accent and status

- **Accent** (dark `#5CD3E6`, light `#0A6E7F`) with **Accent ink** (dark `#03191D`, light `#FFFFFF`): primary buttons, links, focus ring, the active navigation icon, selected state. CSS `--primary`, `--ring`.
- **Warning** (dark `#F2B84B`, light `#865000`): waiting, held, attention. CSS `--warning`.
- **Success** (dark `#4CC38A`, light `#126B42`): QC PASS, approved. CSS `--success`.
- **Danger** (dark `#F27A7C`, light `#B3261E`): errors, FAIL, destructive actions. CSS `--destructive`.
- Each status and the accent have a **soft** tint for badges and alerts (`--primary-soft`, `--warning-soft`, `--success-soft`, `--destructive-soft`): 13 % of the hue over the surface in dark; a pale solid in light (`#E2EFF1`, `#F6EDDC`, `#E1F0E8`, `#F8E3E1`).
- **Identity tiles** (`--identity-1` to `--identity-6` with `--identity-foreground` for the initials, `#3E7A5C #8A5028 #A84A76 #8A6A2C #336B8F #9A5E2A`): stand-in logos for Clients and Brands until logos can be uploaded. Same in both themes; each keeps 5:1 with white initials.

### Contrast, measured

| Pair | Dark | Light |
|---|---|---|
| Text on panel | 15.6 | 16.9 |
| Text on surface | 14.6 | 18.4 |
| Muted text on panel | 7.2 | 6.3 |
| Muted text on surface | 6.8 | 6.8 |
| Muted text on raised | 6.0 | 5.9 |
| Muted text on chrome | 7.6 | 5.5 |
| Accent on surface (links, icons) | 9.7 | 5.9 |
| Accent ink on accent (primary button) | 10.3 | 5.9 |
| Danger on surface | 6.4 | 6.5 |
| Danger on its soft tint (alert) | 5.2 | 5.3 |
| Warning / success on surface | 9.5 / 7.7 | 6.6 / 6.6 |
| Control border on surface (needs 3:1) | 3.2 | 3.7 |
| Control border on panel | 3.4 | 3.4 |
| Focus ring on chrome (needs 3:1) | 10.9 | 4.8 |

The first prototype's field border (`#3D3D3D` on `#1C1C1C`, 1.6:1) failed 3:1, so fields use the control-border token and the decorative line stays quiet.

### Named rules

**The One Voice Rule.** Cyan is the only accent. It marks the current location, the one primary action on a screen and focus. If two things on a screen are cyan and both are not interactive state, one is wrong.

**The Status Is Words Rule.** A hue never carries state alone. Every status colour comes with a label or icon, and the label is the source of truth.

**The Footage Is Colour Rule.** The interface has no tinted neutrals and no decorative gradients, so product colour and original footage stay as they are.

## Typography

**Font: Plus Jakarta Sans Variable**, fallback `system-ui, sans-serif`. Chosen deliberately by the product owner in the v3 prototype review for its rounded, open forms that read clearly in Indonesian at 14 px. Automated checks flag it as an overused font; that finding is **accepted and intentional**.

- Licence: SIL Open Font License 1.1 (`web/node_modules/@fontsource-variable/plus-jakarta-sans/LICENSE`, copyright The Plus Jakarta Sans Project Authors). It allows embedding and redistribution with the licence kept.
- Delivery: the `@fontsource-variable/plus-jakarta-sans` package (pinned in `web/package.json`) ships the WOFF2 files. Vite copies the latin, latin-ext and vietnamese subsets into `dist/assets/` and the Go server serves them from the same origin, so no third-party font host is contacted and the Content-Security-Policy stays `default-src 'self'`. Browsers fetch only the subset a page needs (Indonesian text needs latin).
- The weight axis (200 to 800) is variable; the UI uses 400, 500, 600, 650 and 700.
- Ad fonts are never Studio's: they come from each Brand Kit.

### Hierarchy

- **Title** (700, 1.75rem / 1.25, -0.03em): one per page, the page's `h1`. Utility `text-title`.
- **Section** (650, 0.9375rem / 1.25, -0.02em): card titles, `h2`, empty-state titles. Utility `text-section`.
- **Body** (400, 0.875rem / 1.5): all running text and controls. Measure capped at 70ch.
- **Meta** (400, 0.8125rem / 1.25rem): counts, secondary lines. Utility `text-meta`.
- **Label** (500, 0.75rem): group labels in the sidebar, field hints.
- Controls use 600; navigation uses 500, and 600 when current.
- Everything is in rem so sizes follow the user's browser setting. Text fields are 16 px below 768 px so phones do not zoom on focus.
- Numbers use tabular figures everywhere (`font-variant-numeric: tabular-nums` on `html`), which keeps cost figures and timecodes aligned.
- Headings use `text-wrap: balance`. Letter-spacing never goes below -0.04em.

## Layout

A 4 px grid. Control gaps 8 to 12, group gaps 16 to 24, page padding 32 on desktop and 16 on phones, section gap 24. Pages cap at 85 rem and centre.

**The shell** (every signed-in page):

- **Sidebar**, 15.5 rem. From top: the Studio mark linking to Dashboard; navigation with **Dashboard** and **Client** (Agency staff), with a count badge on **Antrean QC** and, inside a Brand, on **Persetujuan**, and exactly one item marked current (the deepest page); **Design system** for Agency staff sits in the footer, not the main navigation (the route answers anyone else like a missing page); the **Brand switcher** area (on a Brand page it shows the open Brand with its Client and BrandNav under the card; for an Agency Admin without a Brand Assignment on it, a short note and the self-assignment button replace BrandNav, whose pages would all answer 404; elsewhere, the label "Brand terakhir dibuka" with the Brand this person opened last, kept in the browser per user and shown only while they may still open it, linking to the Brand's first page; with none, no slot at all); then, pushed to the bottom, the theme toggle, the user block (initials, email, role) and **Keluar**. The list scrolls to keep the current item in view, and an edge with more items beyond it is shaded (`scroll-cue` in tokens.css).
- **Top bar**, 56 px, on the chrome colour: on phones the menu button, then the breadcrumb (current page only on phones, full trail from 768 px). Page actions sit in the page header, not the top bar.
- **Working panel**: the rounded, bordered panel that scrolls. A new page starts at its top, Back and Forward return to the earlier position, and a change of filter or tab leaves it alone. The panel is `main#main`; the first focusable element on every page is the skip link "Langsung ke konten".
- Under 768 px the sidebar is a sheet from the left, opened from the menu button and closed on navigation. Touch targets there are 44 px.
- The signed-out pages (sign-in, Invitation, not found outside the shell) centre the Studio mark and one card of 24 rem on the chrome colour.

**Three page layouts** the shell hosts:

1. **Production Studio.** A compact header for Brand, Campaign and Variant. On desktop, 220 to 280 px on the left for the ordered Shot list, a flexible centre for the 9:16 preview on a neutral dark stage in both themes, and 320 to 380 px on the right for the script, candidates and QC. A duration strip navigates. Distinguish the Take being viewed from the saved Selected Take. Do not show QC scores. At medium widths the Shot list moves to the top; on phones the preview sits above the controls and context is kept when switching Shots.
2. **Approval.** Mobile first, no sidebar. Show the video with caption, Brand identity, package version, target account, cover, disclosure, changes since the previous version and timestamped comments. "Minta revisi" (Request revision) and "Setujui paket" (Approve package) never cover the video or subtitles. If the version changes while the page is open, stop the submit and show the latest version. The Client sees no vendor prices, internal prompts or private production notes.
3. **Operations.** Lists with search and filters for Brand, status, deadline and owner. Compact tables for repeated data, galleries only for visual assets, detail pages for investigation. Show "Data belum tersedia" (Data not yet available) for values that have not arrived. M4 adds dashboards built on work queues and verifiable metrics.

Breakpoints: 768 px (sidebar becomes a sheet), 1200 px (multi-column grids become one column).

## Elevation & Depth

Dark is tonal: panel `#151515`, surface `#1C1C1C`, raised `#262626`, each edge drawn with a 1 px line. No resting shadows. Light adds one soft lift so white cards separate from the pale panel.

- **Lift** (cards, lists, light theme only): `0 1px 2px rgb(20 20 20 / .05), 0 6px 16px -10px rgb(20 20 20 / .14)`. In dark it is `0 0 #0000`. Token `--lift`.
- **Overlay** (dialogs, the phone navigation sheet): `0 24px 64px -24px` at 60 % black in dark and 35 % in light. Token `--overlay`.
- **Scrim**: 60 % black in dark, 35 % graphite in light, with no blur. Token `--scrim`.

**The Floating Means Overlay Rule.** Only things that truly float get a shadow.

## Shapes

- 6 px: small controls, focus corners, inline chips.
- 8 px: buttons, text fields, navigation items, alerts.
- 10 px: identity tiles, the user block.
- 12 px: cards, lists, the working panel, empty states.
- 14 px: dialogs and sheets.
- Pill: badges and filter chips only.
- Borders are 1 px. No border is thicker than 2 px; no coloured bar runs down one side of a box.

## Components

- **Buttons.** 36 px high (44 on phones), 8 px radius, 600 weight, 14 px side padding, icon 16 px with 8 px gap. *Primary*: cyan fill with accent ink; hover brightens 10 %. *Outline*: surface fill, strong line. *Ghost*: transparent, raised fill on hover. *Destructive*: outline with danger text, soft danger fill on hover. *Disabled*: raised fill, muted text, line border. Focus: 2 px accent outline at a 2 px offset. One primary button per view.
- **Text fields.** 40 px high, 8 px radius, control border, surface fill. Focus: accent border plus a 3 px soft accent ring. Invalid: danger border; the message sits below, linked by `aria-describedby`. Label above, 14 px, 500.
- **Cards.** One level, for objects with a picture or several facts (a Brand): surface, 1 px line, 12 px radius, lift. Never inside another card.
- **Lists.** Rows sit directly on the working panel between 1 px dividers, with no box around them. Rows are at least 64 px and one link, with the chevron at the end. Hover tints the row and bleeds 12 px past the text edge.
- **Navigation.** 34 px items (44 on phones), 8 px radius, 18 px icon. Current: raised fill, text colour, 600 weight, accent icon. Hover: raised fill.
- **Dialogs.** 14 px radius, strong line, overlay shadow, 20 px padding, centred, 28 rem wide at most. Title 18 px; focus starts in the first field and returns to the trigger on close.
- **Alerts.** Inline, 8 px radius, tint only. Status: raised fill. Error: soft danger fill and danger text, `role="alert"`. No border, so an alert inside a card does not read as a nested card.
- **Empty states.** Surface tint with no border, 12 px radius, section title plus one sentence that says what will appear.
- **Identity tiles.** Initials of the first two words on an identity colour; 40 px in lists, 64 px in headers, 72 px on Brand cards.
- **Badges.** 24 px pills, 12 px, 600. Soft tint of the status hue with its text colour: accent (information, current), warning (waiting), success (PASS, approved), danger (FAIL, error), neutral raised (everything else). A badge states a status; plain attributes are text.
- **Toast.** One short confirmation after a save, top centre over the top bar (never over the page; keep it to one line on a phone), one at a time, inverted colours (foreground on background), 4 seconds, in a `role="status"` region so it is announced politely. Errors stay inline.
- **Breadcrumb.** 13.5 px, parents muted and linked, current page 600 and `aria-current="page"`.
- **Skip link.** Hidden above the viewport until focused, then a cyan pill at the top left.

## Motion

Motion explains a change of state; it does not decorate.

- Easing is an exponential ease-out, `cubic-bezier(0.16, 1, 0.3, 1)`, token `--ease-studio`.
- Colour and border changes 150 ms. Overlays and the phone sheet 150 to 200 ms. Nothing is longer than 300 ms; there are no scroll animations, parallax or looping decoration.
- **Reduced motion:** under `prefers-reduced-motion: reduce` every animation and transition is cut to 0.01 ms and does not repeat (global rule in `web/src/index.css`). Nothing depends on motion to be understood.

## Do's and Don'ts

### Do:
- **Do** use only the semantic tokens (`bg-card`, `text-muted-foreground`, `border-input`, `bg-primary`); a component never contains a raw colour and never has a `dark:` override.
- **Do** write UI copy in Indonesian, address the user as "Anda", keep trade terms (Client, Brand, SKU, Take, Shot) in English, and use the Indonesian label for the terms in GLOSSARY.md "UI labels".
- **Do** use verbs that state the consequence: "Pilih Take 02" (Select Take 02) changes the draft selection, additional cost Rp0; "Buat Take baru · estimasi Rp15.000" (Create new Take, estimate Rp15.000) sends a paid job after validation and shows attempts and the remaining cap.
- **Do** show "Menunggu konfirmasi Provider. Biaya masih dicadangkan." (Waiting for Provider confirmation. Cost is still reserved.) with the time of the last update, hide resend until the status is known, and never show an artificial progress percentage.
- **Do** keep the current Client and Brand visible, and keep irreversible or paid actions deliberate.
- **Do** target WCAG 2.2 AA: 4.5:1 text, 3:1 control boundaries and focus, visible keyboard focus in both themes, icon buttons with names, status as text, 44 px primary touch targets on phones, captions for media, keyboard alternatives for drag, 200 % zoom without horizontal scrolling.

### Don't:
- **Don't** add a second accent, gradient text, glass or blur as decoration, or gradients across panels.
- **Don't** nest cards, put a coloured stripe on one side of a box, or use badges for every attribute.
- **Don't** add marketing heroes, decorative statistics, repeated decorative icons or buttons without an action to work pages.
- **Don't** use hue alone for state, or show QC scores (QC is PASS or FAIL).
- **Don't** show vendor prices, internal prompts or private production notes to a Client.
- **Don't** style ad creative with Studio's tokens; ads use each Brand's Brand Kit.

## Folder layout

```
web/src/design-system/
  README.md        this file: principles, tokens, component inventory
  tokens.css       light and dark theme variables and the Tailwind @theme mapping
  ui/              shadcn primitives restyled with tokens (import from @/design-system/ui/...)
  components/      app composites built from the primitives (import from @/design-system/components/...)
  showcase/        the living page at /design-system (signed in, not in the navigation)
```

`inventory.test.ts` (run by `npm test`, so by `scripts/check.sh`) fails when a file in `ui/` or `components/` is missing from this README or from the showcase page. Components are reusable: variants and props, never page-specific styling or data.

Pages in `web/src/routes/` import only from `@/design-system/...` for UI. `web/components.json` points the shadcn CLI at `ui/` and `tokens.css`, so `npx shadcn@latest add <name>` lands in the right folder. After adding one, replace any `dark:` class and raw colour with tokens, then add it to the showcase and to this inventory.

## Component inventory

Every component uses semantic tokens only, works in both themes, and is covered by axe on the `/design-system` page in both themes at 1440 and 390 px.

### Primitives (`ui/`)

| Component | Use it when | Props and variants | Do / Don't |
|---|---|---|---|
| **Button** | Any action. | `variant`: default (accent fill), outline, secondary, ghost, destructive, link. `size`: xs, sm, default, lg, icon, icon-xs, icon-sm, icon-lg. `loading` shows a spinner, disables the button and sets `aria-busy`. `render` turns it into a link. | Do keep one default (primary) button per view. Do give icon buttons an `aria-label`. Don't swap the label while loading; keep the same words. |
| **Badge** | A short state or attribute label. | `variant`: default (accent soft), secondary, success, warning, destructive, outline, ghost, link. | Do prefer StatusBadge for workflow states. Don't badge plain attributes. |
| **Input** | A single-line text value. | Native input props, `aria-invalid` draws the danger border. | Do pair with Field and a visible label. Don't use a placeholder as the label. |
| **Textarea** | A multi-line text value (a Claim's text, one source per line). | Native textarea props, grows with its content; `aria-invalid` draws the danger border. | Do pair with Field and a visible label. Don't use for a single line; use Input. |
| **Checkbox** | One or several independent yes/no choices, such as the Products a Claim covers. | `checked`, `defaultChecked`, `onCheckedChange`, `name` and `value` for forms; `aria-invalid`. | Do give each one a visible label inside a Field. Don't use for exclusive choices; use RadioGroup. |
| **Field** (`FieldGroup`, `Field`, `FieldLabel`, `FieldDescription`, `FieldError`, `RequiredMark`) | Label, control, help and error as one unit. | `data-invalid` on Field; link the message with `aria-describedby`. `required` on FieldLabel (or `RequiredMark` in a legend) draws the asterisk; the control gets `aria-required` itself. | Do put the error below the control. Don't colour a message without words. |
| **Label** | The name of a control outside a Field (inside a Field use FieldLabel). | `htmlFor`. | Don't leave a control without a label. |
| **Select** | Choosing one of a short fixed list. | `items` (value and label), `defaultValue` or `value`, parts `SelectTrigger`, `SelectValue`, `SelectContent`, `SelectItem`. | Do give the trigger an accessible name. Don't use it for fewer than three options; use radio buttons. |
| **RadioGroup** | One choice among two to four, all visible. | `RadioGroup`, `RadioGroupItem` inside a Field. | Don't use for a long list. |
| **Switch** | One setting that is on or off and applies when the form is saved. | `checked` or `defaultChecked`, `onCheckedChange`, `disabled`, `size`: default, sm. Name it with a Field label (`htmlFor`). | Do describe both states in the help text. Don't use for an action that runs at once; use a Button. |
| **Card** | A standalone surface (the sign-in card, a dialog body) or an object with several facts, one level only. | `Card`, `CardHeader`, `CardTitle`, `CardDescription`, `CardAction`, `CardContent`, `CardFooter`. | Don't put a Card inside a Card or inside a bordered panel's list; use DataList rows. |
| **Alert** | An inline message tied to the content next to it. | `variant`: default (status), destructive (error, add `role="alert"`). Parts `AlertTitle`, `AlertDescription`. | Do state the next step. Don't add a border. Don't use for a one-line save confirmation; use `toast()`. |
| **Empty** | A block that has no content yet. | `EmptyHeader`, `EmptyTitle`, `EmptyDescription`, `EmptyMedia`, `EmptyContent`. | Prefer the EmptyState composite. |
| **Dialog** | One short task that needs focus. | `Dialog`, `DialogTrigger`, `DialogContent`, `DialogHeader`, `DialogTitle`, `DialogDescription`, `DialogFooter`, `DialogClose`. | Do include a cancel action and one primary action. Don't stack dialogs; the one exception is the question before unsaved changes are discarded. |
| **Sheet** | A side panel; on phones the navigation. | `SheetTrigger`, `SheetContent` (`side`), `SheetHeader`, `SheetTitle`, `SheetDescription`. | Don't use for forms that fit a Dialog. |
| **DropdownMenu** | Several secondary actions on one object. | `DropdownMenuTrigger`, `DropdownMenuContent`, `DropdownMenuItem` (`variant="destructive"`), `DropdownMenuLabel`, `DropdownMenuSeparator`, checkbox and radio items. | Don't hide the only way to do a primary task in a menu. |
| **Tabs** | Switching views of one object. | `Tabs`, `TabsList`, `TabsTrigger`, `TabsContent`. | Don't use for navigation between pages; use links. |
| **ToggleGroup** (`ToggleGroupItem`; the single `Toggle` is its building block) | A short judgement or choice among two or three options that apply at once, such as PASS or FAIL for one aspect of a Take. | `ToggleGroup` with `value` and `onValueChange` (an array; one entry, since it is single-choice), items with `value`, `variant`: default, outline, pass, fail (the pressed item takes the hue of its outcome), `size`: sm, default, lg. Name the group with `aria-label` or `aria-labelledby`. | Do keep the words on the items; the hue only supports them. Don't use for navigation (use Tabs or links) or for a choice made once in a form (use RadioGroup). |
| **Collapsible** | One block of detail a reader opens on demand, such as the jobs of one Shot. | `Collapsible` (`defaultOpen`, `open`, `onOpenChange`), `CollapsibleTrigger` (put it inside a heading; give it a 44 px touch height on phones), `CollapsibleContent` (unmounted while closed). The trigger carries `data-panel-open`, so a chevron can rotate with `group-data-[panel-open]:rotate-90`. | Do show a one-line summary beside the trigger so the closed state still informs. Don't hide the only way to act on something inside it. |
| **Table** | Repeated data with several comparable columns. | `Table`, `TableHeader`, `TableBody`, `TableRow`, `TableHead`, `TableCell`, `TableCaption`. | Do use DataList for one-column lists. Don't use for layout. |
| **AspectRatio** | A media frame with a fixed shape, such as a reference image or video preview. | `ratio` (width divided by height); children fill it (`absolute inset-0`). | Do give media an accessible name. Don't use it to crop product images; use `object-contain`. |
| **Avatar** | A person's initials or picture. | `Avatar`, `AvatarFallback`, `AvatarImage`, `AvatarGroup`. | Use Monogram for Clients and Brands. |
| **Separator** | A visual divider inside a block. | `orientation`. | Don't use for spacing. |
| **Skeleton** | Layout placeholder while data loads. | `className` sets the size. | Don't leave one on screen without a loading state that ends. |
| **Spinner** | An unknown wait inside a control or a page. | Size by `className`. | Prefer Button `loading` inside buttons. |
| **Tooltip** | A short name for an icon-only control. | Wrap an area in `TooltipProvider`; `Tooltip`, `TooltipTrigger`, `TooltipContent`. | Don't put essential information or links in it; touch users never see it. |
| **Breadcrumb** | The trail to the current page (via the Breadcrumbs composite). | `Breadcrumb`, `BreadcrumbList`, `BreadcrumbItem`, `BreadcrumbLink` (`render` for a router link), `BreadcrumbPage`, `BreadcrumbSeparator`. | Don't render a link to the current page. |
| **Popover** | Small extra content or a mini form anchored to a control. | `Popover`, `PopoverTrigger`, `PopoverContent`, `PopoverHeader`, `PopoverTitle`, `PopoverDescription`. | Don't use for confirmations; use a Dialog. |
| **Progress** | A known fraction of a task. | `value` (0 to 100), plus an accessible name. | Never show an invented percentage; for an unknown wait inside a page use Spinner, and between pages NavigationProgress. |
| **Pagination** | Paging through a long list (default text is Indonesian: "Sebelumnya", "Berikutnya"). | `Pagination`, `PaginationContent`, `PaginationItem`, `PaginationLink` (`isActive`, `render` for a router `Link`), `PaginationPrevious`, `PaginationNext`. | Do prefer search and filters on long lists. |
| **Sonner** (Toaster) | Mounted once by AppShell; call `toast("...")` from `@/design-system/ui/sonner` for a one-line confirmation after a save. | Top centre, inside the top bar so it never covers the page, inverted colours, 4 s, one visible at a time, announced politely. | Don't use for errors; they stay inline. |
| **Sidebar** | Only inside AppShell. | Shadcn sidebar parts. | Don't build a second navigation frame. |

### Composites (`components/`)

| Component | Use it when | Props | Do / Don't |
|---|---|---|---|
| **AppShell** | Wrapping every signed-in page (once, in the layout route). | `user` (`email`, `roleLabel`, `agencyRole`, `qcReviewer` shows Antrean QC), `brand` (open Brand with `clientName` and `roleLabel`, the person's role there; `selfAssign` swaps the menu for the self-assignment control), `lastBrand` (shown outside a Brand), `qcCount` (the count on Antrean QC, hidden at 0), `approvalCount` (packages waiting for this person's decision, the count on Persetujuan, hidden at 0), `crumbs`, `children`. Includes skip link, sidebar, theme toggle, breadcrumb, toaster. | Don't render it twice. |
| **NavigationProgress** | A thin bar across the top of the window while a page navigation loads. AppShell mounts it once; pages never do. | `delay` (default 150 ms: a faster navigation never shows it). `pending` and `className` are for this page's demo only. | A `role="progressbar"` named "Memuat halaman" with `aria-busy`. With reduced motion it is a still bar. Form saves in dialogs keep their own Button `loading`; the bar is for navigations. |
| **AppShellSkeleton** | The signed-in frame as grey blocks on a cold load, until the session answers. Used as the `HydrateFallback` of the layout route, so the first paint is the shell, not a lone spinner. | `className`. | Don't use inside a page; a page that loads uses Skeleton blocks of its own. |
| **AuthShell** | Signed-out pages: sign-in, Invitation, errors outside the shell. | `title`, `description`, `children`. | Keep to one task per page. |
| **PageHeader** | The top of every page. | `title` (the page's only `h1`), `description`, `leading`, `actions`, `back` (`to`, `label`; phones only). | Do put the primary action first in `actions`. Don't add a second `h1`. |
| **Breadcrumbs** | Built on the shadcn Breadcrumb; shown by AppShell from route `handle.crumb`. | `crumbs` from `buildCrumbs(useMatches())` in `lib/crumbs.ts`. | Add a `crumb` to the route handle rather than rendering it by hand. |
| **BrandNav** | The open Brand's navigation, in groups (Produksi, Library, "Klaim & izin", Kelola). The only Brand menu; AppShell renders it under the Brand card on every Brand page. | `brandId`, `approvalCount` (the count on Persetujuan, hidden at 0). Entries come from the `groups` list in the file: adding a page to the menu is one line there. An entry marked `notForClientViewer` (Persetujuan, Publikasi) is dropped for someone who is only a Client Viewer. | Don't render a second Brand list on a page. Keep labels to the trade term or its GLOSSARY.md UI label. |
| **TypedConfirmDialog** | A confirmation for something that cannot be undone, such as a Purge: names the item, takes its exact name typed before the destructive button enables. | `open`, `onOpenChange`, `title`, `description`, `children` (what will happen), `name` (the exact text to type; empty while it loads), `confirmLabel`, `pending`, `error`, `onConfirm`. | Do state the consequence in the description and list what is affected. Don't use it for reversible actions; use a plain Dialog. |
| **ConfirmDialog** | A second look before an action that cannot be undone but destroys nothing stored, such as locking a Storyboard Version or a Character Version, or taking a Shot off a draft. Also the question before unsaved changes are discarded (`UnsavedWork` in `lib/unsaved-work.tsx`). | `open`, `onOpenChange`, `trigger` (the Button that opens it; left out when none does), `title` (a question naming the item), `description` (what changes for good), `children` (what will follow), `confirmLabel` (the action, never "OK"), `onConfirm` (runs as the dialog closes), `onOpenChangeComplete` (runs once it has closed: start an action there when it takes the trigger away, or the closing dialog and the page both move the focus). | Do show the result beside the trigger: `loading` on it, a refusal in an Alert. Don't use it to delete; use TypedConfirmDialog. |
| **Section** | A titled block of a page. | `title` (an `h2`), `action`, `children`. | Don't nest Sections. |
| **FoldedGroup** | Material that stays reachable but should not lead, such as the packages of older Video Versions; closed until a reader opens it. | `title` (an `h3` with a chevron trigger; put the count in it, "Versi sebelumnya (2)"), `children`. | Don't hide the only way to act on something in it. Use Collapsible for one block of detail with its own summary. |
| **DataList / DataListRow** | A list of rows of one kind (members, Invitations, Clients). | Row: `title`, `meta`, `leading`, `trailing`, `to` (the whole row becomes one link with a chevron), `id` (so a link can point at the row). | Don't put another link or button inside a link row. |
| **EntityGrid / EntityCard** | Objects with a picture, such as Brands. | Card: `to`, `name`, `mark`, `meta` (one quiet line under the name, such as a CostLabel). | Don't add more facts than one line; use a DataList for facts. |
| **VideoCardGrid / VideoCard** | One video deliverable with its poster, such as a Variant on the Campaign production board. | Card: `to`, `poster` (URL; a clapperboard holds the place without one), `title`, `meta`, `badge` (a StatusBadge for the stage), `facts` (label and value pairs). | Don't put a link or a button inside it; keep to about three facts. |
| **CostLabel** | A cost total as quiet secondary text: "Biaya US$1,23" ("Cost US$1.23") is the actual cost, the estimate is in the tooltip and for screen readers. Costs are information, never a gate (ADR-0013). | `totals` (`estimatedMicros`, `actualMicros`, micro-USD as the API sends them), `label` (default "Biaya", "Cost"). `money(micros)` in `lib/format.ts`, the one module that writes displayed numbers and dates, is the one cost formatter: two decimals (US$1,74), and a positive amount under a cent reads "< US$0,01"; every cost total uses it (`preciseMoney`, four decimals, is only for the per-call prices of Generation Limit). | Renders nothing for a zero total (`hasCost` tells callers, so lists stay quiet; only detail tiles show US$0,00). Don't render it for a role the API sent no cost to. For a headline figure use StatTile. |
| **Thumbnail** | A small square picture in a list row: a Character portrait, a SKU reference. | `src` (leave it out for no picture), `alt`, `fallback` (initials or an icon, shown while the picture is missing). | Don't use for a person (Avatar) or a Client or Brand (Monogram). |
| **Monogram** | Stand-in logo for a Client or Brand. | `id` picks the colour (stable across renames), `name` gives the initials, `className` sets the size. `initialsOf(name)` is exported. In a list, pass `tile={monogramTiles(items).get(id)}` so two names with the same initials never share a colour (the later one moves to the next free tile; outside a list the colour is still `id`'s own). | Don't pass a changing id. |
| **StatusBadge** | A workflow state (waiting, PASS, FAIL, info). | `tone`: info, waiting, pass, fail, neutral; children are the label. | Do always keep the text label. Don't invent new tones per page. |
| **PublicationStatusBadge** | Where a Publication Package, or a Variant through its packages, stands from draft to live. | `status`: the `publicationStatus` the API returns; `version` adds the package version. | Do use it wherever a package is shown. Don't work the status out in the page, or give it another word or tone. |
| **DetailList** | The labelled facts of one object, such as a Campaign's brief. | `items`: `label` and `value` pairs, `stacked`. Two columns from the tablet width (one when `stacked`, for a narrow tile), the label above the value; line breaks in a value are kept. | Don't use for a list of objects; use DataList. Don't use for figures; use StatTile. |
| **Stepper** | The steps of a short guided form (a dialog in two or three steps) and where the person is. | `steps` (`id`, `label`), `current` (index), `label` names the list. Done steps show a check; on a narrow screen only the current step keeps its visible name. | It only shows progress; the form owns the Back and Next buttons and moves focus to the new step's heading. Don't use for navigation between pages; use Tabs or BrandNav. |
| **ChoiceCardGroup** | One choice among two or three that each need a sentence, such as how to start a Storyboard. | `name`, `label`, `choices` (`value`, `title`, `description`), `defaultValue`, `idPrefix`. A RadioGroup underneath: arrow keys, Tab and form posting work as for radios. | Don't use for a plain short option (use RadioGroup) or for more than three choices. |
| **StatTile / StatGrid** | One figure with its label; a tint on the panel, no border, so it never reads as a card inside a card. | Grid: two columns on a phone, auto-fill from 640 px. Tile: `label`, `value`, `hint`, `unavailable`, `to` (adds a "Lihat daftar", "See the list", link for a count that opens the records it counts). A missing `value` shows "Data belum tersedia" (data not yet available), or the `unavailable` text, e.g. "Belum tersedia" for a metric. | Never show a made-up number. |
| **DurationTimeline** | The parts of a video laid end to end on a time bar, with the total set against a target. | `segments` (`id`, `label`, `seconds`) and `targetSeconds`. Says "Sesuai target", or by how many seconds it falls short ("Kurang") or runs over ("Lebih"); a mark on the bar shows the target. The text carries the meaning, the bar only supports it. | Don't use for a percentage of work done; use Progress. |
| **DurationField** | The seconds of one part of a video, edited in place, such as a Shot under its timeline. | `label`, `seconds`, `min`, `max`, `onSave(seconds)` (on Enter or when the field loses focus, only for a changed whole number in range), `saving` (keeps the focus, takes no input), `error` (a refused save), `onReload` (the value changed meanwhile: `seconds` stays what was typed, read-only, beside "Muat versi terbaru"). Out of range it says what is allowed and does not save. | Don't use inside a form with its own save button; use Field and Input. |
| **ReorderRow** | One row of an ordered list that can be reordered. Dragging is not offered: Naikkan and Turunkan buttons move the row, so a keyboard or a single pointer press does everything (WCAG 2.5.7). | `id` (so a link can point at the row, and a page can move the focus to it when another row goes away), `position`, `count`, `title`, `meta`, `trailing`, `actions`, `label` (names the row in the button labels), `onMove(-1 or 1)`, `disabled`. Leave `onMove` out and the row has no move buttons. | Don't use for a list that never changes order; use DataList. |
| **SelectableList** | A list of objects whose selected one is shown beside it, worked through with the keyboard (the QC queue). | `label`, `items` (`id`, `title`, `meta`, `trailing`), `selectedId`, `onSelect(id)`, `onOpen(id)` (Enter), `hint`. ArrowDown or j next, ArrowUp or k previous, Home and End, Enter opens; the selection follows the focus, one tab stop, visible focus ring. | Do put the detail beside it (below on a phone) and move the focus there on `onOpen`. Don't use for rows that link to pages; use DataList with `to`. |
| **AspectList** | The critical aspects of a QC gate, each judged Lulus or Gagal, with a shortcut that passes them all (Take QC, Final Video QC). | `aspects` (`key`, `label`, `hint`), `judgement` (aspect key to "PASS" or "FAIL"; a missing key is not judged yet), `onChange(judgement)`, `allPassBlocked` (why "Semua lulus" is off: the shortcut is disabled and the reason shown beside it). Each aspect is a ToggleGroup named by its label. | Do work out the outcome outside it: one FAIL fails, a PASS needs every aspect judged. Don't use for a single yes or no. |
| **GateChecklist** | The conditions a lock or other gate waits for, as a neutral progress list ("2 dari 6 selesai") with the unmet findings under each condition. | `title`, `items` (`key`, `text`, `done`, optional `details` with `key`, `text` and optional `to`, `toLabel` for an in-page link to where it is fixed), `failed`. | Do set `failed` only after a gate attempt was refused: it turns the list into a red alert. Don't show it red before anyone tried. Don't use it for a single field error. |
| **StageStrip** | Where one object stands on its journey, stage by stage, with the one "Langkah berikutnya" (next step) and at most one action. The Variant page uses it for Shot, Produksi, Take, Video and Paket posting. | `stages` (`key`, `label`, `state`: done, current, upcoming; leave it out to show the next step alone), `label` (names the list), `next` (`title`, `detail`, optional `action`, a Button link). | Do pass a Button link as `action` only when it leads somewhere else. Don't use it as navigation: the page's own tabs navigate. |
| **VideoPlayer** | A vertical (9:16) video with the browser's controls and its subtitles, or the place it will be while it is not there yet. | `src`, `poster` (the frame shown before play; a muted clapperboard holds the place when there is none), `captions` (a WebVTT URL, shown as the Indonesian caption track), `label` (names the video), `busy` (a spinner and a status), `placeholder`, `onPlay` (playback started), `autoPlay` (start when it appears after a click). Without `src` it shows the placeholder. | Keep one on a page: it loads metadata only. Don't use for a grid of thumbnails; use the poster image. |
| **PurgedMedia** | Fills the frame of a picture or player whose file is gone (Purged): a neutral "Media sudah dihapus permanen" ("Media permanently deleted") badge in the place of the media. | None. Put it inside the `AspectRatio` that held the media. | Do keep the item and its caption in place. Don't hide the item or leave a broken image. |
| **ReviewPane / ReviewActions** | One video under review with what it must match and the review form beside it (Take QC, Final Video QC). | Pane: `media` (a VideoPlayer or a still in a 9:16 AspectRatio; as large as the window allows and kept in view while the review scrolls), `references` (`name`, `meta`, `media`: image or video, `src`; without `src` the tile says that the file is not available), `facts` (above the references), children (the form, right below them). It stacks when the pane is narrower than 576 px. Actions: `verdict`, `error`, children (the save button); last in the form, it stays at the bottom of the window. | Do pass the pinned versions and name the version in `meta`. The app shell keeps a focused field above ReviewActions. Don't use it for a gallery: use MediaGrid. |
| **MediaTile / MediaGrid** | One video as a 9:16 tile in a grid, such as a Take: poster with a play button, name, quiet line, status badges and actions. | Tile: `label` (names the play button "Putar <label>"), `poster` (a muted clapperboard holds the place when there is none), `onPlay`, `player` (a VideoPlayer that replaces the poster while it plays in place), `playable` (false hides the play button for a file that is gone), `selected` (outlines the tile), `ratio` (3:4 for a portrait still, with `playable={false}`), `meta`, `badges`, `actions`. Grid: one column on a phone, several from 640 px. | Do let the tile hold state words as badges, never colour alone. Don't put a card inside it; don't load a player per tile, show posters and open one on play. |
| **EmptyState** | A page or list with nothing yet. | `title`, `description` (say what will appear), `action`. | Don't add a border; it sits on a panel. |
| **NotificationBell** | The in-app inbox in the top bar: the unread count on a bell, opening the newest notifications. | `items` (`title` with a verb, `detail`, `createdAt`, `to`, `read`), `unread`, `onSelect` (called when one is opened, to mark it read). | One bell per page, in the AppShell. No email or push exists; do not promise one. |
| **ThemeToggle** | Switching the theme. | `variant`: sidebar (default, inside the sidebar), button. | The label names the target theme ("Mode terang" or "Mode gelap"). |
| **StudioMark** | The product mark. | `className`. Takes the text colour. | Don't recolour it per page. |

### Where each component comes from

- **From shadcn/ui** (added with `npx shadcn@4.24.1 add <name>`, base-nova on Base UI, then restyled to the tokens and reviewed): everything in `ui/` (Alert, AspectRatio, Avatar, Badge, Breadcrumb, Button, Card, Checkbox, Dialog, DropdownMenu, Empty, Field, Input, Label, Pagination, Popover, Progress, RadioGroup, Select, Separator, Sheet, Sidebar, Skeleton, Sonner, Spinner, Switch, Table, Tabs, Textarea, ToggleGroup and its Toggle, Tooltip). Local changes: no `dark:` overrides, token colours, shadows `shadow-overlay`, Button gains `loading`, Breadcrumb's current page is plain text, Sonner reads our theme store instead of `next-themes`.
- **Composites** (hand-written in `components/`, built only from the primitives above): AppShell (on the shadcn Sidebar), AppShellSkeleton, NavigationProgress, AuthShell, PageHeader, Breadcrumbs (on Breadcrumb), BrandNav (on Sidebar), Section, FoldedGroup (on Collapsible), DetailList, Stepper, ChoiceCardGroup, DataList, EntityCard, ConfirmDialog, TypedConfirmDialog, CostLabel, Monogram, StatusBadge (on Badge), PublicationStatusBadge (on StatusBadge), StatTile, Thumbnail (on Avatar), DurationTimeline, DurationField (on Field and Input), VideoPlayer (on AspectRatio), ReorderRow, SelectableList, AspectList (on ToggleGroup), EmptyState (on Empty), NotificationBell (on Popover), ThemeToggle, StudioMark. None of these exists in shadcn; they carry Studio vocabulary such as the workflow tones.
- **Not added yet:** Command and Chart (Recharts). Nothing searches or plots data before M4; add them with the CLI when a ticket needs them, restyle, then list them here.

### Logic that has tests

`lib/theme.ts` (resolve and switch the theme), `routes/qc-form.ts` (Take QC outcome), `lib/crumbs.ts` (breadcrumb trail from route matches), `components/monogram.tsx` (`initialsOf`). Run `cd web && npx vitest run`.

## How to assess results

- Test data: one Product with SKUs of different colours and separate Product Reference Packs, five Shots, two Variants, one failed Take, a long Brand name, zero assets, an exhausted budget, revoked rights, a purged file and a job with an uncertain outcome. Compare screenshots at 360, 390, 768, 1024 and 1440 px, in both themes.
- Run one complete task with the keyboard, then with touch. Check the player in Safari on the target devices: seek, subtitles, rotation, the on-screen keyboard, poster load time. Test switching Brands while the media panel is open.
- Playwright with axe covers every page in both themes at 1440 and 390 px (`web/e2e/studio-theme.spec.ts`, including `/design-system`); automated checks are one piece of evidence next to the screenshots.
- Include before and after screenshots and prioritised findings. Fix wrong versions, paid actions without context, keyboard failures and data exposure before polishing decoration.
- Accessibility reference: [WCAG 2.2 quick reference](https://www.w3.org/WAI/WCAG22/quickref/).
