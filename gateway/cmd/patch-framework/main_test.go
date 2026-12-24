package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixture = `package logstore
func unrelated(){
 return inner, nil
}
func NewLogStore(){
 if enabled {
  return hybrid, nil
 }
 return inner, nil
}
`

func TestRun(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Mkdir(filepath.Join(src, "logstore"), 0755))
	must(os.WriteFile(filepath.Join(src, "logstore", "store.go"), []byte(fixture), 0444))
	must(os.WriteFile(filepath.Join(src, "go.mod"), []byte("module example.org/test"), 0444))
	for range 2 {
		must(run(src, dst))
		data, err := os.ReadFile(filepath.Join(dst, "logstore", "store.go"))
		must(err)
		for _, part := range []string{"return inner, nil", "return applyLogStoreWrapper(ctx, hybrid, logger)", "return applyLogStoreWrapper(ctx, inner, logger)"} {
			if strings.Count(string(data), part) != 1 {
				t.Fatalf("missing or duplicate %s: %s", part, data)
			}
		}
		data, err = os.ReadFile(filepath.Join(dst, "logstore", "cas_hook.go"))
		must(err)
		if string(data) != hook {
			t.Fatal("hook differs")
		}
		info, err := os.Stat(filepath.Join(dst, "go.mod"))
		must(err)
		if info.Mode()&0200 == 0 {
			t.Fatal("read-only copy")
		}
	}
}

func TestRejectDrift(t *testing.T) {
	for _, name := range []string{"inner", "hybrid"} {
		anchor := "return " + name + ", nil"
		for _, replacement := range []string{"return other, nil", anchor + "\n " + anchor, "nested:=func(){\n" + anchor + "\n}"} {
			if _, err := patch([]byte(strings.ReplaceAll(strings.Replace(fixture, "return inner, nil", "return unrelated, nil", 1), anchor, replacement))); err == nil {
				t.Errorf("accepted %s", replacement)
			}
		}
	}
}
