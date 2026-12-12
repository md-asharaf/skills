---
title: Design Token Exclusivity
impact: CRITICAL
sections: "§4, §4.1"
enforced_by: stylelint (declaration-strict-value, color-no-hex) + Tailwind no-arbitrary-value + review
---

## Design Token Exclusivity (§4)

- Use semantic CSS/theme tokens (`globals.css` / theme config) exclusively.
- **Forbidden:** raw hex (`#1a2b3c`), hardcoded RGB/HSL, arbitrary Tailwind bracket values (`p-[13px]`, `w-[327px]`), or ad-hoc opacity hacks (`bg-white/40`) when semantic tokens exist.
- Add missing roles as light + dark variables in the central token file first.

**Incorrect:**
```tsx
<div className="bg-[#1a2b3c] p-[13px] text-white/80">Summary</div>
```

**Correct:**
```tsx
<Card tone="surface" padding="md">Summary</Card>
```
