# AGENTS.md

Project instructions for Codex in this repository.

## Project Facts

- This repo is YourPlace, a distributed social media platform.
- Main layers:
  - `src/core/`: business logic, database, blockchain, networking, security
  - `src/routes/`: HTTP handlers and API endpoints
  - `src/templates/`: server-rendered Go templates
  - `src/typescript/` and `src/scss/`: frontend behavior and styling
- Main architectural patterns:
  - wallet-based authentication
  - multi-chain support, with Base primary and Algorand and Ethereum also supported
  - embedded IPFS for decentralized content storage
  - SQLite and MySQL support through shared database abstractions
- Important locations:
  - `src/core/db/`
  - `src/templates/components/`
  - `src/typescript/components/`
  - `src/typescript/util/`
  - `src/scss/components/modalDialog.scss`
  - `docs/notes/StyleGuide.md`

## Common Commands

- Clean build: `make clean install build`
- Debug build: `make clean install dbg_build dbg_run`
- Tests: `make test`
- Helper-only build: `make helper_build`
- Install frontend dependencies: `npm install`
- Frontend production bundle: `npx webpack --config src/typescript/webpack.prod.js`
- Frontend development bundle: `npx webpack --config src/typescript/webpack.dev.js`
- Runtime flags:
  - `-d` debug mode
  - `-g` gateway mode
  - `-du` disable UI auto-open
  - `-di` disable indexer
  - `-c=<64-char-hex>` crypto seed
- Environment variable:
  - `YOURPLACE_MYSQL_DSN`

## Must

- Read the relevant code before editing it. Do not change code you have not read.
- Keep changes minimal, readable, and consistent with the existing architecture.
- Match the style of nearby files in the same directory, including naming, ordering, spacing, compactness, newline density, and general structure.
- Prefer existing helpers in `src/core/`, `src/typescript/components/`, and `src/typescript/util/` before introducing new abstractions.
- Treat all user input, external input, RPC data, and on-chain data as untrusted until validated.
- When making code changes, keep structurally related types of code together, within a given file. For example, keep all the functions together in the file. And keep all the declarations at the top of their parent function / class / file. Sort / group those blocks of code by type and alphabetically where appropriate. For example, the public functions should be together and alphabetized, above the private functions which are alphabatized themselves.
- Use existing security functions when handling user input, external systems, database access, or blockchain data.
- Use parameterized SQL only.
- Preserve the original case of on-chain data such as wallet addresses and ENS or NFD-style names. Keep comparisons and lookups case-sensitive where appropriate.
- Keep blockchain-specific logic inside the appropriate abstraction or chain-specific files such as `wallet.go`, `wallet.ts`, `base.*`, `ethereum.*`, and related chain modules.
- Keep each blockchain indexer isolated to its own chain, except for clearly chain-agnostic shared helpers that already exist.
- When changing database schema, update all supported database implementations in `src/core/db/` and keep `schema.go` and engine-specific code aligned.
- When changing frontend styles, prefer scoped changes over global ones.
- In TypeScript files, keep the `DOM = {}` structure near the top of the execution flow, before functions.
- Keep declarations organized near the top of files: imports, then types and variables, then functions, unless a narrower local declaration is clearly better.
- Keep indentation aligned with surrounding code.
- For snapshot-related work, prefer modifying the snapshot service rather than reshaping core server flow around it.
- For long-form modal content, use `<div class='modalBodyLeft'>...</div>` instead of changing the global modal alignment.
- Treat `704px` as the mobile versus desktop breakpoint. Treat `360px` to `704px` as mobile and anything above `704px` as desktop. Don't worry about optimizing for resolutions below `360px` as very few devices will be in that range.
- Perform source-to-sink analysis when doing vulnerability work. Verify exploitability through actual data flow.
- Keep camelCase for Go and TypeScript identifiers. Use snake_case only where the repo already does so for SQL tables and columns.
- Security files must not contain non-security-related code.

## Must Not

- Do not broaden scope beyond the requested task.
- Do not delete or refactor unrelated code unless the task explicitly requires it.
- Do not introduce unsafe XSS sinks without appropriate built-in protection.
- Do not introduce unsafe SQL queries without parameterization.
- Do not introduce unsafe shell commands or file system access without proper validation and sanitization.
- Do not scatter blockchain-specific strings or branching logic across unrelated files.
- Do not co-mingle blockchain logic across chains in `*_indexer.go` files.
- Do not use hyphens in multi-word Make targets. Use underscores instead.
- Do not add inline styles unless there is no reasonable alternative.
- Do not use `!important` unless there is no reasonable alternative.
- Do not make global styling changes when a local change will solve the problem.
- Do not recolor unrelated global UI controls when adjusting a user's profile colors.
- Do not flip the default centered modal alignment globally.
- Do not add comments unless they are clearly necessary or explicitly requested.
- Do not use any hardcoded IPFS gateway or blockchain URLS in the codebase. Use existing helpers to generate URLs based on configuration and context. Do not hardcode any 3rd party URLs in the codebase and do not remove any existing ones.
- Do not create or edit files when creating an implementation plan.

## UI Design

- Preserve the existing color themes. Use solid fills and crisp focus outlines. Avoid glows and gradients.
- Use the existing icon library for new icons. Keep existing emojis.
- Show status dots only for real, measured states.
- Skip eyebrow labels above headings.
- Keep scrollbars visible when needed, usable and consistent with the theme. Fix unintended overflow.
- Use the shortest clear action label for each button. Never label a button `Submit`.
- Use a small, shared set of font sizes.
- Avoid unusual characters and decorative symbols in copy.
- Use real numbers. Show a loading or unavailable state until data arrives.
- Reuse existing components.
- Avoid colored left borders.
- Remove redundant text.
- Never stack modals. Keep follow-up steps, confirmations and errors in the open dialog.
- Write plain copy.
- Reserve badges for exceptions.
- Reserve space for loading content and controls to prevent layout shifts, especially on mobile.
- Make the full row clickable when it has a primary action. Preserve keyboard access and independent controls.

## Prefer

- Prefer project-native implementations over new third-party libraries unless the dependency is already established in the repo.
- Prefer business-specific helpers to live near their usage. Prefer shared utility files only for genuinely reusable logic.
- Prefer `LogDebug*` for Go logging.
- Prefer `LogError*` only for real code errors that need investigation.
- Prefer not to use `Printf`-style logging.
- Prefer not to use `LogInfo*` unless specifically requested.
- Prefer alphabetical ordering inside obvious list-like blocks when that improves consistency.
- Prefer CSS classes in SCSS over inline HTML styling.
- Prefer modifying modal content for a single use case instead of modifying the shared modal component globally.
- Prefer keeping profile color changes limited to profile-specific UI such as the profile page, profile cards, post cards, and obvious profile-local controls.
- Prefer the future-safe migration pattern for large tables: add column without default, backfill in batches, then add the default.
- Prefer using `ENS` as the generic internal code term for on-chain naming systems when the existing codebase already does that, even if a specific chain uses another public-facing name such as `NFD`.

## If Unsure

- Ask for clarification before proceeding.
- Follow explicit user instructions over preferences.
- Follow `Must` and `Must Not` rules unless the user explicitly asks to override them.
- If a requested change appears to conflict with the blockchain isolation, security, or migration rules above, pause and ask before proceeding.

## Considerations

- Be careful when using XSS sinks such as `innerHTML`, `document.write`, `outerHTML`, and others. Always verify that any data flowing into these sinks is properly sanitized or escaped by built-in functions. When in doubt, perform source-to-sink analysis to confirm that untrusted data cannot reach these sinks without appropriate handling.
- The webpack build can take a while. You need to be patient while waiting for it to finish, and you should avoid making unnecessary changes that trigger rebuilds. If you are making multiple frontend changes, consider bundling them together to minimize the number of builds.
- When implementing code changes and features, don't create tests unless I specifically ask for them. Focus on implementing the requested functionality first, and we can discuss testing separately if needed. If you do create tests, make sure they are relevant to the specific change and follow the existing testing patterns in the codebase.

