# ln - create links

`ln` gives a file another name, or creates a symbolic link, which is a small file that leads to another.

```
ln [-f] file name
ln -s [-f] target name
```

If `name` is a directory, or a symbolic link to one, the link is created in it, with the name of the file. So `ln -sf` cannot make a link to a directory lead elsewhere. Remove the link first:

```
rm current
ln -s version2 current
```

## Options

| Option | What it does |
|---|---|
| `-s` | Creates a symbolic link |
| `-f` | Replaces a file that has the name already, but not a directory |

## Examples

```
ln -s ~/Documents/work work
ln letter.txt same-letter.txt
```

## Two Kinds of Links

| Kind | What it is |
|---|---|
| With `-s` | A name that stands for another name. It can lead to a directory, to another disk, or to nothing. If the file is moved or removed, the link leads nowhere |
| Without `-s` | A second name of the same file, which is there until both names are removed. It is only possible for files, and only on the same disk |

The target of a symbolic link is stored as you write it. If it does not start with a `/`, it is looked for from the directory that the link is in, and not from the one you are in: `ln -s a.txt sub/b` leads to `sub/a.txt`.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The link was created |
| 1 | It could not be created, for instance because there is a file with the name; or there were not two names |
| 2 | The options were wrong |

## See Also

- [readlink](help:readlink), which prints where a symbolic link leads
- [cp](help:cp), which makes an independent copy
