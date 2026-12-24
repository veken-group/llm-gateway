// Command patch-framework installs the log store hook in a writable module copy.
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const hook = `package logstore

import (
 "context"
 "sync"

 "github.com/maximhq/bifrost/core/schemas"
)

type LogStoreWrapperFunc func(ctx context.Context, inner LogStore, logger schemas.Logger) (LogStore, error)

var (
 logStoreWrapperMu sync.RWMutex
 logStoreWrapper LogStoreWrapperFunc
)

func SetLogStoreWrapper(fn LogStoreWrapperFunc) {
 logStoreWrapperMu.Lock()
 defer logStoreWrapperMu.Unlock()
 logStoreWrapper = fn
}

func applyLogStoreWrapper(ctx context.Context, store LogStore, logger schemas.Logger) (LogStore, error) {
 logStoreWrapperMu.RLock()
 fn := logStoreWrapper
 logStoreWrapperMu.RUnlock()
 if fn == nil || store == nil {
  return store, nil
 }
 wrapped, err := fn(ctx, store, logger)
 if err != nil {
  _ = store.Close(ctx)
  return nil, err
 }
 return wrapped, nil
}
`

func patch(data []byte) ([]byte, error) {
	set := token.NewFileSet()
	tree, err := parser.ParseFile(set, "store.go", data, 0)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(data), "\n")
	found := map[string]int{}
	for _, decl := range tree.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "NewLogStore" || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ReturnStmt:
				i := set.Position(n.Pos()).Line - 1
				for _, name := range []string{"hybrid", "inner"} {
					anchor := "return " + name + ", nil"
					if strings.TrimSpace(lines[i]) == anchor {
						found[name]++
						lines[i] = strings.Replace(lines[i], anchor, "return applyLogStoreWrapper(ctx, "+name+", logger)", 1)
					}
				}
			}
			return true
		})
	}
	for _, name := range []string{"hybrid", "inner"} {
		if found[name] != 1 {
			return nil, fmt.Errorf("NewLogStore: expected exactly one 'return %s, nil', got %d", name, found[name])
		}
	}
	return []byte(strings.Join(lines, "\n")), nil
}

func run(src, dst string) error {
	if src == "" || dst == "" {
		return fmt.Errorf("both -src and -dst are required")
	}
	src, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	dst, err = filepath.Abs(dst)
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(src, dst); err == nil && filepath.IsLocal(rel) {
		return fmt.Errorf("destination cannot be inside source")
	}
	store := filepath.Join("logstore", "store.go")
	data, err := os.ReadFile(filepath.Join(src, store))
	if err != nil {
		return err
	}
	patched, err := patch(data)
	if err != nil {
		return err
	}
	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unexpected module entry %s", path)
		}
		content := patched
		if rel != store {
			content, err = os.ReadFile(path)
			if err != nil {
				return err
			}
		}
		return os.WriteFile(target, content, 0644)
	})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dst, "logstore", "cas_hook.go"), []byte(hook), 0644)
}

func main() {
	src := flag.String("src", "", "Bifrost framework module")
	dst := flag.String("dst", "", "writable output directory")
	flag.Parse()
	if err := run(*src, *dst); err != nil {
		log.Fatal(err)
	}
}
