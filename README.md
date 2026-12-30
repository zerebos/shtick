# shtick

Know your shell shortcuts. shtick tracks which zsh, bash, and PowerShell aliases **and functions** you actually use, nudges you when you type the long form of one, and tells you which ones you never touch.

```
$ git checkout -b feature
shtick: gco = git checkout
```

```
$ shtick report --since 7d
Last 7d | 519 dated events | 8 undated events excluded
Simple aliases (estimated) | 2800 keys saved | 84 more possible
Most used
NAME  KIND      USES  MISSED  ADOPTION  LAST USED  EST SAVED
gst   alias     400   12      97%       2m ago     2800
mkcd  function  37    0       -         3d ago     -
gco   function  12    58      17%       3h ago     -

Unused in this period
NAME  KIND   DEFINITION
gsta  alias  git stash apply

Typed the long way
NAME  KIND      MISSED  USES  ADOPTION  EST EXTRA  YOU TYPED
gco   function  58      12    17%       -          { git checkout "$@" }
gst   alias     12      400   97%       84         git status
```

Here, `gst` replaces `git status` and saves seven characters per use. The `gco` function has 58 misses worth practicing. Only simple aliases contribute to the keystroke estimate.

## Why

Tools like zsh-you-should-use and alias-tips remind you about aliases. None of them know about the functions in your `.zshrc` or `.bashrc`, and none tell you which shortcuts are dead weight. shtick does both.

## Install

```sh
go install github.com/zerebos/shtick@latest
```

Then add to `~/.zshrc`, after your aliases and functions are defined:

```zsh
eval "$(shtick init zsh)"
```

Or, with a plugin manager, point it at `shell/shtick.plugin.zsh` in this repo.

For bash 4.4 or newer, add to the end of `~/.bashrc`, after your aliases, functions, and prompt setup:

```bash
eval "$(shtick init bash)"
```

macOS ships bash 3.2, which is too old; `brew install bash` gets a current one.

### PowerShell (experimental)

Add to your `$PROFILE`, after your aliases and functions are defined:

```powershell
Invoke-Expression (& shtick init pwsh | Out-String)
```

Works in pwsh 7 and Windows PowerShell 5.1, and needs PSReadLine (on by default in both). PowerShell aliases can't take arguments, so the shortcuts worth nudging are functions like `function gst { git status @args }`. Built-in aliases such as `gci` and functions from modules are skipped.

Open a new shell. To count what you did before installing:

```sh
shtick import
```

### Upgrading from `usage.tsv`

New versions keep live usage and history imports under `$SHTICK_DATA_DIR/v2/`. The original `usage.tsv` stays in place as a backup. Reports start fresh because the old records lack enough information to assign each event to a shell and shortcut kind.

Open a new terminal after upgrading and run `shtick import` once in each shell. This rebuilds counts from the history still available, using your current definitions. `shtick import --force` replaces only the selected shell's history snapshot. Live counts and other shells' imports stay intact.

## Commands

| command | does |
| --- | --- |
| `shtick report [-n N] [--since WHEN]` | most used, unused, and typed the long way |
| `shtick top [-n N] [--since WHEN]` | most used shortcuts and their adoption rates |
| `shtick unused [--since WHEN]` | shortcuts with no recorded uses in the period |
| `shtick missed [-n N] [--since WHEN]` | times you typed the long form and adoption rates |
| `shtick trends [-n N] [--since WHEN]` | compare adoption and counts with the previous period, default 7d |
| `shtick suggest [--min N]` | commands you type often that have no shortcut, with a proposed name |
| `shtick import [--force]` | one-time backfill from `$HISTFILE` (zsh or bash format) |
| `shtick defs [--skipped]` | what shtick tracks, whether it can nudge, and what it skips |
| `shtick init zsh\|bash\|pwsh` | print the shell plugin |

Run these from your shell with the plugin loaded so they see the current shell's aliases and functions. Reports count each shell separately. Redefining a shortcut with the same name and kind keeps its previous counts.

### Reading the reports

**Adoption** is `uses / (uses + misses)`. Each miss is a matching long form, even with reminders muted. The two counts show the sample behind each percentage. A dash means shtick cannot reliably detect misses for the current definition, as with global aliases or functions that use positional parameters. Check `shtick defs` for nudge eligibility.

```sh
shtick missed --since 7d -n 5
shtick top --since 24h
shtick unused --since 2026-03-01
```

Use `--since` with an interval such as `90m`, `24h`, `7d`, or `2w`, or a local date in `YYYY-MM-DD` format. A day is 24 hours. A date starts at local midnight. Both include the start and run through the current second.

Without a filter, `report`, `top`, `missed`, and `unused` include all available history. With a filter, the first line counts uses and misses for current definitions before applying `-n` and shows how many undated events were excluded. Plain shell histories and PSReadLine have no timestamps. An unused shortcut in a filtered report has no recorded uses during that period, even if you used it earlier.

### Keystroke estimates

`top` shows **EST SAVED**, the characters you avoided typing by using an alias. `missed` shows **EST EXTRA**, the extra characters in matching long forms. For `gst='git status'`, three uses save an estimated 21 characters and one miss costs seven. Arguments after the shortcut stay the same either way.

`report` totals simple aliases across the selected period before applying `-n`. A dash means shtick cannot estimate the saving reliably. Functions, global aliases, chained shortcuts and shell expressions are excluded. Check the [eligibility rules](DESIGN.md#keystroke-estimates) for details.

The estimate assumes literal typing with today's definitions. Completions, history recall, pasted text and keyboard layout can all affect the actual number of keys pressed. shtick never records physical keypresses.

### Comparing periods

```text
$ shtick trends --since 7d
Last 7d | 2 previous events | 5 current events | 1 undated excluded
NAME  KIND   PREV USE/MISS  PREV %  NOW USE/MISS  NOW %  CHANGE
gst   alias  1/1            50%     3/1           75%    +25.0 pp
gco   alias  0/0            -       0/1           0%     -
```

`gst` went from one use and one miss to three uses and one miss, up 25 percentage points. The samples are small, so check again after more use. `gco` has no earlier observations, so its change is unknown.

`trends` compares the selected period with the immediately preceding period of equal length. It defaults to seven days and ranks shortcuts by total uses plus misses across both periods. It shows up to 20 rows. Use `-n 0` to see every shortcut with activity in either period. The [local test guide](docs/testing-v0.2.md) reproduces the example without waiting two weeks.

### JSON output

Add `--json` to `report`, `top`, `unused`, `missed`, or `trends` for a single JSON document. For example, these commands use jq to extract declining adoption rates.

```sh
shtick trends --since 7d -n 0 --json |
  jq '.trends[] | select(.change_pp != null and .change_pp < 0) | {name, change_pp}'
```

Adoption is a fraction from 0 to 1. A missing rate or change is `null`. The `estimated_keys` field contains `saved` and `extra` counts or is `null` when unavailable. Reports include shortcut names and counts and omit command arguments, definition bodies, and source paths. See the [JSON fields](DESIGN.md#json-output) for scripting details.

## What gets nudged

- **Aliases:** typing an alias's value, with or without extra arguments. The most specific alias wins, so `git status -s` suggests `gss` over `gst`.
- **Functions:** when the body is a plain command or sequence of commands, optionally ending in `"$@"`. `gco() { git checkout "$@" }` matches `git checkout -b x`. Functions with `$1`, local variables, or control flow are tracked for usage but not nudged; `shtick defs` shows which.

In PowerShell, a function body counts as a shortcut when it's a plain command or sequence of commands, optionally ending in `@args` or `$args`. Bodies with `param()`, `$args[0]`, `$_`, or control flow are tracked but not nudged. Command names match regardless of case.

For shortcuts with multiple commands, the operators between them must match. A function that runs `git fetch && git pull` won't be suggested for `git fetch | git pull`. A newline between commands counts like `;`.

## Which functions count

zsh and bash carry hundreds of framework and completion functions, so shtick skips names starting with `_`, hook functions, prompt themes, unloaded autoloads, and anything defined under oh-my-zsh, zinit, antidote, zim, zplug, prezto, system `site-functions`, bash-completion, oh-my-bash, bash-it, or `/etc/profile.d`. `shtick defs --skipped` lists them with the reason.

## bash notes

bash has no hook that sees the line you typed before aliases expand, so the bash plugin reads each command back from history. That means:

- For history without timestamps, the plugin saves the initial byte count of `$HISTFILE` on first load. Both `import` and `import --force` use that boundary. If you upgrade after tracking started, older live commands may already be in that file. To avoid overlap, you can import a pre-tracking backup with `shtick import --histfile PATH`.
- Commands that never reach history aren't tracked: lines starting with a space under `HISTCONTROL=ignorespace` or `ignoreboth`, lines matching `HISTIGNORE`, and everything while `set +o history` is on.
- Under `ignoreboth` (Ubuntu's default `.bashrc`), typing the same command twice in a row counts once, because bash drops the repeat the same way it drops a space-prefixed line. With `ignoredups` or `erasedups` alone, repeats count.
- If [bash-preexec](https://github.com/rcaloras/bash-preexec) is loaded first, shtick uses its hooks instead of `PS0`.
- Load shtick last: anything that replaces `PS0` or `PROMPT_COMMAND` afterwards turns it off.


## Configuration

| variable | default | effect |
| --- | --- | --- |
| `SHTICK_NUDGE` | on | `0` records without printing nudges |
| `SHTICK_DISABLE` | unset | any value turns the hook off for that shell |
| `SHTICK_IGNORE` | none | space-separated name globs to skip, e.g. `'tmp* x'` |
| `SHTICK_IGNORE_SOURCES` | framework paths | space-separated source path globs to skip; set empty to track everything |
| `SHTICK_DATA_DIR` | `~/.local/share/shtick` (Windows: `%LOCALAPPDATA%\shtick`) | usage log location |
| `SHTICK_STATE_DIR` | `~/.local/state/shtick` (Windows: `%LOCALAPPDATA%\shtick\state`) | per shell definition dumps |
| `SHTICK_DEBUG` | unset | print hook errors |

## Privacy

Everything stays on your machine. Usage files record the time, shell, use or miss, shortcut kind, and name. They never contain the command line or its arguments. At startup, shtick saves the tracking start time and history file size under a hash of the file path. Only `suggest` and `import` read the history file's contents.

Keep the state directory private. It contains shell definitions and, for bash, a temporary copy of the latest history entry.

## How it works

The plugin writes this shell's aliases and functions to a small file whenever they change, then calls `shtick hook` before each command (zsh's `preexec`, bash's `PS0`). The hook matches the typed line, prints a nudge, and appends to the log. See [DESIGN.md](DESIGN.md).

## Status

zsh and bash. PowerShell is experimental. fish is planned. See the [roadmap](ROADMAP.md).

## License

Apache 2.0
