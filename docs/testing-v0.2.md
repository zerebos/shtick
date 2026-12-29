# Trying shtick v0.2 locally

Start with the numbers below. Then spend a few minutes in your usual shell and see whether the reports suggest something worth practicing.

## 1. Check two weeks of data in a minute

From the repository root, paste this block into Bash or zsh. It needs Go 1.24 or later. It builds the checked-out code in a temporary directory, imports synthetic zsh history, and simulates live events. It never executes the sample Git commands. The reports use their own definitions, data, and state directories.

```sh
(
  set -e
  unset SHTICK_DISABLE
  demo=$(mktemp -d)
  echo "Temporary files in $demo"
  export SHTICK_DATA_DIR="$demo/data" SHTICK_STATE_DIR="$demo/state"
  export SHTICK_DEFS="$demo/demo.defs" SHTICK_NUDGE=0 SHTICK_IGNORE=""
  go build -o "$demo/shtick" .
  printf '%s\0' alias gst '' 'git status' alias gco '' 'git checkout' > "$SHTICK_DEFS"
  old=$(($(date +%s) - 9 * 86400))
  printf 'gst\n: %s:0;gst\n: %s:0;git status\n' "$old" "$old" > "$demo/hist"
  # The plugin marks the live file. Here we import a separate backup.
  "$demo/shtick" mark zsh "$demo/active"
  "$demo/shtick" import --histfile "$demo/hist"
  for line in gst gst gst 'git status' 'git checkout private-argument'
  do
    "$demo/shtick" hook -- "$line"
  done
  "$demo/shtick" trends
  "$demo/shtick" report --since 7d
  "$demo/shtick" top
  "$demo/shtick" report --since 7d -n 1 --json
  "$demo/shtick" trends --json -n 1
  "$demo/shtick" import --force --histfile "$demo/hist"
  "$demo/shtick" trends
)
```

Compare the two trend tables. They should be identical. Reimporting the same history should preserve all five live events.

| Check | Expected result |
| --- | --- |
| Trend totals | 2 previous events, 5 current events, 1 undated excluded |
| `gst` | 1 use and 1 miss before, 3 uses and 1 miss now. Adoption rises from 50% to 75%, a gain of 25 percentage points. |
| `gco` | No previous observations, one current miss. Previous adoption and change show a dash. Current adoption is 0%. |
| Weekly report | **21 keys saved, 16 more possible**. Three uses of `gst` save 3 × 7. The missed `git status` adds 7 extra characters and `git checkout` adds 9. The trailing argument adds nothing. |
| Missed and unused | `gco` appears in both sections. Its miss counts once, even with reminders muted. |
| All-time top | Including the undated use, `gst` has 5 uses and 2 misses. Look for **35** under EST SAVED. |
| Report JSON | With `-n 1`, the top-level `estimated_keys` still has `saved: 21` and `extra: 16`. The `gst` top row has `saved: 21` and `extra: 7`. |
| Trends JSON | Only `gst` is displayed with `-n 1`. Check `previous_estimated_keys` for 7 saved and 7 extra. Its current adoption is `0.75` and `change_pp` is `25`. Both JSON documents should omit command arguments, source paths and alias expansions. |

## 2. Check a real prompt

Build from your checkout and launch a fresh shell with that binary first on the search path. For example, in Bash or zsh run the following from the repo root.

```sh
go build -o dist/shtick .
PATH="$PWD/dist:$PATH" "$SHELL" -i
```

For PowerShell, use `go build -o dist/shtick.exe .` on Windows or `go build -o dist/shtick .` elsewhere. Start a new session with that directory first on your PATH.

Check that `shtick version` prints `shtick 0.2.0-dev` and the [plugin is loaded](../README.md#install). These commands contribute to your normal history and counts. Use a fresh shortcut name if `zzt` already exists. Enter each line at a separate prompt so the shell sees four distinct commands.

In Bash or zsh, run the following.

```sh
alias zzt='echo shtick-probe'
zzt one
zzt two
echo shtick-probe three
zzt four
```

In PowerShell, use this equivalent function.

```powershell
function zzt { Write-Output shtick-probe @args }
zzt one
zzt two
Write-Output shtick-probe three
zzt four
```

- Expect one reminder on the long form with nudges enabled. Check that your prompt and command output still look right.
- Run `shtick missed --since 1h -n 0`. Find `zzt` with one miss, three uses and 75% adoption.
- In Bash or zsh, `echo shtick-probe` is 17 characters and `zzt` is three. Look for **42** in `shtick top --since 1h -n 0` and **14** under EST EXTRA in the missed table. The different arguments should make no difference.
- In PowerShell, `zzt` is a function, so expect a dash in both estimate columns and `null` for its `estimated_keys` in JSON. To test a plain alias, run `Set-Alias zzp Get-Location` with a free name, then `zzp` and `Get-Location` on separate prompts. Expect 9 saved and 9 extra for `zzp`.
- Run `shtick trends --since 1h -n 0`. With no earlier observations, the change for `zzt` should be a dash.
- Try `shtick report --since 1h -n 0 --json` in a pipeline. With jq, use `jq '.missed[] | select(.name == "zzt")'`. In PowerShell, use `(shtick report --since 1h -n 0 --json | ConvertFrom-Json).missed`.
- Open a second terminal and check that reports still work in the first. Another shell with the same shortcut name should have independent counts. A fresh session needs the same definition to show its history.

## 3. Judge the defaults

Try `shtick trends --since 7d -n 5` on your own data. Plain history and PSReadLine lack timestamps, so the first few days may only have live data. Revisit after two weeks for a full comparison.

- Which row would you act on first? Did combined activity put it near the top, or would sorting by more misses or falling adoption help?
- Can you tell a missing baseline from a real 0% rate at a glance? Are the previous and current columns readable in your normal terminal width?
- Is a week a useful interval? Did one unusual day or a tiny sample make a change look more important than it was?
- For an alias you use often, how many characters do you actually type with completion and history recall? Compare that with the literal long form. Would a character count still influence which aliases you keep?

When reporting a surprise, note the shell and version, OS, command, expected count and observed count. A redacted row is enough. Keep raw history and definition dumps private.
