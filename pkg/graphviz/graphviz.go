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

// standaloneColumns is the number of columns used to lay out images without parent nor child.
const standaloneColumns = 4

// GenerateRawOutput generates the raw graphviz dot language from the given dag.DAG.
func GenerateRawOutput(graph *dag.DAG) string {
	rawGraphvizDotLang := []string{
		"digraph images {\n",
		"  rankdir=LR; nodesep=0.12; ranksep=0.7;\n",
		"  node[shape=box, style=\"rounded,filled\", fontname=\"Helvetica\", fontsize=11, height=0.3, " +
			"margin=\"0.12,0.04\", color=\"#adb5bd\", fillcolor=\"#f8f9fa\", fontcolor=\"#212529\"];\n",
		"  edge[color=\"#8a939b\", arrowsize=0.6];\n",
		"\n",
	}

	var standalone []string

	if graph != nil {
		graph.Walk(func(node *dag.Node) {
			img := node.Image

			label := img.ShortName
			if label == "" {
				label = img.Name
			}

			attrs := ""
			if img.NeedsRebuild {
				attrs = ", fillcolor=\"#d1e7dd\", color=\"#198754\", fontcolor=\"#0f5132\""
			}

			rawGraphvizDotLang = append(rawGraphvizDotLang, fmt.Sprintf(
				"  \"%s\" [label=\"%s\", tooltip=\"%s\"%s];\n",
				img.Name,
				label,
				img.Name,
				attrs,
			))

			if len(node.Parents()) == 0 && len(node.Children()) == 0 {
				standalone = append(standalone, img.Name)
			}

			for _, child := range node.Children() {
				rawGraphvizDotLang = append(rawGraphvizDotLang, fmt.Sprintf(
					"  \"%s\" -> \"%s\";\n",
					img.Name,
					child.Image.Name,
				))
			}
		})
	}

	rawGraphvizDotLang = append(rawGraphvizDotLang, standaloneCluster(standalone)...)
	rawGraphvizDotLang = append(rawGraphvizDotLang, "}\n")

	return strings.Join(rawGraphvizDotLang, "")
}

// standaloneCluster groups images without parent nor child in a grid, instead of one long column.
// Invisible edges chain each row, so every row is laid out on its own rank.
func standaloneCluster(images []string) []string {
	if len(images) == 0 {
		return nil
	}

	lines := []string{
		"\n  subgraph cluster_standalone {\n",
		"    label=\"Images without dependencies\"; labeljust=l; fontname=\"Helvetica\"; fontsize=11; " +
			"fontcolor=\"#6c757d\"; style=rounded; color=\"#dee2e6\";\n",
	}

	for i := 0; i < len(images); i += standaloneColumns {
		row := images[i:min(i+standaloneColumns, len(images))]
		if len(row) == 1 {
			lines = append(lines, fmt.Sprintf("    \"%s\";\n", row[0]))

			continue
		}

		lines = append(lines, fmt.Sprintf("    \"%s\" [style=invis];\n", strings.Join(row, "\" -> \"")))
	}

	return append(lines, "  }\n")
}
