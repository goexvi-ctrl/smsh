# addfolder - give the shell access to another folder

`addfolder` lets you choose a folder, which smsh and its app can then use. An app on an iPad or iPhone can open only its own files, and the folders that you have chosen for it.

```
addfolder [name]
addfolder -l
addfolder -r folder ...
```

The dialog in which you choose is that of the Files app. Then there is a link to the folder among the files of the app. It has the name that you give, or else that of the folder, with `-` in place of blanks, and with a number if there is something of that name already, as in `Downloads-2`. You can add a folder only once: if you choose it again, it keeps its name. `addfolder` prints where the link is, and where it leads:

```
~/Downloads -> /private/var/mobile/.../Downloads
```

The access stays, also when the app starts again, until you give it up.

## Options

| Option | What it does |
|---|---|
| `-l`, `--list` | Lists the folders that were added, and where they are. One that could not be opened when the app started is marked `(cannot be reached)` |
| `-r`, `--release` | Gives up these folders. The link goes, and the folder itself stays as it is |

`-r` takes the name of a folder as `-l` lists it, whatever the current directory is, or the path of the link or of the folder. Save the files in a folder that you are editing before you give it up. To get it back you have to choose it again.

## Examples

```
addfolder
ls ~/Downloads
```

Add a folder under another name, and give it up later:

```
addfolder books
ls $FOLDERS/books
addfolder -r books
```

## The Links

The variable `FOLDERS` is the directory with the links, so `$FOLDERS/Downloads` works also if you have changed `HOME`.

> Commands on what is in a folder, such as `rm ~/Downloads/old.txt`, act on the real files.

Do not use `rm` on a link. That does not end the access, and the app makes the link again the next time it starts.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | The folder was added, or the folders were listed or given up |
| 1 | You chose no folder, or one that cannot be opened or that you have added under another name, or the name is in use or not valid, or there is no added folder with a name after `-r` |
| 2 | The options were wrong, or there were too many names |
| 130 | `^C` ended it |

The program `smsh`, which runs in a terminal, does not have this command. In an app, `help` lists it if it is there.
