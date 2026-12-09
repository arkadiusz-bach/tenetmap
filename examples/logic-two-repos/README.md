# Logic across two repositories

English · the format: [docs/logic-from-annotations.md](../../docs/logic-from-annotations.md#several-repositories)

`sklep/` (Go) and `bramka/` (Python) stand for two repositories. The shop calls the gateway by the contract key
`http:POST /v1/payments`, which the gateway's function declares with `entry=`. Each repository generates and checks
its own annotations; read together they give one logic of the scenario `platnosc`, from the client to the gateway's
database and back:

```sh
go run ./cmd/tenetmap-logic gen --root sklep=examples/logic-two-repos/sklep --root bramka=examples/logic-two-repos/bramka
go run ./cmd/tenetmap-logic check --root examples/logic-two-repos/sklep   # warns: no entry takes the key here
```
