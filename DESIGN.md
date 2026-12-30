# shtick design

shtick tracks which of your zsh, bash, and PowerShell aliases and functions you actually use, nudges you when you type the long form of one, and reports what you use most, what you never touch, and what you keep typing by hand.

## Goals

- Cover functions, not just aliases. No existing tool does.
- Zero network, local files only.
- Record names, never arguments. The log should be safe to share.
- Fast enough to run on every command (target: a few ms per prompt).
- Useful on day one: backfill from existing history.

## Non-goals (v1)

- fish. The core is shell-agnostic; zsh, bash, and PowerShell plugins ship.
- bash older than 4.4 (no `PS0`), including macOS's /bin/bash 3.2.
- A TUI. Plain table output first; a Bubbletea view can come later.
- Suffix aliases (`alias -s`).

## Architecture

```
zsh plugin (shtick.plugin.zsh)          Go binary (shtick)
  precmd: dump defs when they change -->  defs file (per shell)
  preexec: shtick hook -- "$1"       -->  match line, print nudge, append usage log
  shtick() wrapper passes --defs     -->  reports, import, suggest

bash plugin (shtick.bash)
  PROMPT_COMMAND: dump defs          -->  defs file (per shell)
  PS0: history 1 > file, shtick hook -->  same hook, line read from the file
```

The binary can't see shell state, so the plugin exports it. On each prompt the zsh plugin compares the NUL-separated definitions, including alias values, function bodies, and source paths, with the previous dump in memory. When the signature changes it writes every alias, global alias, and function (with body and source file) to `$state/defs/<pid>.defs`, NUL separated, as `kind name source value` records. A dump may start with a `shell` record naming the shell (`shell\0bash\0\0\0`); dumps without one are zsh. Each shell has its own file because sessions can define different things. Files from dead shells are pruned by PID.

### What counts as "your" function

zsh and bash carry hundreds of framework and completion functions. Defaults skip:

- names starting with `_`, `.`, `+`, or `-`, and `prompt_*`
- hook names (`precmd`, `preexec`, `chpwd`, `TRAP*`, bash's `command_not_found_handle`, and the rest)
- unloaded autoload stubs
- functions whose source file matches a framework path (oh-my-zsh, zinit, antidote, zim, zplug, prezto, site-functions, bash-completion, oh-my-bash, bash-it, /etc/profile.d, /usr/share)

`SHTICK_IGNORE` adds name globs and `SHTICK_IGNORE_SOURCES` replaces the source globs.

### Matching a typed line

The line is split on `|`, `||`, `&&`, `;`, `&`, and newlines (quote, `$( )`, and backtick aware) into simple commands. Multi-command templates compare the operators inside each matched span, treating a newline as a semicolon and preserving operators across continued lines. Leading `VAR=value` words and precommand modifiers (`noglob`, `nocorrect`, `command`, `builtin`, `exec`, `time`, `sudo`, `doas`) are skipped.

- **Alias use:** the command word is an alias. Global aliases count anywhere in the line.
- **Function use:** the command word is a tracked function. An alias of the same name takes precedence. A hidden function is ineligible for nudges, including when a skipped PowerShell alias hides it.
- **Missed alias:** the command's words start with an alias's value and the alias name is shorter. Longest value wins.
- **Missed function:** the function body (as zsh reformats it) is a plain template. Each body line is a statement. If the last statement ends in `"$@"`, `$@`, `$*`, or `"$*"`, the typed statements must match the body with the last one as a prefix; otherwise they must match exactly. Bodies with positional parameters (`$1`) or control flow are skipped in v1.

### Nudge

`preexec` runs `shtick hook`, which prints to stderr before the command runs:

```
shtick: gst = git status
```

`SHTICK_NUDGE=0` keeps recording but stays quiet.

### bash

The bash plugin (`shell/shtick.bash`) feeds the same binary. The differences:

- **Dump.** Aliases come from `BASH_ALIASES`; bash has no global aliases. Functions come from `compgen -A function -X '_*'`, with `declare -F` (under `extdebug`, switched on only while dumping) as the source and `declare -f` as the value. The dump starts with a `shell bash` record. For bash dumps only, the defs loader unwraps `name () { ... }` so bodies match like zsh's, and maps the sources `main` and `environment` (typed at the prompt, inherited) to none. The per prompt signature is every alias name and value plus `declare -f` of every tracked function, not just counts, so redefining one at the prompt refreshes the dump (about 0.25 ms more per prompt than counts, with 120 definitions). The dump uses builtins with redirections and scratch files instead of `$( )`, so the check doesn't fork.
- **The typed line.** bash has no preexec that sees the raw line: `$BASH_COMMAND` holds one simple command after alias expansion, so an alias would look like its long form. The plugin reads the line from history. `PS0` (bash 4.4) is expanded after a line is read and before it runs; its `$( )` writes `HISTTIMEFORMAT= history 1` to `<pid>.defs.line` and execs `shtick hook --history-entry`, which strips the history number.
- **Lines not in history.** `PS0` runs in a subshell and can't keep state, so `PROMPT_COMMAND` notes `$HISTCMD` before each prompt. If it hasn't moved when `PS0` runs, no entry was added, and `history 1` would return the previous command. The hook is skipped, unless `ignoredups` or `erasedups` is the only thing that could have dropped the line, in which case it is a repeat and counts again. Under `ignoreboth` a repeat and a space-prefixed line look the same, so repeats count once.
- **bash-preexec.** If it is loaded first, the plugin adds itself to `preexec_functions` and `precmd_functions` and leaves `PS0` alone.
- **Shell hygiene.** The precmd keeps `$?` for `PS1`, runs last in `PROMPT_COMMAND` (so a `history -n` before it doesn't skew `$HISTCMD`), handles an array `PROMPT_COMMAND` (bash 5.1), loads under `set -u`, and chains onto an existing EXIT trap.
- **History.** bash files have optional `#<unix time>` lines; when present, the lines up to the next one are one (lithist) entry. bash doesn't metafy, so the zsh decoder isn't used. The format comes from the file name (so `--histfile ~/.zsh_history` reads as zsh), then the dump: a `shell bash` record means bash, and no record means zsh. `SHTICK_SHELL` (set by the plugin wrappers) and then `$SHELL` are used only for a shell name shtick doesn't know.

### PowerShell

The plugin (`shell/shtick.plugin.ps1`) follows the same shape, with these differences:

- **Hook.** PowerShell has no `preexec`. The plugin uses PSReadLine's `AddToHistoryHandler`, which runs after Enter and before the command runs. Only one handler can be registered, so the plugin calls the previous one (by default PSReadLine's, which keeps lines that look like secrets out of the history file) and returns its answer. The definitions dump happens in the same handler instead of on the prompt, so the plugin doesn't have to wrap `prompt` and fight with prompt themes over it.
- **Passing the line.** The line goes to `shtick hook` through `SHTICK_LINE`, since Windows PowerShell 5.1 mangles quotes in native command arguments. `--stdout` sends the nudge back on stdout, and the plugin prints it with `Write-Host`. The plugin saves and restores `$LASTEXITCODE` around the call.
- **Dump.** The shell record is `shell\0pwsh\0\0\0`. It tells the binary to fold case, skip PowerShell built-ins, and read PSReadLine history, which is always PSReadLine whatever the file is called. The wrapper also sets `SHTICK_SHELL=pwsh`. As in bash, the signature is every alias name and target plus every function name and body, so redefining one at the prompt refreshes the dump. The plugin marks aliases and functions from `InitialSessionState.CreateDefault()` as `builtin`. Function sources are `ScriptBlock.File`, or the module's path, matched against `DefaultPwshIgnoreSources` with backslashes turned into forward slashes.
- **Parsing.** `shparse.SplitPwsh` covers PowerShell quoting: backtick escapes and line continuations, `''` and `""` doubling, smart quotes, groups like `( )`, `$( )`, `@( )`, `{ }` and `@{ }` kept as single words, and `#` and `<# #>` comments. `StripPwsh` drops the `&` and `.` operators, `sudo`, and `$x =` assignments. Command names match case-insensitively; arguments don't.
- **Templates.** A trailing `@args` or `$args` makes a template a prefix match, and any other use of `$args`, `$input`, `$_`, `$PSBoundParameters` or `$MyInvocation` disqualifies it. So do keywords, `param(...)`, attributes like `[CmdletBinding()]`, and statements that start with `$`, `(` or `@`.
- **History.** PSReadLine records no timestamps. The plugin passes its history path to the same startup command as zsh and bash.
- **Suggest.** It prints `function name { cmd @args }` instead of an alias, because PowerShell aliases can't take arguments.

## Storage

The store owns the files below. `$data` defaults to `$XDG_DATA_HOME/shtick` or `~/.local/share/shtick`. `$state` defaults to `$XDG_STATE_HOME/shtick` or `~/.local/state/shtick`. The [configuration table](README.md#configuration) lists overrides and Windows defaults.

| File | Writer | Purpose |
| --- | --- | --- |
| `$data/v2/live.tsv` | Hook | One append per line with matches, shared by concurrent sessions |
| `$data/v2/history-{zsh,bash,pwsh}.tsv` | Import | One replaceable snapshot per history format, including empty imports |
| `$data/v2/starts/<shell>/<path-hash>.mark` | Plugin startup | Initial Unix time and byte length for one history file |
| `$state/defs/<pid>.defs` | Shell plugin | Current definitions and sources for this session |
| `$data/usage.tsv` | Older versions only | Original four-column log, preserved in place |

Both kinds of TSV use five tab-separated fields per event. The filename identifies live or imported data.

```text
unix_seconds    shell    outcome    kind        name
1700000000      zsh      used       alias       gst
1700000001      bash     missed     function    gco
0               pwsh     used       alias       k
```

The heading is illustrative. Files have no header. Zero denotes an unknown history timestamp. A global alias has kind `global`. The matcher supplies the outcome and definition kind independently. Command lines, argument values, and definition bodies stay out of these records.

A hook writes one buffer using `O_APPEND` and never scans the log. Reports read the current shell's records from the live log and its import snapshot. Each import stages a private file in the destination directory and checks the write, flush, and close before publishing. An ordinary import creates a hard link so only one concurrent first import succeeds. A forced import renames the staged file over that shell's previous snapshot. Concurrent forced imports for the same shell leave the last published snapshot. The live file is never replaced. This assumes a local filesystem with hard links and same-directory replacement.

Bash also uses `<pid>.defs.tmp` and `<pid>.defs.line` in the definitions directory. The latter can hold the latest command line. The exit hook and dead-session cleanup remove scratch files. Treat the state directory as private.

### Upgrade from the original log

The original log omitted the shell on live records and the definition kind on misses. Those fields cannot reliably be reconstructed. The new reader ignores the original log and old size marks. After updating, open a new shell and run `shtick import` once in each shell you use. This rebuilds a snapshot from available history using current definitions. Commands missing from history cannot be recovered that way. The old file stays untouched.

## Commands

| command | does |
| --- | --- |
| `shtick report [-n N] [--since WHEN]` | top used, unused, and missed sections |
| `shtick top [-n N] [--since WHEN]` | most used aliases and functions |
| `shtick unused [--since WHEN]` | no recorded uses in the period |
| `shtick missed [-n N] [--since WHEN]` | times you typed the long form |
| `shtick trends [-n N] [--since WHEN]` | compare adoption and counts with the previous period, default 7d |
| `shtick suggest` | long commands from history you type often with no alias or function |
| `shtick import` | one-time backfill from `$HISTFILE` |
| `shtick defs` | list what shtick is tracking and why something is skipped |
| `shtick hook` | internal, called before a command runs |
| `shtick mark` | internal, called on plugin startup |

Reports join on shell, kind, and name, folding name case in PowerShell. Renamed and deleted shortcuts drop out. Redefining a shortcut under the same name and kind retains its counts.

### Adoption and time windows

The five usage commands share one aggregation. With `--since`, it includes only timestamps between the cutoff and the report clock, inclusive at Unix-second resolution. Relative days and weeks are fixed intervals of 24 and 168 hours. A calendar date starts at midnight in the clock's local time zone. The header counts uses plus misses for current definitions before sorting and limiting, and separately counts matching records with timestamp zero. All-time reports include those undated events.

A row's adoption rate is `uses / (uses + misses)` in that sample. The matcher decides whether the current shortcut can produce a nudge, just as it does for `defs`. A rate is undefined for an empty sample or an ineligible definition. The tables reserve 0% and 100% for exact endpoints. Very small nonzero rates and nearly complete rates display as `<1%` and `>99%`. A definition change can affect eligibility even when counts carry over.

Filtering happens during reporting. It leaves stored data, hook behavior, and history import boundaries unchanged.

### Keystroke estimates

Reports use the current definitions and existing counts. The estimate for one use is the number of Unicode code points in the alias expansion minus the number in its name. Runs of internal spaces or tabs count as one space. Any arguments after the matched prefix cancel out. Multiplying this difference by uses gives `saved`, and multiplying it by misses gives `extra`. The two figures are independent.

Only nudgeable regular aliases with a positive difference qualify. Names and words must consist of letters, decimal digits, or `-._/+`. Leading or trailing blanks disqualify a definition, as do quoted words, command separators, redirects, variables, globs, and other shell syntax. PowerShell targets must be a single command name. The first word cannot name another known shortcut, and tracked global aliases cannot occur in any position.

Sum eligible rows before ranking, once per period, so row limits and repeated appearances across report sections never change the estimate. An eligible alias with no events has zero saved and extra keys. An unsupported row or a whole period with no eligible activity has no estimate. No new data is collected. Redefining an alias changes the estimate for its existing counts.

### Trends

`trends` defaults to the last seven days. The current window is identical to `report --since` for the same clock. Given inclusive endpoints `[start, end]`, the previous window ends at `start - 1` and contains the same number of seconds, including when the start is a local date. A single pass assigns each dated event to at most one window. Undated exclusions count once across the comparison.

Both periods use the same current definitions. The change in percentage points is 100 times the difference between the unrounded adoption rates. If either rate is unknown, the change is unknown. A shortcut stays visible if it has any observations in either period. The busiest shortcuts across both periods come first, with ties broken by name and kind. Recheck small samples before drawing conclusions.

### JSON output

`--json` writes a single version 1 document to stdout. Text and JSON share the same selected rows, order, limits, and totals. Errors go to stderr. Only explicit usage fields are serialized.

| Field | Meaning |
| --- | --- |
| `version`, `command`, `shell` | Integer schema version, requested command, and shell from the definitions dump |
| `window` | Inclusive `start` and `end` in Unix seconds, or `null` for all time |
| `events`, `undated_excluded` | Current sample size before row limits and number of undated events excluded |
| `estimated_keys` | Current period totals across simple aliases before row limits, as `{"saved":21,"extra":16}` or `null` |
| `previous_estimated_keys` | Previous period totals or `null`, only on `trends` |
| `top`, `unused`, `missed` | `report` supplies all three arrays. Each individual command supplies only its own array. Requested empty sections are `[]`. |
| `previous_window`, `previous_events`, `trends` | Only present for `trends`. The comparison bounds, previous sample size and trend rows. |

Every row has `name`, `kind`, and `can_nudge`. Ordinary rows also have `uses`, `misses`, `estimated_keys` (per shortcut or `null`), `adoption` (a fraction or `null`), `last_used`, and `last_missed` (latest known Unix seconds or `null`). Trend rows place those six fields inside `previous` and `current` and provide a numeric or `null` `change_pp`. A zero rate means at least one miss and no uses. JSON omits expansions, arguments and source paths.

### Import

At shell startup, `shtick mark` saves the start time and size of the history file. The key uses the shell and a SHA-256 digest of the absolute path, lowercased on Windows. Startup reads file metadata only. A new session cannot overwrite the first mark. Each path gets an independent cutoff, while imports replace one snapshot per shell.

Timestamped bash and extended zsh entries must predate the start time. For direct hooks or older plugins with no marks for that shell, the fallback is the earliest live event from that shell. An unmarked backup does not inherit a different marked file's cutoff. In mixed zsh history with a time cutoff, undated lines are skipped because their position relative to live tracking is unknown.

Plain zsh, plain bash, and PSReadLine history use the initial byte length. If a size is missing or exceeds the current length, the importer warns about possible overlap and reads the full file. A file rewritten in place can invalidate a byte offset even if the new file is longer. Use a pre-tracking backup in that case.

### Suggest

Scans history, counts the first two to three words of each simple command that no alias or function covers, and prints candidates above a threshold with a proposed name (initials, checked against existing aliases, functions, and `$PATH`).

## Hook benchmarks

Run the benchmarks on the same machine when comparing revisions.

```sh
go test -run '^$' -bench '^BenchmarkHook' -count=3 .
```

`BenchmarkHook` measures an in-process call with 120 and 600 definitions. Each dump contains equal numbers of aliases and functions sharing common first words. The unmatched, used, and missed cases include reading the dump, matching, and appending when appropriate. `BenchmarkHookProcess` measures a missed shortcut with 120 definitions, including executable startup. Neither benchmark includes shell-side dump generation. Both use temporary data directories.

## Why Go

A single binary ships with `go install`. The standard library covers parsing, storage, and reporting without a service or external dependencies. See [ROADMAP.md](ROADMAP.md) for proposed features.
