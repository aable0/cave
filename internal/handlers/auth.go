package handlers

import "net/http"

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if e := decodeJSON(w, r, &body); e != nil {
		writeAPIError(w, e)
		return
	}
	if !s.Auth.CheckPassword(body.Password) {
		writeError(w, http.StatusUnauthorized, "invalid password")
		return
	}
	s.Auth.SetSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.Auth.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": false})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
}
