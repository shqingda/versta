// Command tokengen writes the CSS and Go forms of tokens/tokens.json.
//
//	go run ./internal/tokens/tokengen -in tokens/tokens.json -css packages/ui/styles/tokens.gen.css -go theme/tokens_gen.go
package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"

	"github.com/shqingda/versta/internal/tokens"
)

func main() {
	in := flag.String("in", "tokens/tokens.json", "the tokens")
	css := flag.String("css", "", "the stylesheet to write")
	goFile := flag.String("go", "", "the Go file to write")
	pkg := flag.String("pkg", "theme", "the Go file's package")
	flag.Parse()
	b, err := os.ReadFile(*in)
	if err != nil {
		log.Fatal(err)
	}
	t, err := tokens.Parse(b)
	if err != nil {
		log.Fatalf("%s: %v", *in, err)
	}
	if *css != "" {
		write(*css, t.CSS())
	}
	if *goFile != "" {
		src, err := t.Go(*pkg)
		if err != nil {
			log.Fatal(err)
		}
		write(*goFile, src)
	}
}

func write(path string, b []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		log.Fatal(err)
	}
}
