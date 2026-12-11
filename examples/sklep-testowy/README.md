# Test shop

English · [Polski](README.pl.md)

An online shop that does not exist, as an example of the scenario map (`?page=scenario-map`): two people, three
external systems, one system with seven containers, 30 components and tables, and nine scenarios (sign-up, log-in,
deleting the account, adding to the cart, placing, paying through a webhook, changing and cancelling an order,
shipping by the staff) with 180 steps, their error branches and frames. Its content is in Polish:
[examples/test-shop](../test-shop/README.md) is the same shop in English, the one in the screenshots of the
repository's README.md, and [examples/demo](../demo/README.md) fills both with assumptions, tasks and drafts.

- `model/` (`go run ./examples/sklep-testowy/model`) writes the model, `internal/store/pattern/units-sklep-testowy.json`; the Go and the frontend
  tests read it.
- `load.sh [URL]` creates the project `sklep-testowy` in a running Tenetmap and loads the model. Run it on a preview
  with a copy of the data.

The model is an ordinary model by services with a few more fields: `c4`, `sys` and `parts` on a service, `systems` at
the root, `steps` and `frames` on a scenario. `src/scenarioMap.mjs` describes them. The map lays itself out from these
(see [docs/agents.md](../../docs/agents.md#the-scenario-map-lays-itself-out)), so the services keep no `x`, `y`, `w`
or `h`. It is the pattern for every project: `get_units_example` gives it to agents with the schema of its fields, and
`put_units` checks the same rules (see the checklist in docs/agents.md).

The fourth level of C4, the code, is there for the components the orders go through: `OrderController`,
`OrderService`, `PaymentService`, `Repository` and `PaymentWebhook` have `code` (classes, interfaces, functions and
an entity with their methods) and `links`, the tables `carts`, `orders`, `order_items`, `payments` and `outbox` have
`cols`, and the steps of placing and paying for an order name their methods in `af` and `bf`. The other components have
no code level, as most components of a real model would not.

Three scenarios describe their **Logic** in the code (`logic` on the scenario, the view Logic on the code level): placing
an order (a decision on an empty cart, a loop over the items of the cart with the out-of-stock branch, a transaction, the
gateway's timeout), editing an order (the If-Match version, the status, an extra payment when the total grows, a
concurrent change) and the payment webhook (the signature, the idempotent second webhook, the e-mail in the background).

The Logic of placing an order is not written by hand: it is generated from the `@logic` annotations in the shop's code
in `kod/` (a Go module of its own) into `logic.json`, which `model/` takes, with the lines of the annotated
methods ([docs/logic-from-annotations.md](../../docs/logic-from-annotations.md)). After a change of `kod/`:

```sh
go run ./cmd/tenetmap-logic gen --root examples/sklep-testowy/kod --model internal/store/pattern/units-sklep-testowy.json \
  --out examples/sklep-testowy/logic.json && go run ./examples/sklep-testowy/model
```

`go test ./internal/logicgen/` fails while the model stores other logic than the code gives.
