package web

import (
	"net/http"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// NewWithPostPage is New plus POST /_test/post, a page that exists only to
// exercise the CSRF guard and the resend after a session ends.
func NewWithPostPage(o Options) http.Handler {
	return build(o, registerSpecs, func(page pageRegistrar) {
		page("POST /_test/post", func(_ *handler, _ sdd.Principal, w http.ResponseWriter, _ *http.Request) error {
			_, _ = w.Write([]byte("posted"))
			return nil
		})
		// POST /_test/seen answers what the handler sees of the resend field.
		page("POST /_test/seen", func(_ *handler, _ sdd.Principal, w http.ResponseWriter, r *http.Request) error {
			_, _ = w.Write([]byte("seen:" + r.PostFormValue("_resend") + r.FormValue("_resend") + r.Header.Get("X")))
			return nil
		})
		// POST /_test/tenant answers the tenant of the principal.
		page("POST /_test/tenant", func(_ *handler, p sdd.Principal, w http.ResponseWriter, _ *http.Request) error {
			_, _ = w.Write([]byte(p.TenantID))
			return nil
		})
		// POST /_test/redirect redirects to a spec page.
		page("POST /_test/redirect", func(_ *handler, _ sdd.Principal, w http.ResponseWriter, r *http.Request) error {
			http.Redirect(w, r, "/specs/alpha", http.StatusSeeOther)
			return nil
		})
		// POST /_test/echo answers the exact bytes of the form field body_json.
		page("POST /_test/echo", func(_ *handler, _ sdd.Principal, w http.ResponseWriter, r *http.Request) error {
			_, _ = w.Write([]byte(r.PostFormValue("body_json")))
			return nil
		})
	})
}

// Back exposes back for tests.
var Back = back
