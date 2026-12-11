# Test shop in English

English · [Polski](README.pl.md)

The English copy of the test shop from [examples/sklep-testowy](../sklep-testowy/README.md): the same online shop that
does not exist, with the same two people, three external systems, seven containers, 30 components and tables and nine
scenarios with 180 steps, and with every text a person reads in the app in English. It is here for the documentation:
the screenshots of the repository's [README.md](../../README.md) show this project, so the interface and the data in
them are in one language. The Polish shop stays the pattern of every model (`get_units_example`) and the one the tests
read.

- `model/` (`go run ./examples/test-shop/model`) writes the model, `units.json`. It is the twin of the builder of the
  Polish shop, with every text and every id in English.
- `load.sh [URL]` creates the project `test-shop` in a running Tenetmap and loads the model; it needs `curl`. Run it on
  a preview with a copy of the data.
- `code/` is the shop's code (a Go module of its own) with its `@logic` annotations in English. The Logic of placing
  an order is generated from it into `logic.json`, which `model/` takes
  ([docs/logic-from-annotations.md](../../docs/logic-from-annotations.md)).

Only the language differs from the Polish shop: names and descriptions, the IDs of people, external systems,
containers, components and scenarios (`customer`, `gateway`, `place-order`), the texts of the Logic with its `yes` and
`no` branches, the messages the customer sees, and a few local details (EUR for PLN, paying by card for BLIK, the
sample email address). Names that come from the code (classes, functions, tables, API paths, SQL) are the same in
both.

`go test ./internal/logicgen/` fails when the two models stop having the same structure, when this model stores other
logic than its code gives, and when it finds Polish left in this shop: a Polish letter, an error or the name of a
branch that is the same in both models, or the generator's own `tak` and `nie`. A Polish word without Polish letters
in a name or a description passes, so read a change of the texts before it goes in.
`go test ./examples/test-shop/model/` fails when `units.json` is not what the builder gives.

After a change of `code/`:

```sh
go run ./cmd/tenetmap-logic gen --root examples/test-shop/code --model examples/test-shop/units.json \
  --out examples/test-shop/logic.json && go run ./examples/test-shop/model
```

The generator names the two branches of an `if` in Polish (`tak` and `nie`) unless the annotation names them, so
every `if` in `code/` does, for example `then=yes else=no`.

[examples/demo](../demo/README.md) fills both shops with assumptions, tasks, drafts and the work of agents, as the
screenshots show them.
