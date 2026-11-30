package statuspage

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"

	// Embed the IANA timezone database so time.LoadLocation works in minimal
	// container images that don't ship /usr/share/zoneinfo.
	_ "time/tzdata"
)

//go:embed templates/*.html
var templateFiles embed.FS

//go:embed static/style.css
var stylesheet []byte

type ErrorView struct {
	StatusCode         int
	Title              string
	Description        string
	LogoURL            string
	PrimaryColor       string
	Heading            string
	Message            string
	PoweredBy          string
	UpdatedLabel       string
	UpdatedAtISO       string
	AutoRefreshSeconds int
	Styles             template.CSS
}

type templateSet struct {
	status    *template.Template
	errorPage *template.Template
	styles    template.CSS
}

func loadTemplates() (*templateSet, error) {
	status, err := template.ParseFS(templateFiles, "templates/layout.html", "templates/status.html")
	if err != nil {
		return nil, fmt.Errorf("parse status page templates: %w", err)
	}
	errorPage, err := template.ParseFS(templateFiles, "templates/layout.html", "templates/error.html")
	if err != nil {
		return nil, fmt.Errorf("parse status page error templates: %w", err)
	}
	return &templateSet{
		status:    status,
		errorPage: errorPage,
		styles:    template.CSS(string(stylesheet)), // #nosec G203 -- styles are build-time embedded, not user input.
	}, nil
}

func (t *templateSet) renderStatus(page *PageView) ([]byte, error) {
	view := *page
	view.Styles = t.styles
	var buffer bytes.Buffer
	if err := t.status.ExecuteTemplate(&buffer, "layout", &view); err != nil {
		return nil, fmt.Errorf("render status page: %w", err)
	}
	return buffer.Bytes(), nil
}

func (t *templateSet) renderError(view ErrorView) ([]byte, error) {
	view.Styles = t.styles
	var buffer bytes.Buffer
	if err := t.errorPage.ExecuteTemplate(&buffer, "layout", view); err != nil {
		return nil, fmt.Errorf("render status page error: %w", err)
	}
	return buffer.Bytes(), nil
}
