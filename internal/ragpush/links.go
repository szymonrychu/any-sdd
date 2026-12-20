package ragpush

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

const relDerivedFrom = "derived_from"

type docRef struct {
	Collection string `json:"collection"`
	Path       string `json:"path"`
}

type ragLink struct {
	From     docRef `json:"from"`
	To       docRef `json:"to"`
	Relation string `json:"relation"`
}

// syncLinks makes the derived_from links of each linked file the markers of its
// body: missing ones are added, ones no marker names any more are removed. The
// upload's own links field only adds, and one bad target fails the whole
// upload, so links go through the links API after it. A failure (a target that
// does not exist, one the worker may not read, any-rag down) is logged and
// skipped: links never fail the pass or hold the cursor.
func (p *Pusher) syncLinks(ctx context.Context, t sdd.TenantID, files []File) {
	log := p.Log
	if log == nil {
		log = slog.Default()
	}
	for _, f := range files {
		if !f.Linked {
			continue
		}
		from := docRef{p.Collection, f.Path}
		body, err := p.request(ctx, t, http.MethodGet, p.collectionURL()+"/links/"+escapePath(f.Path), nil, "", "links", 0)
		var have []ragLink
		if err == nil {
			err = json.Unmarshal(body, &have)
		}
		if err != nil {
			log.Warn("rag links skipped", "path", f.Path, "err", err)
			continue
		}
		want := map[docRef]bool{}
		for _, r := range f.Refs {
			want[docRef{r.Collection, r.Path}] = true
		}
		for _, l := range have {
			if l.From != from || l.Relation != relDerivedFrom {
				continue
			}
			if !want[l.To] {
				p.unlink(ctx, t, log, from, l.To)
			}
			delete(want, l.To)
		}
		for _, r := range f.Refs {
			if to := (docRef{r.Collection, r.Path}); want[to] {
				p.link(ctx, t, log, from, to)
			}
		}
	}
}

func (p *Pusher) link(ctx context.Context, t sdd.TenantID, log *slog.Logger, from, to docRef) {
	b, _ := json.Marshal(ragLink{From: from, To: to, Relation: relDerivedFrom})
	u := strings.TrimRight(p.URL, "/") + "/api/v1/links"
	if _, err := p.request(ctx, t, http.MethodPost, u, bytes.NewBuffer(b), "application/json", "link", 0); err != nil {
		log.Warn("rag link skipped", "from", from.Path, "to", to.Collection+"/"+to.Path, "err", err)
	}
}

func (p *Pusher) unlink(ctx context.Context, t sdd.TenantID, log *slog.Logger, from, to docRef) {
	q := url.Values{"from": {from.Collection + "/" + from.Path}, "to": {to.Collection + "/" + to.Path}, "relation": {relDerivedFrom}}
	u := strings.TrimRight(p.URL, "/") + "/api/v1/links?" + q.Encode()
	if _, err := p.request(ctx, t, http.MethodDelete, u, nil, "", "unlink", http.StatusNotFound); err != nil {
		log.Warn("rag unlink skipped", "from", from.Path, "to", to.Collection+"/"+to.Path, "err", err)
	}
}
