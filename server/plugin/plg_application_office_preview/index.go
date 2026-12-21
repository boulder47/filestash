// Package plg_application_office_preview adds read-only, in-browser preview of
// Office, LibreOffice and Apple iWork documents by converting them to PDF on the
// fly with an external Gotenberg server (which wraps LibreOffice) and rendering
// the result in Filestash's built-in PDF viewer.
//
// It is view-only, which suits read-only storage (eg. a read-only SMB/NAS mount),
// and is the only built-in option that can preview Apple iWork files, since that
// relies on LibreOffice's import filters.
//
// The feature is OFF by default; enable it from Admin console > features, or by
// setting the OFFICE_PREVIEW_URL environment variable.
package plg_application_office_preview

import (
	. "github.com/mickael-kerjean/filestash/server/common"
)

func init() {
	Hooks.Register.Onload(func() {
		// Materialise the config fields so they show up in the admin console.
		server_url()
		tls_skip_verify()
		// Only hijack the document mime types when the feature is enabled, so a
		// disabled plugin leaves the default (download) behaviour untouched. This
		// mirrors how plg_editor_wopi registers its XDGOpen override.
		if plugin_enable() {
			Hooks.Register.XDGOpen(Overrides)
		}
	})
	Hooks.Register.HttpEndpoint(Routes)
}
