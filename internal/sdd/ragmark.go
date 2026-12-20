package sdd

import (
	"net/url"
	"regexp"
	"strings"
)

var ragMarker = regexp.MustCompile(`\[\[rag:([^\s\[\]]+)\]\]`)

// RAGRef names one any-rag document: the first segment of a marker is the
// collection, the rest the path.
type RAGRef struct{ Collection, Path string }

func (r RAGRef) String() string { return r.Collection + "/" + r.Path }

// URL is the any-rag web page of the document, each segment path-escaped.
func (r RAGRef) URL(base string) string {
	segs := strings.Split(r.Collection+"/"+r.Path, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.TrimRight(base, "/") + "/documents/" + strings.Join(segs, "/")
}

func parseRAGRef(s string) (RAGRef, bool) {
	c, p, ok := strings.Cut(s, "/")
	if !ok || c == "" || p == "" {
		return RAGRef{}, false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == ".." {
			return RAGRef{}, false
		}
	}
	return RAGRef{Collection: c, Path: p}, true
}

// ReplaceRAG replaces each marker [[rag:<collection>/<path>]] in body, outside
// fenced code, with what f returns for its document. A malformed marker stays
// as it is.
func ReplaceRAG(body string, f func(RAGRef) string) string {
	var fence string
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if fenceLine(&fence, line) || !strings.Contains(line, "[[rag:") {
			continue
		}
		lines[i] = ragMarker.ReplaceAllStringFunc(line, func(m string) string {
			if ref, ok := parseRAGRef(ragMarker.FindStringSubmatch(m)[1]); ok {
				return f(ref)
			}
			return m
		})
	}
	return strings.Join(lines, "\n")
}

// RAGRefs lists the documents the markers of body name, in order, once each.
func RAGRefs(body string) []RAGRef {
	var refs []RAGRef
	seen := map[RAGRef]bool{}
	ReplaceRAG(body, func(r RAGRef) string {
		if !seen[r] {
			seen[r] = true
			refs = append(refs, r)
		}
		return ""
	})
	return refs
}
