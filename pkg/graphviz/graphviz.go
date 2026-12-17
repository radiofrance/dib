package graphviz

import (
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/radiofrance/dib/pkg/dag"
)

// graphDot is the name of the file containing the raw graphviz dot language representation of the dib graph.
const graphDot = "dib.dot"

// GenerateGraph writes the graphviz dot source of the dag.DAG in the given report.Report rootDir.
// The report renders it in the browser, so dib does not need Graphviz.
func GenerateGraph(dag *dag.DAG, reportRootDir string) error {
	return os.WriteFile(path.Join(reportRootDir, graphDot), []byte(GenerateRawOutput(dag)), 0o644)
}

// GenerateRawOutput generates the raw graphviz dot language from the given dag.DAG.
func GenerateRawOutput(graph *dag.DAG) string {
	rawGraphvizDotLang := []string{
		"digraph images {\n",
		"  rankdir = \"LR\";\n",
		"  node[fontsize=10, shape=cds, height=0.4];\n",
		"  edge[fontsize=10, arrowhead=vee];\n",
		"\n",
	}

	if graph != nil {
		graph.Walk(func(node *dag.Node) {
			img := node.Image

			color := "white"
			if img.NeedsRebuild {
				color = "red"
			}

			rawGraphvizDotLang = append(rawGraphvizDotLang, fmt.Sprintf(
				"  \"%s\" [fillcolor=%s, style=filled];\n",
				img.Name,
				color,
			))

			for _, child := range node.Children() {
				rawGraphvizDotLang = append(rawGraphvizDotLang, fmt.Sprintf(
					"  \"%s\" -> \"%s\" [dir=forward];\n",
					img.Name,
					child.Image.Name,
				))
			}
		})
	}

	rawGraphvizDotLang = append(rawGraphvizDotLang, "}\n")

	return strings.Join(rawGraphvizDotLang, "")
}
