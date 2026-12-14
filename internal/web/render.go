// Package web holds the spec web UI's rendering helpers and vendored assets.
// The HTTP handler that composes Store/Config/git stays in the root command
// package.
package web

import (
	"embed"
	"fmt"
	"html"
	"net/http"
	"strings"

	"github.com/blindly/spec/internal/git"
	"github.com/blindly/spec/internal/spec"
)

//go:embed assets/easymde assets/fontawesome assets/water assets/marked
var assetsFS embed.FS

// AssetsFS exposes the vendored web assets for HTTP serving.
func AssetsFS() embed.FS { return assetsFS }

// Page renders the app chrome around a rendered body.
func Page(w http.ResponseWriter, title, body, projName, version string, hue int) {
	accent := fmt.Sprintf("hsl(%d,65%%,45%%)", hue)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<html><head><title>%s · %s</title>
<link rel="stylesheet" href="/assets/water/water.min.css">
<style>nav a{margin-right:1em}textarea{font-family:monospace}
nav{border-bottom:4px solid %s;padding-bottom:.5em}
.proj{display:inline-block;background:%s;color:#fff;padding:.15em .6em;border-radius:4px;margin-right:1em;font-weight:bold}
.board{display:flex;gap:1em;align-items:flex-start;overflow-x:auto}
.col{flex:1 1 0;min-width:12em}
.col h2{font-size:1em;border-bottom:2px solid %s;padding-bottom:.3em}
.col .count{font-weight:normal;color:var(--text-muted,#777);font-size:.85em}
.card{border:1px solid var(--border,#444);border-radius:6px;padding:.5em .7em;margin-bottom:.6em}
.card .title{margin:.2em 0}
.card .type{font-size:.8em;color:var(--text-muted,#777)}
.inbox td{vertical-align:middle}
.inbox form{display:inline;margin:0}
.inbox select,.inbox button{padding:.2em .5em;margin:0 .2em}
.badge{display:inline-block;font-size:.8em;padding:.05em .5em;border-radius:3px;border:1px solid %s}
.muted{color:var(--text-muted,#777)}
.badge.stale{border-color:#c80;color:#c80}
.stale-note{border-left:4px solid #c80;padding:.2em 1em;margin:1em 0}
footer{margin-top:2em;font-size:.85em;color:var(--text-muted,#777)}</style></head><body>
<nav><span class="proj">%s</span><a href="/">inbox</a><a href="/board">board</a><a href="/system">system</a><a href="/new">new spec</a><a href="/readme">readme</a><a href="/agents">agents</a><a href="/help">help</a></nav>%s
<footer>spec %s</footer></body></html>`,
		html.EscapeString(projName), html.EscapeString(title), accent, accent,
		accent, accent, html.EscapeString(projName), body, html.EscapeString(version))
}

// DocPage renders a repo document (README, AGENTS.md). The page heading is
// only added when the document doesn't open with its own "# " heading, so it
// isn't shown twice; caption, if set, is a small note above the document.
func DocPage(title, caption, doc string) string {
	var b strings.Builder
	first := strings.TrimSpace(doc)
	if i := strings.IndexByte(first, '\n'); i >= 0 {
		first = first[:i]
	}
	if !strings.HasPrefix(first, "# ") {
		b.WriteString("<h1>" + html.EscapeString(title) + "</h1>")
	}
	if caption != "" {
		b.WriteString(`<p class="muted">` + html.EscapeString(caption) + `</p>`)
	}
	b.WriteString(MDBlock(doc))
	return b.String()
}

// PromoteForm is an idea's promote control: a type select preselected to the
// suggested type (or a "type…" placeholder) and a promote button.
func PromoteForm(s spec.Spec, token string) string {
	var b strings.Builder
	id := html.EscapeString(s.ID())
	suggested := spec.MetaGet(s.Meta, "suggested_type", "")
	fmt.Fprintf(&b, `<form method="post" action="/promote/%s"><input type="hidden" name="token" value="%s"><select name="type" required>`, id, token)
	if suggested == "" {
		b.WriteString(`<option value="" selected disabled>type…</option>`)
	}
	for _, t := range []string{"project", "feature", "task", "adr"} {
		sel := ""
		if t == suggested {
			sel = " selected"
		}
		fmt.Fprintf(&b, `<option%s>%s</option>`, sel, t)
	}
	b.WriteString(`</select><button>promote</button></form>`)
	return b.String()
}

// SuggestedBadge is the suggested-type badge for an idea ("" if none).
func SuggestedBadge(s spec.Spec) string {
	t := spec.MetaGet(s.Meta, "suggested_type", "")
	if t == "" {
		return ""
	}
	return fmt.Sprintf(`<span class="badge" title="%s">%s</span>`,
		html.EscapeString(spec.MetaGet(s.Meta, "suggested_reason", "")), html.EscapeString(t))
}

// SplitLeadingH1 returns the text of a markdown body's opening "# " heading
// and the body without it; heading is "" if the body doesn't start with one.
func SplitLeadingH1(body string) (heading, rest string) {
	trimmed := strings.TrimLeft(body, "\n")
	line, after, _ := strings.Cut(trimmed, "\n")
	if !strings.HasPrefix(line, "# ") {
		return "", body
	}
	return strings.TrimSpace(line[2:]), after
}

// DriftNotice is the "may be stale" notice on a spec's page.
func DriftNotice(d *git.Info) string {
	var b strings.Builder
	b.WriteString(`<div class="stale-note"><p><span class="badge stale">may be stale</span> Code this spec covers changed since it was last updated: `)
	var files []string
	for _, f := range d.Files {
		files = append(files, "<code>"+html.EscapeString(f)+"</code>")
	}
	b.WriteString(strings.Join(files, ", ") + `</p><ul>`)
	for _, c := range d.Commits {
		fmt.Fprintf(&b, `<li><code>%s</code> %s <span class="muted">%s</span></li>`,
			html.EscapeString(c.SHA[:7]), html.EscapeString(c.Subject), html.EscapeString(c.Date))
	}
	if len(d.Uncommitted) > 0 {
		b.WriteString(`<li>uncommitted changes</li>`)
	}
	fmt.Fprintf(&b, `</ul><p class="muted">Update the spec if it's out of date, or mark it accurate: <code>spec verified %s</code> · agent check: <code>spec drift --review %s</code></p></div>`,
		html.EscapeString(d.Spec.ID()), html.EscapeString(d.Spec.ID()))
	return b.String()
}

// MDBlock renders markdown client-side via vendored marked.js. The raw
// markdown goes in a <script type="text/markdown"> block; </script is
// escaped so it can't terminate the tag early.
func MDBlock(markdown string) string {
	src := strings.ReplaceAll(markdown, "</script", `<\/script`)
	return `<div id="md" class="markdown"></div>
<script type="text/markdown" id="md-src">` + src + `</script>
<script src="/assets/marked/marked.min.js"></script>
<script>document.getElementById('md').innerHTML=marked.parse(document.getElementById('md-src').textContent)</script>`
}

// RepoNameFromURL extracts a repo name from a git remote URL:
// git@host:org/name.git, https://host/org/name, and /path/name.git all give
// "name".
func RepoNameFromURL(u string) string {
	u = strings.TrimSuffix(strings.TrimRight(u, "/"), ".git")
	if i := strings.LastIndexAny(u, "/:\\"); i >= 0 {
		u = u[i+1:]
	}
	return u
}
