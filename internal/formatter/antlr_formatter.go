package formatter

import (
	"errors"
	"fmt"
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"github.com/readper/lpcfmt/internal/ast"
	"github.com/readper/lpcfmt/parser"
)

// ErrSyntax is returned (wrapped) when the source cannot be parsed. The
// original source is returned unchanged alongside it, so callers must not
// treat the output as formatted.
var ErrSyntax = errors.New("syntax error")

// FormatWithANTLR formats LPC source code using the ANTLR parser and AST
func FormatWithANTLR(src string) (string, error) {
	// Create lexer
	input := antlr.NewInputStream(src)
	lexer := parser.NewlpcLexer(input)

	// Lexer errors (unrecognised characters) must count as failures: the lexer
	// silently drops what it cannot tokenise, which could otherwise lose code.
	lexer.RemoveErrorListeners()
	errorListener := &formatErrorListener{errors: []string{}}
	lexer.AddErrorListener(errorListener)

	// Create token stream
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)

	// Create parser
	p := parser.NewlpcParser(stream)

	// Add error listener
	p.RemoveErrorListeners()
	p.AddErrorListener(errorListener)

	// Parse the program
	tree := p.Program()

	// Check for parsing errors
	if len(errorListener.errors) > 0 {
		return src, fmt.Errorf("%w: %s (共 %d 個錯誤)", ErrSyntax,
			errorListener.errors[0], len(errorListener.errors))
	}

	// Build AST from parse tree
	srcLines := strings.Split(src, "\n")
	builder := ast.NewBuilder(stream, srcLines)
	astTree := builder.Build(tree)

	// Format from AST
	formatter := ast.NewFormatter()
	result := formatter.Format(astTree)

	return result, nil
}

// formatErrorListener collects parsing errors
type formatErrorListener struct {
	*antlr.DefaultErrorListener
	errors []string
}

func (l *formatErrorListener) SyntaxError(recognizer antlr.Recognizer, offendingSymbol interface{}, line, column int, msg string, e antlr.RecognitionException) {
	l.errors = append(l.errors, fmt.Sprintf("line %d:%d %s", line, column, msg))
}
