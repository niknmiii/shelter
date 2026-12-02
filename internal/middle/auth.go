package middle

import (
	"context"
	"net/http"
)

func (s *SessionStore) RequireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("session_token")
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		userData, ok := s.Get(cookie.Value)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		ctx := context.WithValue(r.Context(), UserContextKey, userData)
		next(w, r.WithContext(ctx))
	}
}
func (s *SessionStore) RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.RequireAuth(func(w http.ResponseWriter, r *http.Request) {
		userData, ok := r.Context().Value(UserContextKey).(SessionData)
		if !ok || userData.Role != "admin" {
			http.Error(w, "Доступ запрещён: нужны права администратора", http.StatusForbidden)
			return
		}
		next(w, r)
	})
}
