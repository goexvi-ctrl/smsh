# trap - set the EXIT trap

`trap` sets commands that run when the shell exits, for example to remove temporary files.

```
trap commands EXIT
trap - EXIT
trap
```

The commands are a single argument. Enclose them in single quotation marks, so that variables are expanded when the trap runs and not when it is set. A new trap replaces the previous one, and `-` removes it. Without arguments, `trap` lists the traps in the form of `trap` commands.

`0` is another name for `EXIT`.

> Only the `EXIT` trap runs. Traps for signals such as `INT` are accepted, but have no effect. An unknown name, such as `EXTI`, is not reported, and neither is a syntax error in the commands.

## Examples

```
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
date >"$tmp"
cat "$tmp"
```

## When the Trap Runs

Each script and subshell has its own `EXIT` trap, and does not inherit that of the calling shell. This includes background commands and all commands of a pipeline except the last.

The trap also runs when a script or subshell is terminated by `^C`, or because its output is no longer read, as in `sh script | head -n 1`.

The trap does not run when a signal, including `^C`, terminates the program `smsh` itself, or for background commands that are still running when smsh exits.

## Exit Status

The exit status is 0, or 2 if an option is given, as `trap` has no options.

## See Also

- [mktemp](help:mktemp), which creates temporary files
- [exit](help:exit), which terminates the shell
