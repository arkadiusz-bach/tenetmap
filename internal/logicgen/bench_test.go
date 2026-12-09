package logicgen

import (
	"os"
	"testing"
)

// BenchmarkCheckTree runs the whole check on the tree in LOGIC_BENCH_ROOT (e.g. a synthetic repository of 500 000
// lines, ~/tenetmap-views/logika-z-repo/bench/synth.py); without it the benchmark is skipped.
func BenchmarkCheckTree(b *testing.B) {
	root := os.Getenv("LOGIC_BENCH_ROOT")
	if root == "" {
		b.Skip("LOGIC_BENCH_ROOT not set")
	}
	for i := 0; i < b.N; i++ {
		files, err := ReadTree(root)
		if err != nil {
			b.Fatal(err)
		}
		Check(files, nil, nil)
	}
}
