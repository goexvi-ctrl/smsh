# addfolder - give the shell access to another folder

`addfolder` selects a folder outside the app, and gives smsh and its app access to it. An app on an iPad or iPhone can otherwise open only its own files.

```
addfolder [name]
addfolder -l
addfolder -r folder ...
```

`addfolder` opens the folder dialog of the Files app. It then creates a symbolic link to the selected folder among the app's own files, and prints the path of the link and its target:

```
~/Downloads -> /private/var/mobile/.../Downloads
```

The link is called `name`, which must not be in use. Without an argument, the link has the name of the folder, with each space replaced by a `-`, and with a number appended if that name is in use, as in `Downloads-2`. Selecting the same folder again does not add a second link.

The access persists when the app restarts, until `addfolder -r` releases it.

## Options

| Option | What it does |
|---|---|
| `-l`, `--list` | Lists the added folders and their paths. A folder that could not be opened when the app started is marked `(cannot be reached)` |
| `-r`, `--release` | Releases the access to each folder and removes its link. The folder itself is not changed |

The argument of `-r` is the name of the link, such as `Downloads`, or the path of the link or of the folder. Save any open files in the folder before releasing it. To regain access, select the folder again.

## Examples

```
addfolder
ls ~/Downloads
```

Add a folder under another name, and release it later:

```
addfolder books
ls $FOLDERS/books
addfolder -r books
```

## The Links

The variable `FOLDERS` contains the path of the directory that holds the links.

> Commands that use a path through a link, such as `rm ~/Downloads/old.txt`, act on the original files.

Do not remove a link with `rm`. That does not release the access, and the app creates the link again when it next starts.

## Exit Status

| Status | Meaning |
|---|---|
| 0 | Success |
| 1 | No folder was selected, the folder cannot be opened or is already added under another name, the name is invalid or in use, or the folder given to `-r` was not added |
| 2 | An option was invalid, or there were too many arguments |
| 130 | Interrupted by `^C` |

## Availability

Only some apps have this command. `help` lists it if it is available. The program `smsh`, which runs in a terminal, does not have it.
