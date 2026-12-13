# platform-video design guide

Initial recommendations for M2. The names Ruang Potong and Brand Rona in the examples are demonstration data only. Use the GLOSSARY.md terms and the approved ADR rules in the repo. A visual example is in [Studio](examples/Studio.html).

## What must be clear in five seconds

The Editor knows the Brand, the Variant, the active Shot, the saved Take, and which actions incur cost. The Brand Approver knows which version will go live, on which account, and what changed. The Publisher knows if a publication is held and who must act.

## Three layouts

1. **Production Studio**. A compact header for Brand, Campaign and Variant. On desktop, 220–280 px on the left for the ordered Shot list, a flexible center for the 9:16 preview on a neutral charcoal background, and 320–380 px on the right for the script, candidates and QC. Use a duration strip for navigation. Distinguish the Take being viewed from the saved Selected Take. Do not show QC scores. At medium widths, move the Shot list to the top. On phones, place the preview above the controls and keep context when switching Shots.
2. **Approval**. Mobile first. Show the video with the caption, Brand identity, package version, target account, cover, disclosure, changes since the previous version and timestamped comments. The “Minta revisi” (Request revision) and “Setujui paket” (Approve package) buttons must not cover the video or subtitles. If the version changes while the page is open, stop the submit and show the latest version for review. The Client does not receive vendor prices, internal prompts or private production notes.
3. **Operations**. A Campaign list with search and filters for Brand, status, deadline and owner. Use compact tables for repeated data, galleries only for visual assets, and detail pages for investigation. M4 adds dashboards based on work queues and verifiable metrics. Show “Data belum tersedia” (Data not yet available) for values that have not arrived yet.

## Visual foundation

- [shadcn/ui Sidebar](https://ui.shadcn.com/blocks/sidebar) as the frame. Take one navigation pattern, adapt the navigation to React Router in web/, and remove example data and menus that do not exist yet. Add dialogs, sheets, tooltips and buttons as needed. [Linear](https://linear.app/) as the reference for work-list readability and [Frame.io](https://frame.io/) for time-based comments. Build our own visual identity.
- [Inter Variable](https://github.com/rsms/inter), local WOFF2 with a license, system-ui fallback. Use 400 for body text, 500 for controls and 600 for headings. Page title 26/34 px, section 18/26, body 14/22 on desktop or 16/24 on mobile, metadata 13/18. Use rem so sizes follow the user's size preference. Cost figures and timecodes use tabular-nums. Ad fonts are set through a separate Brand Kit.
- 4 px spacing grid. Spacing between controls 8–12, between groups 20–24. Radius 6–8 for controls and 10 for main containers. Prioritize alignment, spacing and dividers. Use shadows for overlays that truly float.
- Canvas #F6F7F9, surface #FFFFFF, text #1D2433, secondary text #566173, action #4144AA, media stage #20222A. Line #DCE0E7 only for decorative dividers. Use borders with sufficient contrast where they matter for recognizing controls. Product colors and original footage stay as they are. Provide a full dark theme after the need has been assessed.
- Target WCAG 2.2 AA. Normal text 4.5:1, large text 3:1, contrast of important control indicators 3:1. Keyboard focus is visible, icon buttons have names, tab order is logical, status labels are text, dialogs return focus. Internal target for primary touch areas is 44 px. Provide subtitles and keyboard alternatives for drag, support reduced motion and 200% zoom.

Example CSS token mapping. Merge it with the tokens that already exist in the shadcn/ui theme. Also adjust the tokens for dark mode if that mode is enabled.

```css
:root {
  --background: #f6f7f9;
  --foreground: #1d2433;
  --card: #fff;
  --primary: #4144aa;
  --primary-foreground: #fff;
  --muted-foreground: #566173;
  --ring: #4144aa;
  --studio-stage: #20222a;
}
@theme inline {
  --color-studio-stage: var(--studio-stage);
  --font-sans: "Inter Variable", Inter, system-ui, sans-serif;
}
```

## Language and behavior

Use Bahasa Indonesia, the original domain terms, and verbs that state the consequence of the action. Examples for three different states:

- “Pilih Take 02” (Select Take 02) changes the selection in the draft. Additional cost Rp0.
- “Buat Take baru · estimasi Rp15.000” (Create new Take · estimate Rp15.000) sends a paid job after validation. Show the number of attempts and the remaining cap. If both are exceeded, explain both approvals that are still missing.
- “Menunggu konfirmasi Provider. Biaya masih dicadangkan.” (Waiting for Provider confirmation. Cost is still reserved.) Hide the resend option until the status is known. Show the time of the last update. Do not show artificial progress percentages.

Avoid marketing heroes on work pages, decorative statistics, gradients across entire panels, cards inside cards, badges for every attribute, buttons without an action and repeated decorative icons. A component is worth using if it helps the user choose, check, compare or take action.

## How to assess results

- Use test data with one Product with SKUs of different colors and separate Product Reference Packs, five Shots, two Variants, one failed Take, a long Brand name, zero assets, an exhausted budget, revoked rights, a purged file and a job with an uncertain outcome. Compare screenshots at 360, 390, 768, 1024 and 1440 px against the relevant screen sizes.
- Run one complete task with the keyboard, then with touch. Check the player in Safari on the target devices, seek support, subtitles, rotation, the on-screen keyboard and poster load time. Test switching Brands while the media panel is open.
- Include before/after screenshots and prioritized findings. Fix wrong versions, paid actions without context, keyboard navigation failures and data exposure before polishing decorative details.
- The accessibility reference is at [W3C](https://www.w3.org/WAI/WCAG22/quickref/). Automated checks are only one piece of evidence.
