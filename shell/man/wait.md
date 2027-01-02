# wait - wait for background commands

`wait` waits until all background commands, which are started with `&`, have finished.

```
wait
```

Arguments are ignored: `wait` cannot wait for a single command. smsh has no job or process numbers, and `$!` is always 0.

`wait` waits only for the background commands of the current shell, not for those of a script run with `sh` or of another background command.

Background commands are terminated when smsh exits. Use `wait` at the end of a script that is run by the program `smsh`, to let them finish.

## Examples

Run two commands in parallel, and continue when both have finished:

```
sort big.txt >sorted.txt &
wc -l big.txt >count.txt &
wait
cat count.txt
```

Record whether a background command succeeded, as `wait` does not return its status:

```
{ sort big.txt >sorted.txt && : >sorted.ok; } &
wait
[ -f sorted.ok ] && echo sorted
```

## Exit Status

| Status | Meaning |
|---|---|
| 0 | All background commands have finished, whether or not they succeeded |
| 130 | Interrupted by `^C` |

## See Also

- [sleep](help:sleep), which waits for a number of seconds
