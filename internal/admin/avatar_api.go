package admin

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/TonkaGo/TonkaGoCore/internal/httpsec"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

func mountAvatarAPI(api chi.Router, state *service.AppState) {
	api.Put("/auth/me/avatar", apiWithCSRF(state, apiSetAvatar(state)))
	api.Delete("/auth/me/avatar", apiWithCSRF(state, apiDeleteAvatar(state)))
	api.Get("/users/{id}/avatar", apiGetAvatar(state))
}

// apiSetAvatar stores the request body as the picture of the caller.
func apiSetAvatar(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		upload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, service.MaxAvatarBytes))
		if err != nil {
			if tooLarge := (*http.MaxBytesError)(nil); errors.As(err, &tooLarge) {
				writeAPIError(w, r, http.StatusRequestEntityTooLarge, "too_large", "The picture is larger than 5 MB.", nil)
				return
			}
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Upload too large or invalid.", nil)
			return
		}
		hash, err := state.Avatars.Set(r.Context(), access, upload)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"avatar": hash})
	}
}

func apiDeleteAvatar(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		if err := state.Avatars.Delete(r.Context(), access); err != nil {
			respondError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func apiGetAvatar(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		image, err := state.Avatars.Get(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		httpsec.AssetHeaders(w.Header(), service.AvatarType, "", false)
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
		w.Header().Set("Cache-Control", "private, no-store")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(image))
	}
}
