package tenancyfeed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/szymonrychu/any-sdd/internal/config"
)

const maxBody = 1 << 20

type Options struct {
	URL       string
	TokenFile string
	Every     time.Duration
	Stale     time.Duration
	Groups    []string
	Reserved  []string
	Declared  []string
	Client    *http.Client
	Now       func() time.Time
	Apply     func([]config.TenantConfig)
	Log       *slog.Logger
}

type Follower struct {
	o      Options
	lastOK time.Time
}

func New(o Options) *Follower {
	if o.Client == nil {
		o.Client = &http.Client{Timeout: 10 * time.Second}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	return &Follower{o: o, lastOK: o.Now()}
}

func (f *Follower) Run(ctx context.Context) {
	tick := time.NewTicker(f.o.Every)
	defer tick.Stop()
	for {
		if err := f.Poll(ctx); err != nil && ctx.Err() == nil {
			f.o.Log.Warn("projects feed poll failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (f *Follower) Poll(ctx context.Context) error {
	ids, err := f.fetch(ctx)
	if err != nil {
		if f.o.Now().Sub(f.lastOK) > f.o.Stale {
			f.o.Apply(nil)
		}
		return err
	}
	f.lastOK = f.o.Now()
	var out []config.TenantConfig
	for _, id := range ids {
		if slices.Contains(f.o.Declared, id) || slices.Contains(f.o.Reserved, id) || config.CheckTenant(id) != nil {
			continue
		}
		out = append(out, config.TenantConfig{Name: id, Groups: slices.Clone(f.o.Groups)})
	}
	f.o.Apply(out)
	return nil
}

func (f *Follower) fetch(ctx context.Context) ([]string, error) {
	tok, err := os.ReadFile(f.o.TokenFile)
	if err != nil {
		return nil, fmt.Errorf("read token: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.o.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(tok)))
	resp, err := f.o.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("feed answered %d", resp.StatusCode)
	}
	var feed struct {
		Projects map[string]json.RawMessage `json:"projects"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&feed); err != nil {
		return nil, fmt.Errorf("decode feed: %w", err)
	}
	if feed.Projects == nil {
		return nil, errors.New("feed has no projects key")
	}
	return slices.Sorted(maps.Keys(feed.Projects)), nil
}
