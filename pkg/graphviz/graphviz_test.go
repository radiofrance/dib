package graphviz_test

import (
	"os"
	"path"
	"testing"

	"github.com/radiofrance/dib/pkg/dag"
	"github.com/radiofrance/dib/pkg/dib"
	"github.com/radiofrance/dib/pkg/graphviz"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_GenerateGraph(t *testing.T) {
	t.Parallel()

	cwd, err := os.Getwd()
	require.NoError(t, err)

	graph, err := dib.GenerateDAG(
		path.Join(cwd, "../../test/fixtures/docker"),
		"eu.gcr.io/my-test-repository", "",
		map[string]string{})
	require.NoError(t, err)

	dir := t.TempDir()
	err = graphviz.GenerateGraph(graph, dir)
	require.NoError(t, err)
	assert.FileExists(t, path.Join(dir, "dib.dot"))
}

func Test_GenerateRawOutput_EmptyDAG(t *testing.T) {
	t.Parallel()

	expectedDAG := "digraph images {\n" +
		"  rankdir=LR; nodesep=0.12; ranksep=0.7;\n" +
		"  node[shape=box, style=\"rounded,filled\", fontname=\"Helvetica\", fontsize=11, height=0.3, " +
		"margin=\"0.12,0.04\", color=\"#adb5bd\", fillcolor=\"#f8f9fa\", fontcolor=\"#212529\"];\n" +
		"  edge[color=\"#8a939b\", arrowsize=0.6];\n" +
		"\n" +
		"}\n"

	tests := []struct {
		name     string
		input    *dag.DAG
		expected string
	}{
		{
			name:     "nil graph",
			input:    nil,
			expected: expectedDAG,
		},
		{
			name:     "empty graph",
			input:    &dag.DAG{},
			expected: expectedDAG,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			actual := graphviz.GenerateRawOutput(test.input)
			assert.Equal(t, test.expected, actual)
		})
	}
}

func Test_GenerateRawOutput_ValidDAG(t *testing.T) {
	t.Parallel()

	sub1 := dag.NewNode(&dag.Image{
		Name:      "registry.localhost/image1-child1-sub1",
		ShortName: "image1-child1-sub1",
	})

	child1 := dag.NewNode(&dag.Image{
		Name:         "registry.localhost/image1-child1",
		ShortName:    "image1-child1",
		NeedsRebuild: true,
	})
	child2 := dag.NewNode(&dag.Image{
		Name:         "registry.localhost/image1-child2",
		ShortName:    "image1-child2",
		NeedsRebuild: true,
	})

	node1 := dag.NewNode(&dag.Image{
		Name:         "registry.localhost/image1",
		ShortName:    "image1",
		NeedsRebuild: true,
	})
	node2 := dag.NewNode(&dag.Image{
		Name:         "registry.localhost/image2",
		ShortName:    "image2",
		NeedsRebuild: false,
	})
	node3 := dag.NewNode(&dag.Image{
		Name:         "registry.localhost/image3",
		ShortName:    "image3",
		NeedsRebuild: false,
	})

	child1.AddChild(sub1)
	node1.AddChild(child1)
	node1.AddChild(child2)

	inputGraph := &dag.DAG{}
	inputGraph.AddNode(node1)
	inputGraph.AddNode(node2)
	inputGraph.AddNode(node3)

	expected := "digraph images {\n" +
		"  rankdir=LR; nodesep=0.12; ranksep=0.7;\n" +
		"  node[shape=box, style=\"rounded,filled\", fontname=\"Helvetica\", fontsize=11, height=0.3, " +
		"margin=\"0.12,0.04\", color=\"#adb5bd\", fillcolor=\"#f8f9fa\", fontcolor=\"#212529\"];\n" +
		"  edge[color=\"#8a939b\", arrowsize=0.6];\n" +
		"\n" +
		"  \"registry.localhost/image1\" [label=\"image1\", tooltip=\"registry.localhost/image1\"" +
		", fillcolor=\"#d1e7dd\", color=\"#198754\", fontcolor=\"#0f5132\"];\n" +
		"  \"registry.localhost/image1\" -> \"registry.localhost/image1-child1\";\n" +
		"  \"registry.localhost/image1\" -> \"registry.localhost/image1-child2\";\n" +
		"  \"registry.localhost/image1-child1\" [label=\"image1-child1\", tooltip=\"registry.localhost/image1-child1\"" +
		", fillcolor=\"#d1e7dd\", color=\"#198754\", fontcolor=\"#0f5132\"];\n" +
		"  \"registry.localhost/image1-child1\" -> \"registry.localhost/image1-child1-sub1\";\n" +
		"  \"registry.localhost/image1-child1-sub1\" [label=\"image1-child1-sub1\"" +
		", tooltip=\"registry.localhost/image1-child1-sub1\"];\n" +
		"  \"registry.localhost/image1-child2\" [label=\"image1-child2\", tooltip=\"registry.localhost/image1-child2\"" +
		", fillcolor=\"#d1e7dd\", color=\"#198754\", fontcolor=\"#0f5132\"];\n" +
		"  \"registry.localhost/image2\" [label=\"image2\", tooltip=\"registry.localhost/image2\"];\n" +
		"  \"registry.localhost/image3\" [label=\"image3\", tooltip=\"registry.localhost/image3\"];\n" +
		"\n  subgraph cluster_standalone {\n" +
		"    label=\"Images without dependencies\"; labeljust=l; fontname=\"Helvetica\"; fontsize=11; " +
		"fontcolor=\"#6c757d\"; style=rounded; color=\"#dee2e6\";\n" +
		"    \"registry.localhost/image2\" -> \"registry.localhost/image3\" [style=invis];\n" +
		"  }\n" +
		"}\n"

	actual := graphviz.GenerateRawOutput(inputGraph)
	assert.Equal(t, expected, actual)
}
