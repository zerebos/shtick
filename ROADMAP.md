# shtick roadmap

shtick helps you decide which shortcuts to practice, which to create, and which to retire. The order below is a proposal. Keep decisions grounded in daily shell use and keep the data local.

## Phase 1 · Trust the counts

The foundation for the next features is [versioned local storage](DESIGN.md#storage). These are the behaviors to preserve as the tool grows.

- A live event survives a concurrent `import --force`. Replacing Bash history leaves the zsh and PowerShell snapshots alone. A successful import with zero matches still counts as an import.
- A zsh alias and a Bash alias named `gs` have independent counts. A missed function stays a function even if an alias later takes its name.
- Each shell and history path has its own tracking start. Reports exclude ambiguous legacy records and leave the original log available as a backup.
- Hooks append without reading the usage log. Measure both matching and process startup with the [hook benchmarks](DESIGN.md#hook-benchmarks).

## v0.2 · Understand usage

- [x] Show [adoption rates](README.md#reading-the-reports) beside use and miss counts. Show a dash when the long form cannot be measured.
- [x] Filter `report`, `top`, `missed`, and `unused` with `--since`. Show the dated sample size and the number of undated events excluded.
- [x] Compare adoption and counts across adjacent periods with [`shtick trends`](README.md#comparing-periods). Show both sample sizes and changes in percentage points.
- [x] Estimate [keystrokes saved](README.md#keystroke-estimates) and extra typing from missed simple aliases.
- [x] Offer [JSON output](DESIGN.md#json-output) with raw counts, the selected window, and explicit missing rates for all five usage commands.

**Ready for local testing.** All five v0.2 features are implemented on this branch. Run the [v0.2 hand tests](docs/testing-v0.2.md), then check whether the trend ranking, estimates and reminder frequency feel useful during daily work. Use that feedback to decide what to prioritize in v0.3.

## Next experiment · Which shortcut should I practice?

Try a small `shtick learn --since 7d` report before adding more reminders. Show up to three nudgeable shortcuts with enough observations to be useful. Include uses, misses, and adoption, calculated as uses divided by uses plus misses. A miss counts whenever the user types a matching long form, even if reminders are muted.

| Example | Uses | Misses | Adoption |
| --- | ---: | ---: | ---: |
| `gst` | 980 | 20 | 98% |
| `gco` | 0 | 18 | 0% |

Recommend practicing `gco` first. Ranking by raw misses alone would put the nearly mastered `gst` first. After a week, check whether the recommendation changed which shortcut you remembered. If reminders became repetitive, prioritize mute and cooldown controls. If the list mostly contains obsolete shortcuts, prioritize `doctor`.

## Later milestones

| Milestone | Features | What to check |
| --- | --- | --- |
| v0.3 · Learn and maintain | `learn`, reverse lookup with `find`, per-shortcut mute and cooldowns, `doctor` for duplicates, shadowing, and stale definitions | A short weekly review helps users choose what to learn, keep, or remove. |
| v0.4 · Improve suggestions | Longer recurring prefixes, dismissal, interactive review and export, then narrowly supported positional arguments | Suggestions match real commands accurately. Shell files change only with explicit approval. |
| v0.5 · Reach more users | Prebuilt binaries, Homebrew, shell completions, Fish support, and an optional terminal dashboard | A new user can install shtick and get a useful report in one session. |

## Questions to revisit

- How often does reusing a shortcut name make older counts misleading? Keep counting by shell, definition kind, and name until a real use case calls for tracking definition changes.
- Can a history rewrite be detected reliably without retaining command text or scanning history on shell startup?
- At what log size does reporting slow down enough to justify compaction? Measure before adding a database or background service.

Keep the CLI dependency-free and preserve the privacy of command arguments. Directory tracking and additional runtime services need a demonstrated use case.
