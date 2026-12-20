package sdd_test

import (
	"reflect"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func TestRAGRefs(t *testing.T) {
	body := "See [[rag:research/any-sdd/rag-links.md]] and [[rag:research/any-sdd/rag-links.md]] and [[rag:notes/b.md]].\n" +
		"```\n[[rag:fenced/x.md]]\n```\n`[[rag:coded/x.md]]` [[rag:./x.md]] [[rag:../x.md]] [[rag:nopath]] [[rag:research/../x.md]] [[rag:research/ a.md]]\n"
	want := []sdd.RAGRef{{"research", "any-sdd/rag-links.md"}, {"notes", "b.md"}}
	if got := sdd.RAGRefs(body); !reflect.DeepEqual(got, want) {
		t.Errorf("RAGRefs = %v, want %v", got, want)
	}
}
