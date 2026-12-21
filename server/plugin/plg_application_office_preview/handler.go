package plg_application_office_preview

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	. "github.com/mickael-kerjean/filestash/server/common"
	"github.com/mickael-kerjean/filestash/server/middleware"
	"github.com/mickael-kerjean/filestash/server/pkg/permissions"

	"github.com/gorilla/mux"
)

// conversionTimeout caps how long we wait for the conversion server. Large
// presentations can take a while through LibreOffice.
const conversionTimeout = 120 * time.Second

// Overrides routes the supported document mime types to the generic "appframe"
// viewer, whose iframe loads our /api/office_preview/pdf endpoint. The browser
// then renders the returned application/pdf inline.
//
// This is registered only when the feature is enabled (see index.go), so when
// the feature is off these files keep their default behaviour (download).
var Overrides = `
    if (mime === "application/word" || mime === "application/msword" ||
        mime === "application/rtf" ||
        mime === "application/vnd.oasis.opendocument.text" ||
        mime === "application/vnd.oasis.opendocument.spreadsheet" ||
        mime === "application/vnd.oasis.opendocument.presentation" ||
        mime === "application/vnd.oasis.opendocument.graphics" ||
        mime === "application/excel" || mime === "application/vnd.ms-excel" ||
        mime === "application/powerpoint" || mime === "application/vnd.ms-powerpoint" ||
        mime === "application/vnd.apple.pages" ||
        mime === "application/vnd.apple.numbers" ||
        mime === "application/vnd.apple.keynote") {
        return ["appframe", {"endpoint": "/api/office_preview/pdf"}];
    }
`

// Routes registers the preview endpoint. It uses only SessionStart + LoggedInOnly
// (no SecureOrigin) because the request is an iframe navigation that carries no
// X-Requested-With header. The auth cookie is scoped to COOKIE_PATH (/api/), so
// the endpoint must live under /api/ to receive it.
var Routes = func(r *mux.Router) error {
	r.HandleFunc(
		WithBase("/api/office_preview/pdf"),
		middleware.NewMiddlewareChain(
			PreviewHandler,
			[]Middleware{middleware.SessionStart, middleware.LoggedInOnly},
		),
	).Methods("GET")
	return nil
}

func PreviewHandler(ctx *App, res http.ResponseWriter, req *http.Request) {
	if plugin_enable() == false {
		sendHTMLError(res, http.StatusNotFound, "Office preview is disabled")
		return
	}
	if permissions.CanRead(ctx) == false {
		sendHTMLError(res, http.StatusForbidden, "You don't have permission to view this file")
		return
	}
	server := strings.TrimRight(server_url(), "/")
	if server == "" {
		sendHTMLError(res, http.StatusServiceUnavailable, "The conversion server hasn't been configured")
		return
	}

	path, err := PathBuilder(ctx, req.URL.Query().Get("path"))
	if err != nil {
		sendHTMLError(res, http.StatusBadRequest, "Invalid path")
		return
	}
	for _, auth := range Hooks.Get.AuthorisationMiddleware() {
		if err := auth.Cat(ctx, path); err != nil {
			sendHTMLError(res, http.StatusForbidden, "Not authorised")
			return
		}
	}

	f, err := ctx.Backend.Cat(path)
	if err != nil {
		sendHTMLError(res, http.StatusNotFound, "Could not read the file")
		return
	}
	defer f.Close()

	pdf, cleanup, err := convertToPDF(server, filepath.Base(path), f)
	if err != nil {
		Log.Warning("[office_preview] conversion failed for %s: %s", path, err.Error())
		sendHTMLError(res, http.StatusBadGateway, "Could not convert this document for preview")
		return
	}
	defer cleanup()

	res.Header().Set("Content-Type", "application/pdf")
	res.Header().Set("Content-Disposition", fmt.Sprintf(
		`inline; filename="%s.pdf"`,
		strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
	))
	res.Header().Set("Cache-Control", "private, max-age=0")
	io.Copy(res, pdf)
}

// convertToPDF streams the given file to Gotenberg's LibreOffice route and
// returns a reader over the resulting PDF. The file is piped through so we never
// buffer the whole document in memory. The returned cleanup closes the response.
func convertToPDF(server, filename string, file io.Reader) (io.Reader, func(), error) {
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		part, err := mw.CreateFormFile("files", filename)
		if err != nil {
			pw.CloseWithError(err)
			return
		}
		if _, err := io.Copy(part, file); err != nil {
			pw.CloseWithError(err)
			return
		}
		pw.CloseWithError(mw.Close())
	}()

	ctx, cancel := context.WithTimeout(context.Background(), conversionTimeout)
	endpoint := server + "/forms/libreoffice/convert"
	if _, err := url.Parse(endpoint); err != nil {
		cancel()
		return nil, func() {}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint, pr)
	if err != nil {
		cancel()
		return nil, func() {}, err
	}
	httpReq.Header.Set("Content-Type", mw.FormDataContentType())

	client := HTTPClient()
	if tls_skip_verify() {
		client.Transport = &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		}
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		cancel()
		return nil, func() {}, err
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		resp.Body.Close()
		cancel()
		return nil, func() {}, fmt.Errorf("conversion server returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	cleanup := func() {
		resp.Body.Close()
		cancel()
	}
	return resp.Body, cleanup, nil
}

// sendHTMLError writes a minimal, readable message inside the viewer iframe
// instead of the default JSON error (which would show as raw text).
func sendHTMLError(res http.ResponseWriter, status int, message string) {
	res.Header().Set("Content-Type", "text/html; charset=utf-8")
	res.WriteHeader(status)
	res.Write([]byte(`<!DOCTYPE html><html><head><meta charset="utf-8"></head><body>` +
		`<p style="text-align:center;margin-top:50px;color:white;opacity:0.6;font-size:18px;font-family:monospace;">` +
		message + `</p>` +
		`<style>body{background:transparent;}</style></body></html>`))
}
