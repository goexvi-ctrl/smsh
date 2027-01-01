# trap - set the EXIT trap

`trap` sets commands that run when the shell ends. That is the place to remove temporary files.

```
trap commands EXIT
trap - EXIT
trap
```

The commands are one argument, so quote them. In single quotation marks, the variables in them are expanded when they run, and not now. A second `trap` replaces the first. A `-` instead of the commands removes the trap, and `trap` alone lists those that are set, as commands that would set them again.

## Examples

```
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
date >"$tmp"
cat "$tmp"
```

## When It Runs

- Subshells, scripts run by their name or with `sh`, commands in the background, and all parts of a pipe but the last have an `EXIT` trap of their own, which runs when they end. They do not run that of the shell around them. A command in the background that is still running when smsh ends does not run its own.
- It also runs when `^C` ends a subshell, or a script that was started within smsh. A second `^C` stops the trap.
- It also runs when nobody reads the output of a script any more, as in `sh script | head -n 1`.
- It does not run when `^C` or another signal ends the program smsh, as in `smsh script` typed in another shell.

Instead of `EXIT` you can write `0`.

Traps for signals, such as `INT`, can be set and are listed, but they never run. No name is checked: after `trap 'rm tmp' EXTI` nothing happens at the end. Mistakes in the commands are not reported either: if they are not valid, none of them runs.

## Exit Status

It is 0, and 2 if there was an option, such as the `-p` of other shells. Then the traps stay as they were. Only `--` is allowed before the commands.

## See Also

- [mktemp](help:mktemp), which creates temporary files
- [exit](help:exit), which ends the shell
