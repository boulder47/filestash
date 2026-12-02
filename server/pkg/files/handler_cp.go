package files

import (
	"encoding/json"
	"net/http"
	"strings"

	. "github.com/mickael-kerjean/filestash/server/pkg/core"
	. "github.com/mickael-kerjean/filestash/server/pkg/kernel"
	. "github.com/mickael-kerjean/filestash/server/pkg/utils"

	"github.com/mickael-kerjean/filestash/server/pkg/env"
	"github.com/mickael-kerjean/filestash/server/pkg/journal"
	"github.com/mickael-kerjean/filestash/server/pkg/permissions"
)

// copyMaxDepth bounds the recursion so a pathological tree (e.g. a cyclic
// symlink exposed over SMB) can never spin forever.
const copyMaxDepth = 64

// FileCp copies `from` to `to`. Unlike mv it never mutates the source, and it
// supports copying across two different connections: when a `to_session` token
// is supplied (an encrypted connection token minted by this server), the
// destination is resolved against that connection's backend and chroot instead
// of the current one. Without it, the copy stays within the active connection.
//
// This is the OPS-2 "cross-connection copy/move" primitive. The copy engine
// (copyTree) is backend-agnostic, so the same code path serves same-backend and
// cross-backend copies.
func FileCp(ctx *App, res http.ResponseWriter, req *http.Request) {
	if permissions.CanEdit(ctx) == false {
		Log.Debug("cp::permission 'permission denied'")
		SendErrorResult(res, NewError("Permission denied", 403))
		return
	}

	from, err := PathBuilder(ctx, req.URL.Query().Get("from"))
	if err != nil {
		Log.Debug("cp::path::from '%s'", err.Error())
		SendErrorResult(res, err)
		return
	}

	// Resolve the destination backend + chroot. Default: the active
	// connection. With a `to_session` token: a second connection, decrypted
	// and re-opened here so cross-connection copies never trust a path alone.
	dstCtx := ctx
	dstBackend := ctx.Backend
	sameConnection := true
	if tok := req.URL.Query().Get("to_session"); tok != "" {
		destSession, derr := decodeConnection(tok)
		if derr != nil {
			Log.Debug("cp::to_session '%s'", derr.Error())
			SendErrorResult(res, ErrNotAuthorized)
			return
		}
		dstCtx = &App{
			Session:       destSession,
			Share:         ctx.Share,
			Context:       ctx.Context,
			Authorization: tok,
			Languages:     ctx.Languages,
		}
		b, berr := NewBackend(dstCtx, destSession)
		if berr != nil {
			Log.Debug("cp::to_backend '%s'", berr.Error())
			SendErrorResult(res, berr)
			return
		}
		dstCtx.Backend = b
		dstBackend = b
		sameConnection = false
		if permissions.CanEdit(dstCtx) == false {
			Log.Debug("cp::permission 'destination permission denied'")
			SendErrorResult(res, NewError("Permission denied", 403))
			return
		}
	}

	to, err := PathBuilder(dstCtx, req.URL.Query().Get("to"))
	if err != nil {
		Log.Debug("cp::path::to '%s'", err.Error())
		SendErrorResult(res, err)
		return
	}
	if from == "" || to == "" {
		Log.Debug("cp::params 'missing path parameter'")
		SendErrorResult(res, NewError("missing path parameter", 400))
		return
	}
	// Mirror the directory convention: a trailing slash on `from` means "copy a
	// folder", so the destination must be a folder too.
	if strings.HasSuffix(from, "/") && strings.HasSuffix(to, "/") == false {
		to += "/"
	}
	// Guard against copying a folder into itself (only possible same-backend).
	if sameConnection && strings.HasSuffix(from, "/") &&
		strings.HasPrefix(EnforceDirectory(to), EnforceDirectory(from)) {
		Log.Debug("cp::loop 'cannot copy a folder into itself'")
		SendErrorResult(res, NewError("cannot copy a folder into itself", 400))
		return
	}

	op := journal.PublishFS(ctx, req, "cp", from, to)
	defer op.Close(res)

	// Read authorisation on the source, write authorisation on the
	// destination — each evaluated in its own connection's context.
	for _, auth := range Hooks.Get.AuthorisationMiddleware() {
		if err = auth.Cat(ctx, from); err != nil {
			Log.Info("cp::auth::src '%s'", err.Error())
			SendErrorResult(res, ErrNotAuthorized)
			return
		}
	}
	for _, auth := range Hooks.Get.AuthorisationMiddleware() {
		if err = auth.Save(dstCtx, to); err != nil {
			Log.Info("cp::auth::dst '%s'", err.Error())
			SendErrorResult(res, ErrNotAuthorized)
			return
		}
	}

	if err = copyTree(ctx.Backend, dstBackend, from, to, 0); err != nil {
		Log.Debug("cp::backend '%s'", err.Error())
		SendErrorResult(res, NewError(err.Error(), 403))
		return
	}
	SendSuccessResult(res, nil)
}

// copyTree recursively copies `from` (in src) to `to` (in dst). A trailing "/"
// marks a directory, matching the convention used across the file API. It is
// backend-agnostic: src and dst may be the same backend or two different ones.
func copyTree(src IBackend, dst IBackend, from string, to string, depth int) error {
	if depth > copyMaxDepth {
		return NewError("copy is too deeply nested", 400)
	}
	if strings.HasSuffix(from, "/") == false {
		reader, err := src.Cat(from)
		if err != nil {
			return err
		}
		defer reader.Close()
		return dst.Save(to, reader)
	}
	if err := dst.Mkdir(to); err != nil {
		return err
	}
	entries, err := src.Ls(from)
	if err != nil {
		return err
	}
	for i := range entries {
		name := entries[i].Name()
		childFrom := from + name
		childTo := to + name
		if entries[i].IsDir() {
			childFrom += "/"
			childTo += "/"
		}
		if err := copyTree(src, dst, childFrom, childTo, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// decodeConnection turns an encrypted connection token (as minted for the
// session cookie) back into its connection parameters. Decryption with the
// server's per-user key is what authorises the destination: a caller cannot
// forge a connection it was never granted.
func decodeConnection(tok string) (map[string]string, error) {
	conn := map[string]string{}
	str, err := DecryptString(env.SECRET_KEY_DERIVATE_FOR_USER, tok)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(str), &conn); err != nil {
		return nil, err
	}
	return conn, nil
}
