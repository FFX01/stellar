// Command compile runs all stages of the frontend on a Stellar file: the
// loader (lexer and parser), the HIR passes, and the checker.
package main

import (
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"stellar/internal/checker"
	"stellar/internal/hir"
	"stellar/internal/loader"
	"stellar/lib"
)

func main() {
	dumpHIR := flag.Bool("dump-hir", false, "print the HIR tables")
	flag.Parse()
	if flag.NArg() < 1 {
		log.Fatal("No file provided")
	}

	preludeFS, err := fs.Sub(lib.PreludeFS, "prelude")
	if err != nil {
		log.Fatal(err)
	}
	preludeLoader := loader.New(preludeFS)
	if _, err := preludeLoader.Load(preludeFS, "main.solr", nil); err != nil {
		log.Fatal(err)
	}

	path := flag.Arg(0)
	userFS := os.DirFS(filepath.Dir(path))
	ld := loader.New(userFS)
	if _, err := ld.Load(userFS, filepath.Base(path), nil); err != nil {
		log.Fatal(err)
	}
	if len(ld.Errors) > 0 {
		for _, e := range ld.Errors {
			fmt.Println(e)
		}
		log.Fatal("Loader errors, stopping...")
	}

	ctx := hir.NewContext(preludeLoader.Order, ld.Order)
	ctx.Run()
	if *dumpHIR {
		ctx.Dump()
	}

	checkErrors := checker.Check(ctx)
	if len(checkErrors) > 0 {
		for _, e := range checkErrors {
			fmt.Println(e)
		}
		log.Fatal("Checker errors, stopping...")
	}
}
