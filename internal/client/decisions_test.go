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

func TestDecideAndReplacesSendOnlySetFields(t *testing.T) {
	var path, body string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		path, body = r.URL.Path, string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":4}`))
	}))
	t.Cleanup(ts.Close)
	c, err := client.New(ts.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	one := 1
	for _, tc := range []struct {
		name string
		in   sdd.DecideInput
		want string
	}{
		{"choose", sdd.DecideInput{Chosen: &one, Note: "n"}, `{"chosen":1,"note":"n"}`},
		{"replace", sdd.DecideInput{ReplacedBy: 9}, `{"replaced_by":9}`},
		{"withdraw", sdd.DecideInput{Withdraw: true}, `{"withdraw":true}`},
	} {
		if _, err := c.Decide(ctx, sdd.Principal{}, 4, tc.in); err != nil {
			t.Fatal(err)
		}
		if path != "/api/v1/decisions/4/decide" || strings.TrimSpace(body) != tc.want {
			t.Errorf("%s: %s %s, want %s", tc.name, path, body, tc.want)
		}
	}
	in := sdd.DecisionInput{Question: "Which?", Options: []string{"a", "b"}, Recommended: -1, Chosen: -1, Replaces: 11}
	if _, err := c.AddDecision(ctx, sdd.Principal{}, "s", in); err != nil || !strings.Contains(body, `"replaces":11`) {
		t.Errorf("replaces not sent: %v %s", err, body)
	}
}

func TestDecideSendsOnlyTheGivenAction(t *testing.T) {
	var body string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":4,"chosen":-1,"answer":"neither","info_request":"why?"}`))
	}))
	t.Cleanup(ts.Close)
	c, err := client.New(ts.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	one := 1
	if _, err := c.Decide(ctx, sdd.Principal{}, 4, sdd.DecideInput{Chosen: &one}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body, "answer") || strings.Contains(body, "ask") {
		t.Errorf("choose body = %s", body)
	}
	d, err := c.Decide(ctx, sdd.Principal{}, 4, sdd.DecideInput{Answer: "neither", Note: "details"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(body) != `{"answer":"neither","note":"details"}` || d.Answer != "neither" || d.InfoRequest != "why?" {
		t.Errorf("body = %s, decision = %+v", body, d)
	}
	if _, err := c.Decide(ctx, sdd.Principal{}, 4, sdd.DecideInput{Ask: "why?"}); err != nil || strings.TrimSpace(body) != `{"ask":"why?"}` {
		t.Errorf("ask body = %s, err %v", body, err)
	}
}

func TestDecisionTreeFieldsAreSentOnlyWhenSet(t *testing.T) {
	var body string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":4}`))
	}))
	t.Cleanup(ts.Close)
	c, err := client.New(ts.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	in := sdd.DecisionInput{Question: "Which?", Options: []string{"a", "b"}, Recommended: -1, Chosen: -1}
	zero := 0
	for _, tc := range []struct {
		name    string
		call    func() error
		absent  []string
		present []string
	}{
		{"plain add", func() error { _, err := c.AddDecision(ctx, sdd.Principal{}, "s", in); return err }, []string{"parent", "parent_option"}, nil},
		{"plain choose", func() error { _, err := c.Decide(ctx, sdd.Principal{}, 4, sdd.DecideInput{Chosen: &zero}); return err }, []string{"options"}, nil},
		{"follow-up", func() error {
			f := in
			f.Parent, f.ParentOption = 3, 2
			_, err := c.AddDecision(ctx, sdd.Principal{}, "s", f)
			return err
		}, nil, []string{`"parent":3`, `"parent_option":2`}},
		{"option edit", func() error {
			_, err := c.Decide(ctx, sdd.Principal{}, 4, sdd.DecideInput{Options: []sdd.OptionEdit{{ID: 1, Text: "a"}, {Text: "c"}}})
			return err
		}, nil, []string{`"options":[{"id":1,"text":"a"},{"text":"c"}]`}},
	} {
		if err := tc.call(); err != nil {
			t.Fatal(err)
		}
		for _, k := range tc.absent {
			if strings.Contains(body, `"`+k+`"`) {
				t.Errorf("%s: body carries %s: %s", tc.name, k, body)
			}
		}
		for _, w := range tc.present {
			if !strings.Contains(body, w) {
				t.Errorf("%s: body %s lacks %s", tc.name, body, w)
			}
		}
	}
}
