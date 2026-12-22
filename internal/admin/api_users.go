package admin

import (
	"net/http"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/service"
)

// --- users ---

// userDTO serializes the safe user fields for the administration.
func userDTO(user core.User) map[string]any {
	return map[string]any{
		"id":           user.ID,
		"username":     user.Username,
		"email":        user.Email,
		"display_name": user.DisplayName,
		"language":     user.Language,
		"is_admin":     user.IsAdmin,
		"active":       user.Active,
		"avatar":       user.AvatarHash,
		"last_login":   user.LastLoginAt,
		"created_at":   user.CreatedAt,
	}
}

// changedUserFields names the profile fields that differ.
func changedUserFields(before, after core.User) []string {
	changes := []string{}
	if before.Email != after.Email {
		changes = append(changes, "email")
	}
	if before.DisplayName != after.DisplayName {
		changes = append(changes, "display_name")
	}
	if before.Language != after.Language {
		changes = append(changes, "language")
	}
	if before.Active != after.Active {
		changes = append(changes, "active")
	}
	return changes
}

func apiListUsers(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		users, err := state.Users.List(r.Context(), access)
		if err != nil {
			respondError(w, r, err)
			return
		}
		rows := make([]map[string]any, 0, len(users))
		for _, user := range users {
			rows = append(rows, userDTO(user))
		}
		writeJSON(w, http.StatusOK, rows)
	}
}

func apiCreateUser(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		var request struct {
			Username    string `json:"username"`
			Email       string `json:"email"`
			DisplayName string `json:"display_name"`
			Password    string `json:"password"`
			Language    string `json:"language"`
			IsAdmin     bool   `json:"is_admin"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		user, err := state.Users.Create(r.Context(), access, request.Username, request.Email, request.DisplayName, request.Password, request.Language, request.IsAdmin)
		if err != nil {
			respondError(w, r, err)
			return
		}
		emitSecurityEvent(state, r, "security.user_create", access.UserID, map[string]any{
			"target_user_id": user.ID, "username": user.Username, "is_admin": user.IsAdmin,
		})
		writeJSON(w, http.StatusCreated, userDTO(user))
	}
}

func apiUpdateUser(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Email       string `json:"email"`
			DisplayName string `json:"display_name"`
			Language    string `json:"language"`
			Active      bool   `json:"active"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		before, _ := state.Auth.FindUser(r.Context(), id)
		user, err := state.Users.Update(r.Context(), access, id, request.Email, request.DisplayName, request.Language, request.Active)
		if err != nil {
			respondError(w, r, err)
			return
		}
		event := map[string]any{"target_user_id": user.ID, "username": user.Username, "active": user.Active}
		if before != nil {
			// Field names only: the log keeps no old or new addresses.
			event["changes"] = changedUserFields(*before, user)
		}
		emitSecurityEvent(state, r, "security.user_update", access.UserID, event)
		writeJSON(w, http.StatusOK, userDTO(user))
	}
}

func apiResetUserPassword(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		var request struct {
			Password string `json:"password"`
		}
		if err := decodeJSON(r, &request); err != nil {
			writeAPIError(w, r, http.StatusBadRequest, "bad_request", "Invalid JSON.", nil)
			return
		}
		if err := state.Users.ResetPassword(r.Context(), access, id, request.Password); err != nil {
			respondError(w, r, err)
			return
		}
		emitSecurityEvent(state, r, "security.user_password_reset", access.UserID, map[string]any{"target_user_id": id})
		w.WriteHeader(http.StatusNoContent)
	}
}

// apiUserTwoFA reports a user's second factors (admin only; no
// credential ids or secrets).
func apiUserTwoFA(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		status, err := state.Security.SecondFactorStatusOf(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, status)
	}
}

// apiResetUserTwoFA removes all second factors of another user (lost
// device). Admin only, needs a recent sign-in of the admin (step-up),
// never for the own account.
func apiResetUserTwoFA(state *service.AppState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, access, ok := apiUser(state, w, r)
		if !ok {
			return
		}
		id, ok := apiID(w, r)
		if !ok {
			return
		}
		if !access.IsAdmin {
			writeAPIError(w, r, http.StatusForbidden, "forbidden", "Only admins can reset two-factor authentication.", nil)
			return
		}
		if !requireRecentAuth(state, w, r) {
			return
		}
		result, err := state.Security.ResetSecondFactor(r.Context(), access, id)
		if err != nil {
			respondError(w, r, err)
			return
		}
		emitSecurityEvent(state, r, "security.user_twofa_reset", access.UserID, map[string]any{
			"target_user_id": id, "email_code": result.EmailCode, "passkeys": result.Passkeys,
		})
		writeJSON(w, http.StatusOK, result)
	}
}
