package httpapi

import "net/http"

const maxReadQueryBytes = 2048

// readSlots is shared by public readers in one Go process. A nil gate is
// available to handler fixtures that do not model a configured API server.
type readSlots chan struct{}

func (slots readSlots) acquire(w http.ResponseWriter, r *http.Request) bool {
	if r.Context().Err() != nil {
		respond(w, http.StatusServiceUnavailable, "unavailable")
		return false
	}
	if slots == nil {
		return true
	}
	select {
	case slots <- struct{}{}:
		return true
	default:
		w.Header().Set("Retry-After", "1")
		respond(w, http.StatusServiceUnavailable, "reading_busy")
		return false
	}
}

func (slots readSlots) release() {
	if slots != nil {
		<-slots
	}
}
