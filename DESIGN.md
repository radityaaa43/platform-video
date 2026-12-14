---
name: Studio
description: A dark-first production studio for AI video work, with a full light theme, neutral graphite surfaces and one cyan accent.
colors:
  dark-chrome: "#0F0F0F"
  dark-panel: "#151515"
  dark-surface: "#1C1C1C"
  dark-surface-raised: "#262626"
  dark-line: "#2B2B2B"
  dark-line-strong: "#3D3D3D"
  dark-control-border: "#6B6B6B"
  dark-text: "#EDEDED"
  dark-text-muted: "#A3A3A3"
  dark-accent: "#5CD3E6"
  dark-accent-ink: "#03191D"
  dark-warning: "#F2B84B"
  dark-success: "#4CC38A"
  dark-danger: "#F27A7C"
  light-chrome: "#E7E7E5"
  light-panel: "#F5F5F4"
  light-surface: "#FFFFFF"
  light-surface-raised: "#EFEFED"
  light-line: "#E0E0DD"
  light-line-strong: "#C9C9C5"
  light-control-border: "#85857F"
  light-text: "#141414"
  light-text-muted: "#5B5B57"
  light-accent: "#0A6E7F"
  light-accent-ink: "#FFFFFF"
  light-warning: "#865000"
  light-success: "#126B42"
  light-danger: "#B3261E"
typography:
  title:
    fontFamily: "Plus Jakarta Sans Variable, system-ui, sans-serif"
    fontSize: "1.75rem"
    fontWeight: 700
    lineHeight: 1.25
    letterSpacing: "-0.03em"
  section:
    fontFamily: "Plus Jakarta Sans Variable, system-ui, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 650
    lineHeight: 1.25
    letterSpacing: "-0.02em"
  body:
    fontFamily: "Plus Jakarta Sans Variable, system-ui, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.5
  meta:
    fontFamily: "Plus Jakarta Sans Variable, system-ui, sans-serif"
    fontSize: "0.8125rem"
    fontWeight: 400
    lineHeight: "1.25rem"
  label:
    fontFamily: "Plus Jakarta Sans Variable, system-ui, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 500
    lineHeight: 1.33
rounded:
  sm: "6px"
  md: "8px"
  lg: "10px"
  xl: "12px"
  overlay: "14px"
  pill: "9999px"
spacing:
  xs: "4px"
  sm: "8px"
  md: "12px"
  lg: "16px"
  xl: "24px"
  page: "32px"
components:
  button-primary:
    backgroundColor: "{colors.dark-accent}"
    textColor: "{colors.dark-accent-ink}"
    rounded: "{rounded.md}"
    height: "36px"
    padding: "0 14px"
  button-outline:
    backgroundColor: "{colors.dark-surface}"
    textColor: "{colors.dark-text}"
    rounded: "{rounded.md}"
    height: "36px"
    padding: "0 14px"
  input:
    backgroundColor: "{colors.dark-surface}"
    textColor: "{colors.dark-text}"
    rounded: "{rounded.md}"
    height: "40px"
    padding: "0 12px"
  card:
    backgroundColor: "{colors.dark-surface}"
    textColor: "{colors.dark-text}"
    rounded: "{rounded.xl}"
  nav-item:
    textColor: "{colors.dark-text-muted}"
    rounded: "{rounded.md}"
    height: "34px"
    padding: "0 10px"
  nav-item-active:
    backgroundColor: "{colors.dark-surface-raised}"
    textColor: "{colors.dark-text}"
---

# Design System: Studio

The Studio web app for the Agency production team. The names in examples are fictitious. Domain terms follow GLOSSARY.md and the accepted ADRs.

**The full system lives in [`web/src/design-system/`](web/src/design-system/README.md):** colour tokens with measured contrast, type, layout and the three page layouts, elevation, shapes, motion, do's and don'ts, and the component inventory. The code that implements it sits in the same folder (`tokens.css`, `ui/`, `components/`, and the living page at `/design-system`). A mismatch between the README and the code is a bug in one of them.

## Overview

**Creative North Star: "The Grading Suite"**

A colourist's room is dim, neutral and quiet so that the footage is the only colour that matters. Studio borrows that: the chrome recedes to graphite, one cyan accent borrowed from video scopes marks what is current and what can be pressed, and every other hue means a workflow state, never decoration. The video is the work; the interface is the room around it.

The primary user is the Agency production team in long desktop sessions, so the density is calm rather than airy. Client-side reviewers use the same system on a phone, so every layout collapses to one column without losing context (the one exception is StatGrid, which keeps two short columns so a few figures stay compact).

The theme follows the system preference and defaults to dark when the system says nothing. A toggle in the sidebar ("Mode terang" / "Mode gelap") saves an explicit choice per browser. Dark is the studio theme; light is a complete theme of its own, not an inversion.

**Key Characteristics**

- Neutral graphite surfaces, no tint, so footage and Brand colours read true.
- One accent (cyan). Status hues (warning, success, danger) appear only for QC, Approval and errors.
- Surfaces are one level deep: the working panel, and a card on it only for objects such as a Brand. Never a card inside a card.
- Text over every surface is 4.5:1 or better in both themes.
- Plus Jakarta Sans only; numbers are tabular.

## Accepted findings

**Font: Plus Jakarta Sans Variable.** Chosen deliberately by the product owner in the v3 prototype review. Automated checks flag it as an overused font; that finding is **accepted and intentional**. Licence and delivery are described in the README.

**`nested-cards` on `/design-system`.** The living reference page shows the Card primitive on a sample theme panel inside the working panel, because it has to display that component. Automated checks flag the nesting; that finding is **accepted for `/design-system` only**. Product pages never nest cards.
