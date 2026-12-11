# The screenshots of the README

English · [Polski](README.pl.md)

One command takes the eight screenshots of [README.md](../../README.md) and of [README.pl.md](../../README.pl.md)
again, from the demo data of [examples/demo](../../examples/demo/README.md):

```sh
sh scripts/screenshots/run.sh
```

It starts the demo on 127.0.0.1:8811, takes every screen in English from the project `test-shop` and in Polish from
`sklep-testowy`, checks the language of every frame and stops the demo. When every frame and every check passed, it
writes `docs/images/en/<name>.webp` and `docs/images/pl/<name>.webp`; otherwise the files of `docs/images` stay as
they were. Everything runs in containers, so it needs Docker and git, nothing else.

| File | Screen |
| --- | --- |
| `system-map` | the System map at the containers level |
| `sequence` | a scenario as a sequence diagram, with one step chosen |
| `logic` | the Logic of the scenario at the code level: the code of a task's branch against the plan |
| `task-plan` | the window of a task: its code, its plan, the Logic of its branch to decide and the work log |
| `draft-review` | an agent's draft of the assumptions in the window of its task |
| `assumptions` | the assumptions on three levels |
| `task-board` | the task board |
| `inbox` | the inbox |

## How a frame is made

- The window is 1440 × 900 at scale 2, and the file is 3/4 of that, 2160 × 1350, as WebP. The time zone is
  Europe/Warsaw.
- English is a browser in en-US with the project `test-shop`, Polish a browser in pl-PL with `sklep-testowy`. The
  interface takes its language from a cookie, and a date field is drawn by the browser, so the browser itself runs in
  that language too.
- Both languages go through the same list (`SCREENS` in `shots.mjs`): the same address, the same steps and the same
  checks, so a pair of files shows one screen in one state.
- The browser's clock is frozen five seconds after the demo data was loaded, so a time counted from now ("a moment
  ago") reads the same on every run.
- The app names the fonts Inter and IBM Plex Mono first and ships neither, so a browser draws it with what its
  system has. The files in the repository are drawn with Segoe UI and Consolas, as on Windows: `run.sh` gives the
  browser the folder `/mnt/c/Windows/Fonts`, where WSL shows them, and `FONTS=/path/to/fonts` names another folder.
  Without these two fonts the command stops, because other fonts give the texts other widths and more of them are
  shortened. `FONTS=` (empty) draws with the fonts of the image all the same; take all sixteen files together then.

## What changes from run to run

Every run loads the demo data anew, so it changes files even when nothing else changed:

- `task-plan`, `draft-review` and `inbox` show the IDs the app gave the drafts and the time of loading;
- `task-board` shows due dates counted from the day of loading, so it changes with the day;
- in `sequence` and `task-plan` the browser smooths the edges of some letters a little differently each time, which
  the eye does not see.

`system-map`, `logic` and `assumptions` come out the same byte for byte. So compare a new file with the old one by
eye, not by its bytes.

## What is checked

`shots.mjs` ends with an error when a screen does not show what its paragraph of the README describes: every screen
lists the elements that must be whole inside the frame (`shows`). It also prints the texts that the interface
shortens with an ellipsis and the texts that an edge of the frame cuts. That list is for you to read: the command
does not fail on it.

The check (`check/main.go`, a Go program that `run.sh` compiles and runs in a container) reads the text of every
frame, which `shots.mjs` saves beside the PNG in `.local/screenshots/<language>/`:

- an English frame has no Polish letters, no text of the Polish shop and no Polish text of the interface;
- a Polish frame has no text of the English shop and no text of the interface left in English (a key of
  `locales/pl.json` whose Polish translation is a different text);
- the English side of `examples/demo/data.json` has no Polish letters.

A hit that is right as it is goes into `expected` in `check/main.go`, with the reason. The check compares texts and
looks for letters, it does not read: a word in the wrong language that has no Polish letter and stands in no text of
the shops or of the interface passes. The command ends with an error if any frame or check fails.

## Options

```sh
REUSE=1 sh scripts/screenshots/run.sh --only inbox,logic --lang pl   # the demo already runs and stays; two screens
sh scripts/screenshots/run.sh --scale 1                              # a quick trial: only the PNG files
DEMO_PORT=8812 sh scripts/screenshots/run.sh                         # another port for the demo
```

At scale 1 the files of `docs/images` stay as they are, and with `--only` or `--lang` only the files taken in that
run are replaced. Every run empties `.local/screenshots/<language>/` first, so what is there comes from the last run:
the PNG as the browser gave it, the text of the frame and the WebP file.

Nothing checks how a frame looks, so look at every file after the run.

## What stays on the computer

The command stops its containers. It leaves the image of the browser (`tenetmap-readme-tools`, about 2.7 GB) and what
the demo leaves: the image `tenetmap-readme` and the volumes `tenetmap-readme-data` and `tenetmap-readme-gocache`
([examples/demo](../../examples/demo/README.md)). `docker rmi tenetmap-readme-tools tenetmap-readme` and
`docker volume rm tenetmap-readme-data tenetmap-readme-gocache` remove them; the next run makes them again.
