package admin

// Asset replacement endpoint: POST /admin/api/v1/assets/{id}/replace
// (multipart file) — same ID, relations keep working, old content
// stays as a version.

import (
	"net/http"

	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// apiReplaceAsset replaces the content of an existing asset.
func apiReplaceAsset(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		// Replacement limit: 64 MiB like the upload.
		r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Upload zu groß oder ungültig.", nil)
			return
		}
		defer func() { _ = r.MultipartForm.RemoveAll() }()
		file, header, err := r.FormFile("file")
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "bad_request", "Feld file fehlt.", nil)
			return
		}
		defer func() { _ = file.Close() }()
		updated, err := state.Assets.ReplaceFile(r.Context(), access, userID, id, header.Filename, file)
		if err != nil {
			respondError(w, r, err)
			return
		}
		followVideoProbe(r.Context(), state, true, id)
		followVideoThumbnails(r.Context(), state, userID, id)
		followThumbnails(r.Context(), state, id)
		writeJSON(w, http.StatusOK, assetMap(updated))
	}
}
