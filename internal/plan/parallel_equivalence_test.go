package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// This tests scheduling equivalence in disposable fixtures, not safe sync apply.
func TestIndependentSerialAndParallelFixtureEquivalence(t *testing.T) {
	run := func(workers int) map[string]string {
		t.Helper()
		root := t.TempDir()
		tasks := make([]func() error, 12)
		for i := range tasks {
			name := fmt.Sprintf("target-%02d", i)
			payload := fmt.Sprintf("fixture-%02d", i)
			tasks[i] = func() error { return os.WriteFile(filepath.Join(root, name), []byte(payload), 0600) }
		}
		outcomes, err := RunIndependent(tasks, workers)
		if err != nil {
			t.Fatal(err)
		}
		for _, outcome := range outcomes {
			if !outcome.Started || outcome.Err != nil {
				t.Fatalf("outcomes %+v", outcomes)
			}
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		result := map[string]string{}
		for _, entry := range entries {
			data, err := os.ReadFile(filepath.Join(root, entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			result[entry.Name()] = string(data)
		}
		return result
	}
	if serial, parallel := run(1), run(4); !reflect.DeepEqual(serial, parallel) {
		t.Fatalf("serial %v, parallel %v", serial, parallel)
	}
}
