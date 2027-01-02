// Package treetext reads the text of a parse tree.
package treetext

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

// Of returns what tree.GetText() does, the text of its terminals in order,
// written once into a single buffer.
func Of(tree antlr.Tree) string {
	var text strings.Builder
	write(&text, tree)
	return text.String()
}

func write(text *strings.Builder, tree antlr.Tree) {
	if leaf, ok := tree.(antlr.TerminalNode); ok {
		text.WriteString(leaf.GetText())
		return
	}
	for _, child := range tree.GetChildren() {
		write(text, child)
	}
}
