## Design Token Exclusivity (§4)

- Use semantic CSS/theme tokens (`globals.css` / theme config) exclusively.
- **Forbidden:** raw hex (`#1a2b3c`), hardcoded RGB/HSL, arbitrary Tailwind bracket values (`p-[13px]`, `w-[327px]`), or ad-hoc opacity hacks (`bg-white/40`) when semantic tokens exist.
- Add missing roles as light + dark variables in the central token file first.
