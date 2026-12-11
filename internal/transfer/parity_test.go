package transfer

// The parity test runs one script of exports and imports with this package and compares the answers with testdata/expected.txt, which transfer.py recorded (see paritytest).

import (
	"context"
	"fmt"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/jsonval"
	"github.com/arkadiusz-bach/tenetmap/internal/paritytest"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

func call(ctx context.Context, fn string, a jsonval.Dict) (any, error) {
	arg := a.Value
	switch fn {
	case "transfer.export_project":
		return Export(ctx, jsonval.Str(arg("project_id")))
	case "transfer.import_project":
		return Import(ctx, arg("document"), arg("project_id"), arg("name"), jsonval.Truthy(arg("dry_run")))
	}
	return nil, fmt.Errorf("unknown call %s", fn)
}

func TestTransferParity(t *testing.T) {
	defer store.Close()
	paritytest.Run(t, "testdata/steps.json", call)
}
