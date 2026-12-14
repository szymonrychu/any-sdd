package client_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/client"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func TestAddDecisionSendsCardOnlyWhenSet(t *testing.T) {
	var body string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":1}`))
	}))
	t.Cleanup(ts.Close)
	c, err := client.New(ts.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	in := sdd.DecisionInput{Question: "Which?", Options: []string{"a", "b"}, Recommended: -1, Chosen: -1}
	if _, err := c.AddDecision(context.Background(), sdd.Principal{}, "s", in); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "card") {
		t.Errorf("body without a card carries one: %s", body)
	}
	in.Card = 7
	if _, err := c.AddDecision(context.Background(), sdd.Principal{}, "s", in); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, `"card":7`) {
		t.Errorf("body = %s, want card 7", body)
	}
}
