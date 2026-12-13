// Package theme holds Versta's design tokens as Go constants, generated
// from tokens/tokens.json as the page's CSS variables are, for Go code that
// draws or describes the UI (a native view, window colors).
package theme

//go:generate go run ../internal/tokens/tokengen -in ../tokens/tokens.json -css ../packages/ui/styles/tokens.gen.css -go tokens_gen.go
