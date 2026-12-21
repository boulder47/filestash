package plg_application_office_preview

import (
	"fmt"
	"os"

	. "github.com/mickael-kerjean/filestash/server/common"
)

// plugin_enable toggles the whole feature. It is OFF by default so the fork's
// behaviour is unchanged unless an admin opts in (set features.office_preview.enable
// or the OFFICE_PREVIEW_URL env var).
func plugin_enable() bool {
	return Config.Get("features.office_preview.enable").Schema(func(f *FormElement) *FormElement {
		if f == nil {
			f = &FormElement{}
		}
		f.Name = "enable"
		f.Type = "enable"
		// Target lists the ids of the fields that should appear once the
		// feature is enabled. The enable field itself MUST NOT set an Id.
		f.Target = []string{"office_preview_server", "office_preview_tls_skip_verify"}
		f.Description = "View Office (doc/xls/ppt), LibreOffice (odt/ods/odp) and Apple iWork (pages/numbers/key) documents by converting them to PDF on the fly with an external Gotenberg/LibreOffice server. View-only, ideal for read-only storage."
		f.Default = false
		if os.Getenv("OFFICE_PREVIEW_URL") != "" {
			f.Default = true
		}
		return f
	}).Bool()
}

// server_url is the base URL of a Gotenberg server (which wraps LibreOffice).
// Conversions are POSTed to <server_url>/forms/libreoffice/convert.
func server_url() string {
	return Config.Get("features.office_preview.server").Schema(func(f *FormElement) *FormElement {
		if f == nil {
			f = &FormElement{}
		}
		f.Id = "office_preview_server"
		f.Name = "server"
		f.Type = "text"
		f.Description = "Location of your Gotenberg server (https://gotenberg.dev). It wraps LibreOffice and exposes /forms/libreoffice/convert."
		f.Default = "http://gotenberg:3000"
		f.Placeholder = "Eg: http://gotenberg:3000"
		if u := os.Getenv("OFFICE_PREVIEW_URL"); u != "" {
			f.Default = u
			f.Placeholder = fmt.Sprintf("Default: '%s'", u)
		}
		return f
	}).String()
}

// tls_skip_verify lets the admin talk to a Gotenberg server that terminates TLS
// with a self-signed certificate. Off by default.
func tls_skip_verify() bool {
	return Config.Get("features.office_preview.tls_skip_verify").Schema(func(f *FormElement) *FormElement {
		if f == nil {
			f = &FormElement{}
		}
		f.Id = "office_preview_tls_skip_verify"
		f.Name = "tls_skip_verify"
		f.Type = "boolean"
		f.Description = "Skip TLS certificate verification when the conversion server uses a self-signed certificate. Leave off unless you know you need it."
		f.Default = false
		return f
	}).Bool()
}
