package opencode

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// BenchmarkInspect measures inventory only, not a no-op or apply sync.
func BenchmarkInspect(b *testing.B) {
	for _, count := range []int{25, 250} {
		b.Run(fmt.Sprintf("skills-%d", count), func(b *testing.B) {
			root := b.TempDir()
			if err := os.Mkdir(filepath.Join(root, "skills"), 0700); err != nil {
				b.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(root, "agents"), 0700); err != nil {
				b.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "opencode.json"), []byte("{}"), 0600); err != nil {
				b.Fatal(err)
			}
			for i := range count {
				dir := filepath.Join(root, "skills", fmt.Sprintf("skill-%04d", i))
				if err := os.Mkdir(dir, 0700); err != nil {
					b.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\ndescription: Fixture\n---\nFixture body\n"), 0600); err != nil {
					b.Fatal(err)
				}
			}
			b.ResetTimer()
			for range b.N {
				if _, _, err := Inspect(root, func(string) bool { return true }); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
