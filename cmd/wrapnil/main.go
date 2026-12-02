// Command wrapnil reports Wrap and Wrapf calls of github.com/go-faster/errors whose
// wrapped error is not checked or is nil. Wrap returns a non-nil error even for nil.
//
//	go install github.com/go-faster/errors/cmd/wrapnil@latest
//	go vet -vettool=$(which wrapnil) ./...
package main

import (
	"golang.org/x/tools/go/analysis/singlechecker"

	"github.com/go-faster/errors/cmd/wrapnil/analyzer"
)

func main() { singlechecker.Main(analyzer.Analyzer) }
