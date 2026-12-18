// Command example runs a web page that renders BBCode typed into a form.
package main

import (
	"bytes"
	"errors"
	"flag"
	"html/template"
	"io"
	"log"
	"net/http"

	"pkg.termer.net/fast-bbcode"
)

const maxSource = 64 << 10

// These are shared by every request. The pools lease each one its own parser and renderers.
var (
	tags = bbcode.MustTagSet(bbcode.AllTagNames()...).
		// These need handlers that know about the site's users and media.
		MustWithout(bbcode.User, bbcode.Media, bbcode.Attach, bbcode.Gallery)
	parsers bbcode.ParserPool
	html    = bbcode.NewRendererPool(bbcode.Config[struct{}]{
		Handlers: bbcode.HTMLHandlers[struct{}]().MustHandle(tags),
	})
	preview = bbcode.NewRendererPool(bbcode.Config[struct{}]{
		Handlers:  bbcode.PlainTextHandlers[struct{}]().MustHandle(tags),
		LineBreak: " ",
		MaxLen:    140,
	})
)

var page = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>BBCode example</title>
    <link rel="stylesheet" href="/bbcode.css">
    <style>
        :root { color-scheme: light dark; }
        body { max-width: 50em; margin: 2em auto; padding: 0 1em; font-family: sans-serif; }
        textarea { box-sizing: border-box; width: 100%; }
        .source { white-space: pre-wrap; overflow-wrap: break-word; }
    </style>
</head>
<body>
    <form method="post" action="/">
        <textarea name="source" rows="16" aria-label="BBCode">
{{.Source}}</textarea>
        <button>Render</button>
    </form>
    <h2>Result</h2>
    <div class="bbcode">{{.HTML}}</div>
    <h2>Preview</h2>
    <p>{{.Preview}}{{if .Truncated}}…{{end}}</p>
    <h2>HTML</h2>
    <pre class="source">{{.HTML | printf "%s"}}</pre>
</body>
</html>
`))

type pageData struct {
	Source    string
	HTML      template.HTML
	Preview   string
	Truncated bool
}

const sample = `[b]Bold[/b], [i]italic[/i], [color=orange]orange[/color] and a [url=example.com]link[/url].
The butler [ispoiler]did [b]it[/b][/ispoiler].

[quote=Alice]Have you tried lists?[/quote]
[list]
[*]One
[*]Two
[/list]
[code=go]fmt.Println("[b]not bold[/b]")[/code]
[spoiler=Table][table]
[tr][th]Name[/th][th]Size[/th][/tr]
[tr][td]a.txt[/td][td]12[/td][/tr]
[/table][/spoiler]
An unclosed tag is left alone: [b]`

func render(source string) pageData {
	// Releasing the parser invalidates its documents, so a page with many comments would render them all before this.
	parser := parsers.Lease()
	defer parser.Release()

	doc := parser.Parse(source, tags)

	toHTML := html.Lease()
	defer toHTML.Release()
	toPreview := preview.Lease()
	defer toPreview.Release()
	return pageData{
		Source: source,
		// The HTML handlers escape their input, so this can be trusted.
		HTML:      template.HTML(toHTML.Append(nil, doc, struct{}{})),
		Preview:   string(toPreview.Append(nil, doc, struct{}{})),
		Truncated: toPreview.IsTruncated(),
	}
}

func handlePage(w http.ResponseWriter, r *http.Request) {
	source := sample
	if r.Method == http.MethodPost {
		// Form encoding can take up to 3 bytes for each byte of the source.
		r.Body = http.MaxBytesReader(w, r.Body, 3*maxSource+1024)
		if err := r.ParseForm(); err != nil {
			status := http.StatusBadRequest
			if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
				status = http.StatusRequestEntityTooLarge
			}
			http.Error(w, http.StatusText(status), status)
			return
		}
		source = r.PostForm.Get("source")
		if len(source) > maxSource {
			http.Error(w, "That's too long", http.StatusRequestEntityTooLarge)
			return
		}
	}

	var buf bytes.Buffer
	if err := page.Execute(&buf, render(source)); err != nil {
		log.Print(err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// A second line of defense, in case unsafe HTML ever gets through. Inline styles are needed for [color] and such.
	w.Header().Set("Content-Security-Policy",
		"default-src 'none'; style-src 'self' 'unsafe-inline'; img-src http: https:; form-action 'self'; base-uri 'none'")
	_, _ = buf.WriteTo(w)
}

func handleCSS(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	_, _ = io.WriteString(w, bbcode.CSS)
}

func main() {
	addr := flag.String("addr", "localhost:8080", "address to listen on")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", handlePage)
	mux.HandleFunc("POST /{$}", handlePage)
	mux.HandleFunc("GET /bbcode.css", handleCSS)

	log.Printf("Listening on http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
