# wait - wait for background jobs

`wait` waits until all commands that were started with `&` have ended.

```
wait
```

It waits for all of them: arguments, with which other shells choose a command, are ignored. smsh has no numbers for the commands in the background, and `$!` is always 0.

Commands that were started by a script run with `sh`, or by another command in the background, are not waited for. That script or command needs a `wait` of its own.

A pipe and `$( )` wait by themselves for the commands in the background that were started in them, unless the output of those goes elsewhere: `x=$(sleep 9 &)` takes nine seconds, and `x=$(sleep 9 >/dev/null &)` takes none.

When smsh ends, so do the commands in the background. A script that starts some needs a `wait` at its end if they are to finish.

## Examples

Do two things at once, and go on when both are done:

```
sort big.txt >sorted.txt &
wc -l big.txt >count.txt &
wait
cat count.txt
```

## Exit Status

It is 0, even if a command in the background has failed, and 130 if `^C` ended the waiting. To learn whether a command succeeded, let it write that to a file:

```
{ sort big.txt >sorted.txt && : >sorted.ok; } &
wait
[ -f sorted.ok ] && echo sorted
```

## See Also

- [sleep](help:sleep), which waits for some time
