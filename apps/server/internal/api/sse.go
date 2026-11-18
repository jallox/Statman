package api

import "net/http"

func (s *server) subscribeEvents(w http.ResponseWriter, r *http.Request) {
	if s.deps.Events != nil {
		s.deps.Events.ServeHTTP(w, r)
		return
	}
	WriteProblemStatus(w, r, http.StatusNotImplemented, "Events are not available", "Live event streaming is not configured on this server.")
}
