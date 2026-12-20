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
	if !ok || c == "" || c == "." || c == ".." || p == "" {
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
		lines[i] = replaceOutsideCode(line, func(seg string) string {
			return ragMarker.ReplaceAllStringFunc(seg, func(m string) string {
				if ref, ok := parseRAGRef(ragMarker.FindStringSubmatch(m)[1]); ok {
					return f(ref)
				}
				return m
			})
		})
	}
	return strings.Join(lines, "\n")
}

// replaceOutsideCode applies f to the parts of line outside inline code spans.
func replaceOutsideCode(line string, f func(string) string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(line, '`')
		if i < 0 {
			break
		}
		n := len(line[i:]) - len(strings.TrimLeft(line[i:], "`"))
		end := strings.Index(line[i+n:], line[i:i+n])
		if end < 0 {
			break
		}
		b.WriteString(f(line[:i]) + line[i:i+n+end+n])
		line = line[i+n+end+n:]
	}
	return b.String() + f(line)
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
