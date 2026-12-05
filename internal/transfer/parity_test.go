package transfer

// The parity test runs one script of exports and imports with transfer.py and with this package (see paritytest).

import (
	"context"
	"fmt"
	"testing"

	"github.com/arkadiusz-bach/tenetmap/internal/paritytest"
	"github.com/arkadiusz-bach/tenetmap/internal/py"
	"github.com/arkadiusz-bach/tenetmap/internal/store"
)

func call(ctx context.Context, fn string, a py.Dict) (any, error) {
	arg := a.Value
	switch fn {
	case "transfer.export_project":
		return Export(ctx, py.Str(arg("project_id")))
	case "transfer.import_project":
		return Import(ctx, arg("document"), arg("project_id"), arg("name"), py.Truthy(arg("dry_run")))
	}
	return nil, fmt.Errorf("unknown call %s", fn)
}

func TestTransferParity(t *testing.T) {
	defer store.Close()
	paritytest.Run(t, "../paritytest/run.py", "testdata/steps.json", call)
}
