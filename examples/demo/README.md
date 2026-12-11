# Demo data of the two test shops

English · [Polski](README.pl.md)

One command starts a Tenetmap of its own and fills it with the two test shops:
[sklep-testowy](../sklep-testowy/README.md) in Polish and [test-shop](../test-shop/README.md) in English, each with
the same story in its language. The screenshots of the repository's README.md and README.pl.md show these two
projects ([scripts/screenshots](../../scripts/screenshots/README.md)).

```sh
sh examples/demo/start.sh          # build the image, start the app on http://127.0.0.1:8811, load both shops
sh examples/demo/start.sh --stop   # stop the containers; the image and the volumes stay
```

It needs Docker and git, nothing else: the app, the loader and the stand-in for GitHub run in containers
(`tenetmap-readme` and `tenetmap-readme-github`). The data is on a volume of its own (`tenetmap-readme-data`) that
every start makes anew, so the app you work in and its data are not touched.
`DEMO_PORT=8812 sh examples/demo/start.sh` takes another port.

The loader and the stand-in are one Go program, which a container of the image `golang:1.26-bookworm` compiles and
runs. What the compiler made stays in the volume `tenetmap-readme-gocache`, so only the first start compiles
everything. After `--stop` the image `tenetmap-readme:latest` and the two volumes stay; `docker rmi tenetmap-readme`
and `docker volume rm tenetmap-readme-data tenetmap-readme-gocache` remove them.

The image of the app is built from the commit you are on, while the loader, the demo data and the models of the shops
are read from the files as they are. So a change of the data shows at the next start, and a change of the app shows
once it is committed.

## What the demo holds

Besides its model, each shop gets:

- two repositories with the shop's code; the one of the API has the branches of two tasks;
- an iteration that includes today, and a milestone;
- assumptions on three levels: three of the project, two of services and one of a step;
- thirteen tasks across every column of the board, with people and agents as assignees, priorities, labels, estimates
  and due dates;
- a task with an approved plan of the Logic, the Logic of its branch that waits for a decision, the agent's work log
  and a result to accept;
- an agent's draft that changes one assumption and adds another;
- an agent's question to the owner, and a task an agent filed, which waits in Triage.

People belong to the whole instance, so both projects have the same ones: Anna, the owner, with Adam and Daniel. Dates
are counted from the day of loading, in the time zone of the screenshots (Europe/Warsaw).

## The files

- `data.json` is the whole story with the two languages side by side: every text is a pair `{"pl": …, "en": …}`, and
  a value without a pair is the same in both projects.
- `main.go` is the program of the demo, with the two parts below: `go run ./examples/demo load [URL]` and
  `go run ./examples/demo github`, from the root of the repository. `start.sh` runs both in containers, so you need
  no Go on your computer.
- `load.go` is the loader: it makes both projects from `data.json` in a running Tenetmap. What a person does in the
  story goes through the API of the interface, as the owner; what an agent does goes through MCP with that agent's
  token. So the data is made the way the app makes it, and the history says who did what. It needs a fresh instance,
  because it names the owner, adds people and takes new tokens for the two built-in agents: it looks first, and
  changes nothing when the instance has a project besides the sample one that every new instance starts with. It
  also stops when the app made no Logic from the code of a repository or of a branch.
- `github.go` stands in for the GitHub API. Tenetmap reads the Logic of a project from its repositories on GitHub,
  and the shops have none there, so the stand-in serves the code of the two shops from this checkout: a repository
  is one folder of a shop's code, and a branch is that folder with the few edits that `data.json` lists.
- `start.sh` runs all of it. When the loader fails, the two containers keep running, so you can look at what was
  loaded; `--stop` removes them.

The loader adds to the model of each shop what the examples themselves do not have: one assumption for each of two
services, and one function with steps, one of which holds the third-level assumption. The files of the two
examples stay as they are.

After a change of `data.json` run `sh examples/demo/start.sh` again and look at both projects, then take the
screenshots again with `sh scripts/screenshots/run.sh`, which also checks that no frame mixes the two languages.
`go test ./examples/demo/` checks that the lines of code and the nodes of the Logic that `data.json` names are in
both shops.
