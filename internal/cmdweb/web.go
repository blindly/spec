package cmdweb

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"html"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/blindly/spec/internal/agent"
	"github.com/blindly/spec/internal/buildinfo"
	"github.com/blindly/spec/internal/cmddoc"
	"github.com/blindly/spec/internal/cmdreview"
	"github.com/blindly/spec/internal/cmdspec"
	"github.com/blindly/spec/internal/config"
	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/repo"
	"github.com/blindly/spec/internal/spec"
	"github.com/blindly/spec/internal/web"
)

const webAuthUsername = "spec"

type webSecrets struct {
	csrfToken    string
	authPassword string
}

func randomHex(r io.Reader, size int) (string, error) {
	b := make([]byte, size)
	if _, err := io.ReadFull(r, b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func newWebSecrets(r io.Reader) (webSecrets, error) {
	csrf, err := randomHex(r, 16)
	if err != nil {
		return webSecrets{}, fmt.Errorf("generate CSRF token: %w", err)
	}
	auth, err := randomHex(r, 16)
	if err != nil {
		return webSecrets{}, fmt.Errorf("generate web auth password: %w", err)
	}
	if csrf == auth {
		return webSecrets{}, errors.New("generated identical CSRF and auth tokens")
	}
	return webSecrets{csrfToken: csrf, authPassword: auth}, nil
}

func requireWebAuth(next http.Handler, password string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		userOK := subtle.ConstantTimeCompare([]byte(user), []byte(webAuthUsername))
		passOK := subtle.ConstantTimeCompare([]byte(pass), []byte(password))
		if !ok || userOK != 1 || passOK != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="spec"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// projectIdent returns the repo's display name (see projectName) plus a
// stable accent hue derived from it, so different repos get different color
// schemes.
func projectIdent(st spec.Store, remoteName string) (string, int) {
	name := projectName(st, remoteName)
	h := fnv.New32a()
	h.Write([]byte(name))
	return name, int(h.Sum32() % 360)
}

// projectName picks the name shown in the web UI (FEAT-014): an explicit
// project_name fact, then the project spec's title, then the git remote's
// repo name, and only then the folder name (which depends on where the repo
// was cloned).
func projectName(st spec.Store, remoteName string) string {
	if v := repo.FactsMap(repo.LoadFacts(st.Root))["project_name"]; v != "" {
		return v
	}
	for _, s := range st.Specs() {
		if s.Type() == "project" && !s.Archived {
			return s.Title()
		}
	}
	if remoteName != "" {
		return remoteName
	}
	return filepath.Base(st.Root)
}

// remoteRepoName reads remote.origin.url and returns its repo name:
// git@host:org/name.git, https://host/org/name, and /path/name.git all give
// "name". "" without git or a remote.
func remoteRepoName(root string) string {
	out, err := git.Run(root, "config", "--get", "remote.origin.url")
	if err != nil {
		return ""
	}
	return repoNameFromURL(strings.TrimSpace(string(out)))
}

func repoNameFromURL(u string) string { return web.RepoNameFromURL(u) }

func page(w http.ResponseWriter, title, body, projName string, hue int) {
	web.Page(w, title, body, projName, buildinfo.Version, hue)
}

func docPage(title, caption, doc string) string { return web.DocPage(title, caption, doc) }

func promoteForm(s spec.Spec, token string) string { return web.PromoteForm(s, token) }

func suggestedBadge(s spec.Spec) string { return web.SuggestedBadge(s) }

func splitLeadingH1(body string) (heading, rest string) { return web.SplitLeadingH1(body) }

func driftHTML(d *git.Info) string { return web.DriftNotice(d) }

func mdBlock(markdown string) string { return web.MDBlock(markdown) }

// webHandler builds the mux; extracted from cmdWeb so tests can use httptest.
func webHandler(st spec.Store, cfg config.Config, secrets webSecrets) http.Handler {
	token := secrets.csrfToken
	statuses := cfg.Statuses
	var writeMu sync.Mutex
	var gits git.Cache                // git state reused across requests until the repo changes
	remote := remoteRepoName(st.Root) // read once: remotes rarely change

	// resolve branding per request so a new project_name fact or project
	// spec updates the badge without a restart
	render := func(w http.ResponseWriter, title, body string) {
		name, hue := projectIdent(st, remote)
		page(w, title, body, name, hue)
	}

	checkToken := func(r *http.Request) bool {
		return r.FormValue("token") == token
	}

	mux := http.NewServeMux()
	mux.Handle("/assets/", http.FileServerFS(web.AssetsFS()))

	// inbox (landing page): untyped ideas as a list, newest first
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		showDiscarded := r.URL.Query().Get("all") == "1"
		var ideas []spec.Spec
		discarded := 0
		for _, s := range st.Specs() {
			if !s.IsIdea() || s.Archived {
				continue
			}
			if s.Status() == repo.IdeaDiscarded && !showDiscarded {
				discarded++
				continue
			}
			ideas = append(ideas, s)
		}
		sort.SliceStable(ideas, func(i, j int) bool {
			ci, cj := spec.MetaGet(ideas[i].Meta, "created", ""), spec.MetaGet(ideas[j].Meta, "created", "")
			if ci != cj {
				return ci > cj
			}
			return ideas[i].ID() > ideas[j].ID()
		})
		var b strings.Builder
		fmt.Fprintf(&b, `<h1>Inbox</h1>
<form method="post" action="/idea"><input type="hidden" name="token" value="%s">
<p><input name="title" placeholder="Capture an idea — just a title, decide the type later" size="60" required autofocus> <button>Add</button></p></form>`, token)
		if len(ideas) == 0 && discarded == 0 {
			b.WriteString(`<p>Inbox empty — capture an idea above, or go to the <a href="/board">board</a>.</p>`)
		} else if len(ideas) > 0 {
			b.WriteString(`<table class="inbox"><thead><tr><th>id</th><th>idea</th><th>status</th><th>suggested</th><th>created</th><th></th></tr></thead><tbody>`)
			for _, s := range ideas {
				id := html.EscapeString(s.ID())
				status := html.EscapeString(s.Status())
				if s.IsDeferred() {
					status += ` <span class="badge">deferred</span>`
				}
				fmt.Fprintf(&b, `<tr><td><a href="/spec/%s">%s</a></td><td>%s</td><td>%s</td><td>%s</td><td class="muted">%s</td><td>`,
					id, id, html.EscapeString(s.Title()), status, suggestedBadge(s),
					html.EscapeString(spec.MetaGet(s.Meta, "created", "")))
				if s.Status() != repo.IdeaDiscarded {
					b.WriteString(promoteForm(s, token))
					fmt.Fprintf(&b, `
<form method="post" action="/discard/%s"><input type="hidden" name="token" value="%s"><button>discard</button></form>`, id, token)
				}
				b.WriteString(`</td></tr>`)
			}
			b.WriteString(`</tbody></table>`)
		}
		switch {
		case discarded > 0:
			fmt.Fprintf(&b, `<p class="toggle muted">%d discarded — <a href="/?all=1">show</a></p>`, discarded)
		case showDiscarded:
			b.WriteString(`<p class="toggle muted"><a href="/">hide discarded</a></p>`)
		}
		render(w, "inbox", b.String())
	})

	// postOnly guards inbox write endpoints: POST with a valid form token.
	postOnly := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method != http.MethodPost || !checkToken(r) {
			http.Error(w, "bad token", http.StatusForbidden)
			return false
		}
		return true
	}

	mux.HandleFunc("/idea", func(w http.ResponseWriter, r *http.Request) {
		if !postOnly(w, r) {
			return
		}
		title := strings.TrimSpace(r.FormValue("title"))
		if title == "" {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		writeMu.Lock()
		_, err := st.Create("idea", title, repo.TemplateFor("idea", title), nil)
		writeMu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	mux.HandleFunc("/promote/", func(w http.ResponseWriter, r *http.Request) {
		if !postOnly(w, r) {
			return
		}
		writeMu.Lock()
		ns, err := cmdspec.PromoteIdea(st, strings.TrimPrefix(r.URL.Path, "/promote/"), r.FormValue("type"), false)
		writeMu.Unlock()
		if err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			render(w, "error", `<p style="color:red">`+html.EscapeString(err.Error())+`</p><p><a href="/">back to inbox</a></p>`)
			return
		}
		http.Redirect(w, r, "/edit/"+ns.ID(), http.StatusSeeOther)
	})

	mux.HandleFunc("/discard/", func(w http.ResponseWriter, r *http.Request) {
		if !postOnly(w, r) {
			return
		}
		writeMu.Lock()
		err := cmdspec.DiscardIdea(st, strings.TrimPrefix(r.URL.Path, "/discard/"))
		writeMu.Unlock()
		if err != nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadRequest)
			render(w, "error", `<p style="color:red">`+html.EscapeString(err.Error())+`</p><p><a href="/">back to inbox</a></p>`)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	// system: specs that describe the system today (implemented features and
	// projects, accepted ADRs, imported docs), grouped by type — the living
	// documentation, kept separate from work in progress on the board
	mux.HandleFunc("/system", func(w http.ResponseWriter, r *http.Request) {
		groups := map[string][]spec.Spec{}
		var all []spec.Spec
		tasks := map[string]bool{}
		for _, s := range st.Specs() {
			if s.Type() == "task" {
				tasks[s.ID()] = true
			}
			if git.SystemSpec(cfg, s) {
				groups[s.Type()] = append(groups[s.Type()], s)
				all = append(all, s)
			}
		}
		var b strings.Builder
		b.WriteString(`<h1>System</h1>`)
		if len(all) == 0 {
			b.WriteString(`<p>Nothing in the system yet — specs appear here once implemented (ADRs once accepted).</p>`)
			render(w, "system", b.String())
			return
		}
		b.WriteString(`<p class="muted">What the system does today. These specs are kept current as the system changes; work in progress is on the <a href="/board">board</a>.</p>`)
		g := gits.Get(st.Root)
		dates := cmdreview.LastChanged(st, g, all)
		for _, sec := range []struct{ typ, title string }{
			{"project", "Project"}, {"feature", "Features"}, {"adr", "Decisions"}, {"imported", "Imported docs"},
		} {
			specs := groups[sec.typ]
			if len(specs) == 0 {
				continue
			}
			fmt.Fprintf(&b, `<h2>%s <span class="muted">%d</span></h2>
<table class="inbox"><thead><tr><th>id</th><th>title</th><th>last changed</th><th>depends on</th></tr></thead><tbody>`, sec.title, len(specs))
			for _, s := range specs {
				id := html.EscapeString(s.ID())
				var deps []string
				for _, d := range s.Field("depends_on") {
					if tasks[d] {
						continue
					}
					d = html.EscapeString(d)
					deps = append(deps, fmt.Sprintf(`<a href="/spec/%s">%s</a>`, d, d))
				}
				stale := ""
				if g != nil {
					if d := g.Drift(s); d != nil {
						stale = fmt.Sprintf(` <span class="badge stale" title="changed since last updated: %s">may be stale</span>`,
							html.EscapeString(strings.Join(d.Files, ", ")))
					}
				}
				fmt.Fprintf(&b, `<tr><td><a href="/spec/%s">%s</a></td><td>%s%s</td><td class="muted">%s</td><td>%s</td></tr>`,
					id, id, html.EscapeString(s.Title()), stale, html.EscapeString(dates[s.Path]), strings.Join(deps, ", "))
			}
			b.WriteString(`</tbody></table>`)
		}
		render(w, "system", b.String())
	})

	// archive: read-only list of archived specs (moved to specs/archive/)
	mux.HandleFunc("/archive", func(w http.ResponseWriter, r *http.Request) {
		var b strings.Builder
		b.WriteString(`<h1>Archive</h1>`)
		var rows []spec.Spec
		for _, s := range st.Specs() {
			if s.Archived {
				rows = append(rows, s)
			}
		}
		if len(rows) == 0 {
			b.WriteString(`<p>Nothing archived. Finished specs can be archived with <code>spec archive &lt;id&gt;</code>.</p>`)
			render(w, "archive", b.String())
			return
		}
		b.WriteString(`<p class="muted">Archived specs are kept for history and still searchable. Restore one with <code>spec unarchive &lt;id&gt;</code>.</p>
<table class="inbox"><thead><tr><th>id</th><th>title</th><th>type</th><th>status</th><th>archived</th></tr></thead><tbody>`)
		for _, s := range rows {
			id := html.EscapeString(s.ID())
			fmt.Fprintf(&b, `<tr><td><a href="/spec/%s">%s</a></td><td>%s</td><td>%s</td><td>%s</td><td class="muted">%s</td></tr>`,
				id, id, html.EscapeString(s.Title()), html.EscapeString(s.Type()), html.EscapeString(s.Status()),
				html.EscapeString(spec.MetaGet(s.Meta, "archived", "")))
		}
		b.WriteString(`</tbody></table><p><a href="/board">back to board</a></p>`)
		render(w, "archive", b.String())
	})

	mux.HandleFunc("/board", func(w http.ResponseWriter, r *http.Request) {
		// finished specs (done_statuses) are hidden unless ?all=1
		showAll := r.URL.Query().Get("all") == "1"
		// group specs by status, columns ordered by configured statuses. The
		// board is work in progress: specs that describe the current system
		// live in /system and archived ones in /archive. Ideas stay in the
		// inbox, except refined ones, which show first as "ready" (FEAT-013).
		// Deferred entries have their own column regardless of status.
		var specsAll, ready, deferred []spec.Spec
		archived, system := 0, 0
		for _, s := range st.Specs() {
			systemSpec := git.SystemSpec(cfg, s)
			if systemSpec {
				system++
			}
			switch {
			case s.Archived:
				archived++
			case s.IsDeferred():
				deferred = append(deferred, s)
			case systemSpec:
				// Non-deferred system specs appear only in /system.
			case s.IsCompletedTask():
				// Completed tasks are available through direct and history views.
			case s.IsIdea():
				if s.Status() == repo.IdeaRefined {
					ready = append(ready, s)
				}
			default:
				specsAll = append(specsAll, s)
			}
		}
		sort.SliceStable(ready, func(i, j int) bool {
			ci, cj := spec.MetaGet(ready[i].Meta, "created", ""), spec.MetaGet(ready[j].Meta, "created", "")
			if ci != cj {
				return ci > cj
			}
			return ready[i].ID() > ready[j].ID()
		})
		byStatus := map[string][]spec.Spec{}
		var extra []string // statuses present but not in cfg.Statuses
		for _, s := range specsAll {
			byStatus[s.Status()] = append(byStatus[s.Status()], s)
		}
		var cols []string
		hidden := 0
		inCfg := map[string]bool{}
		addCol := func(s string) {
			if len(byStatus[s]) == 0 {
				return
			}
			if cfg.IsDone(s) && !showAll {
				hidden += len(byStatus[s])
				return
			}
			cols = append(cols, s)
		}
		for _, s := range statuses {
			inCfg[s] = true
			addCol(s)
		}
		for s := range byStatus {
			if !inCfg[s] {
				extra = append(extra, s)
			}
		}
		sort.Strings(extra)
		for _, s := range extra {
			addCol(s)
		}

		footerLinks := ""
		if system > 0 {
			footerLinks = fmt.Sprintf(`<p class="toggle muted">%d spec(s) in the system — <a href="/system">view system</a></p>`, system)
		}
		if archived > 0 {
			footerLinks += fmt.Sprintf(`<p class="toggle muted">%d archived — <a href="/archive">view archive</a></p>`, archived)
		}
		var b strings.Builder
		b.WriteString(`<h1>Board</h1>`)
		if len(specsAll) == 0 && len(ready) == 0 && len(deferred) == 0 {
			b.WriteString(`<p>No work in progress — <a href="/new">create a spec</a>, or promote an idea from the <a href="/">inbox</a>.</p>` + footerLinks)
			render(w, "board", b.String())
			return
		}
		toggle := ""
		switch {
		case hidden > 0:
			toggle = fmt.Sprintf(`<p class="toggle">%d finished spec(s) hidden — <a href="%s?all=1">show</a></p>`, hidden, r.URL.Path)
		case showAll:
			toggle = fmt.Sprintf(`<p class="toggle"><a href="%s">hide finished</a></p>`, r.URL.Path)
		}
		toggle += footerLinks
		if len(cols) == 0 && len(ready) == 0 && len(deferred) == 0 {
			b.WriteString(`<p>Nothing in progress.</p>` + toggle)
			render(w, "board", b.String())
			return
		}
		b.WriteString(`<div class="board">`)
		if len(ready) > 0 {
			fmt.Fprintf(&b, `<div class="col"><h2>ready <span class="count">%d</span></h2>`, len(ready))
			for _, s := range ready {
				fmt.Fprintf(&b, `<div class="card"><a href="/spec/%s">%s</a> %s<div class="title">%s</div><div class="type">refined idea</div>%s</div>`,
					html.EscapeString(s.ID()), html.EscapeString(s.ID()), suggestedBadge(s),
					html.EscapeString(s.Title()), promoteForm(s, token))
			}
			b.WriteString("</div>")
		}
		for _, status := range cols {
			specs := byStatus[status]
			fmt.Fprintf(&b, `<div class="col"><h2>%s <span class="count">%d</span></h2>`,
				html.EscapeString(status), len(specs))
			for _, s := range specs {
				fmt.Fprintf(&b, `<div class="card"><a href="/spec/%s">%s</a><div class="title">%s</div><div class="type">%s</div></div>`,
					s.ID(), html.EscapeString(s.ID()), html.EscapeString(s.Title()),
					html.EscapeString(s.Type()))
			}
			b.WriteString("</div>")
		}
		if len(deferred) > 0 {
			fmt.Fprintf(&b, `<div class="col"><h2>Deferred <span class="count">%d</span></h2>`, len(deferred))
			for _, s := range deferred {
				id := html.EscapeString(s.ID())
				fmt.Fprintf(&b, `<div class="card"><a href="/spec/%s">%s</a><div class="title">%s</div><div class="type">%s · %s</div></div>`,
					id, id, html.EscapeString(s.Title()), html.EscapeString(s.Type()), html.EscapeString(s.Status()))
			}
			b.WriteString("</div>")
		}
		b.WriteString("</div>" + toggle)
		render(w, "board", b.String())
	})

	mux.HandleFunc("/new", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if !checkToken(r) {
				http.Error(w, "bad token", http.StatusForbidden)
				return
			}
			specType := r.FormValue("type")
			title := strings.TrimSpace(r.FormValue("title"))
			// typed specs only: ideas are captured from the inbox (FEAT-013)
			if !repo.SpecTypes[specType] || title == "" {
				render(w, "error", `<p>Invalid type or empty title. Ideas are added from the <a href="/">inbox</a>.</p>`)
				return
			}
			body, _, err := repo.SpecTemplate(st.Root, specType, title)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeMu.Lock()
			s, err := st.Create(specType, title, body, nil)
			writeMu.Unlock()
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/spec/"+s.ID(), http.StatusSeeOther)
			return
		}
		var b strings.Builder
		fmt.Fprintf(&b, `<h1>New spec</h1><form method="post">
<input type="hidden" name="token" value="%s">
<p><select name="type">`, token)
		// typed specs only; ideas go to the inbox (FEAT-013)
		for _, t := range []string{"project", "feature", "task", "adr"} {
			sel := ""
			if t == "feature" {
				sel = " selected"
			}
			fmt.Fprintf(&b, `<option value="%s"%s>%s</option>`, t, sel, t)
		}
		b.WriteString(`</select> <input name="title" placeholder="Title" size="50" required>
<button>Create</button></p></form>
<p class="muted">Not sure what it is yet? Add it to the <a href="/">inbox</a> as an idea, and promote it once you know. See <a href="/help">help</a> for choosing a type.</p>`)
		render(w, "new spec", b.String())
	})

	mux.HandleFunc("/spec/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/spec/")
		s := st.Get(id)
		if s == nil {
			http.NotFound(w, r)
			return
		}
		var b strings.Builder
		archivedNote := ""
		if s.Archived {
			archivedNote = fmt.Sprintf(` · <a href="/archive">archived</a> %s`, html.EscapeString(spec.MetaGet(s.Meta, "archived", "")))
		}
		// the body usually opens with "# <title>": show it once, in the page
		// heading (which also carries the id), not again above the body
		heading, body := splitLeadingH1(s.Body)
		if heading == "" {
			heading = s.Title()
		}
		fmt.Fprintf(&b, "<h1>%s — %s</h1><p>type: %s · status: %s%s · <a href=\"/edit/%s\">edit</a></p>",
			html.EscapeString(s.ID()), html.EscapeString(heading),
			html.EscapeString(s.Type()), html.EscapeString(s.Status()),
			archivedNote, s.ID())
		if g := gits.Get(st.Root); g != nil && git.SystemSpec(cfg, *s) {
			if d := g.Drift(*s); d != nil {
				b.WriteString(driftHTML(d))
			}
		}
		b.WriteString(mdBlock(body))
		render(w, s.ID(), b.String())
	})

	mux.HandleFunc("/readme", func(w http.ResponseWriter, r *http.Request) {
		readme := agent.ReadmeExcerpt(st.Root, 0)
		if readme == "" {
			render(w, "readme", "<h1>README</h1><p>No README found in repository root.</p>")
			return
		}
		render(w, "readme", docPage("README", "", readme))
	})

	mux.HandleFunc("/agents", func(w http.ResponseWriter, r *http.Request) {
		doc, name := agent.AgentsExcerpt(st.Root)
		if doc == "" {
			render(w, "agents", "<h1>Agent instructions</h1><p>No AGENTS.md or CLAUDE.md found in repository root.</p>")
			return
		}
		render(w, "agents", docPage(name, "from "+name, doc))
	})

	mux.HandleFunc("/help", func(w http.ResponseWriter, r *http.Request) {
		doc := cmddoc.HelpMarkdown + "\n## Defined facts\n\n"
		facts := repo.LoadFacts(st.Root)
		if len(facts) == 0 {
			doc += "No facts defined (`spec fact set <key> <value>`).\n"
		} else {
			for _, f := range facts {
				doc += fmt.Sprintf("- `{fact:%s}` — %s\n", f.Key, f.Value)
			}
		}
		render(w, "help", mdBlock(doc))
	})

	renderEdit := func(w http.ResponseWriter, s spec.Spec, errMsg string) {
		var b strings.Builder
		if errMsg != "" {
			fmt.Fprintf(&b, `<p style="color:red">%s</p>`, html.EscapeString(errMsg))
		}
		fmt.Fprintf(&b, `<h1>Edit %s — %s</h1>
<form method="post" action="/edit/%s"><input type="hidden" name="token" value="%s">
<p><label for="status">status</label> <select id="status" name="status">`, s.ID(), html.EscapeString(s.Title()), s.ID(), token)
		for _, status := range cfg.StatusesFor(s.Type()) {
			sel := ""
			if s.Status() == status {
				sel = " selected"
			}
			fmt.Fprintf(&b, `<option%s>%s</option>`, sel, status)
		}
		fmt.Fprintf(&b, `</select></p>
<p>type <strong>%s</strong> <small class="muted" title="the type sets the id prefix, directory, and required sections">(fixed — to change the type, create a new spec)</small></p>
<link rel="stylesheet" href="/assets/fontawesome/css/font-awesome.min.css">
<link rel="stylesheet" href="/assets/easymde/easymde.min.css">
<style>
.CodeMirror{background:#1e1e1e;color:#d4d4d4;border-color:#333}
.CodeMirror-cursor{border-left-color:#d4d4d4}
.CodeMirror-gutters{background:#1e1e1e;border-right-color:#333}
.CodeMirror-linenumber{color:#666}
.editor-toolbar{background:#2d2d2d;border-color:#333}
.editor-toolbar button{color:#d4d4d4!important}
.editor-toolbar button:hover,.editor-toolbar button.active{background:#3d3d3d;border-color:#555}
.editor-preview,.editor-preview-side{background:#1e1e1e;color:#d4d4d4}
.editor-preview *,.editor-preview-side *{color:#d4d4d4!important;background:transparent!important}
.editor-statusbar{color:#999}
.CodeMirror-selected{background:#334!important}
.cm-header,.cm-strong{color:#569cd6!important}
.cm-link,.cm-url{color:#4ec9b0!important}
.cm-quote,.cm-comment{color:#6a9955!important}
.CodeMirror-fullscreen,.editor-preview-fullscreen,.editor-preview-active,.editor-preview-active-side{background:#1e1e1e!important;color:#d4d4d4!important;border-color:#333}
.editor-preview-fullscreen *,.editor-preview-active *,.editor-preview-active-side *{color:#d4d4d4!important;background:transparent!important}
</style>
<textarea id="body-editor" name="body" rows="30">%s</textarea>
<p><button>Save</button> <a href="/spec/%s">cancel</a></p></form>
<script src="/assets/easymde/easymde.min.js"></script>
<script>new EasyMDE({element: document.getElementById('body-editor'),
autoDownloadFontAwesome: false, spellChecker: false, status: ['lines','words','cursor']});</script>`,
			html.EscapeString(s.Type()), html.EscapeString(s.Body), s.ID())
		render(w, "edit "+s.ID(), b.String())
	}

	mux.HandleFunc("/edit/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/edit/")
		s := st.Get(id)
		if s == nil {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodGet {
			renderEdit(w, *s, "")
			return
		}
		if r.Method != http.MethodPost || !checkToken(r) {
			http.Error(w, "bad token", http.StatusForbidden)
			return
		}
		// the type is fixed at creation (it sets id prefix and directory), so
		// any submitted "type" is ignored and the current one is kept
		status := r.FormValue("status")
		body := r.FormValue("body")
		if !cfg.ValidStatusFor(s.Type(), status) {
			renderEdit(w, *s, "invalid status")
			return
		}
		// section check: same required sections validate enforces
		updated := spec.Spec{Path: s.Path, Meta: s.Meta, Body: body}
		for _, sec := range repo.RequiredSectionsFor(st.Root, s.Type()) {
			found := false
			for _, have := range updated.Sections() {
				if strings.EqualFold(have, sec) {
					found = true
				}
			}
			if !found {
				renderEdit(w, updated, fmt.Sprintf("missing required section %q — not saved", sec))
				return
			}
		}
		meta := map[string][]string{}
		for k, v := range s.Meta {
			meta[k] = v
		}
		meta["status"] = []string{status}
		writeMu.Lock()
		err := spec.WriteFileAtomic(s.Path, []byte(spec.DumpFrontmatter(meta, body)), 0o644)
		writeMu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, "/spec/"+id, http.StatusSeeOther)
	})
	return requireWebAuth(mux, secrets.authPassword)
}

func CmdWeb(out, errOut io.Writer, host string, port int) error {
	st, err := repo.MustStore()
	if err != nil {
		return err
	}
	cfg := config.LoadConfig(st.Root)
	if err := cfg.ListError(); err != nil {
		return err
	}
	if port == 0 {
		port = cfg.WebPort
	}
	if host == "" {
		host = cfg.WebHost
	}
	secrets, err := newWebSecrets(rand.Reader)
	if err != nil {
		return err
	}
	addr := fmt.Sprintf("%s:%d", host, port)
	fmt.Fprintf(out, "Serving on http://%s:%d\nWeb auth: user %q, password %q\n", host, port, webAuthUsername, secrets.authPassword)
	return http.ListenAndServe(addr, webHandler(st, cfg, secrets))
}
