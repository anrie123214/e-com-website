package admin

import (
	"log"
	"net/http"
	"strings"
)

func (h *Handler) Sales(w http.ResponseWriter, r *http.Request) {
	// Serve the sales view placeholder until order reporting is implemented.
	h.renderAdminSection(w, r, "Sales", "Orders and sales reporting will live here.", "Sales data will be connected to the orders tables next.")
}

func (h *Handler) renderAdminSection(w http.ResponseWriter, r *http.Request, title, heading, description string) {
	// Render either a complete admin page or an HTMX content fragment for a
	// dashboard section.
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	user, _ := r.Context().Value(UserContextKey{}).(User)
	data := adminPageData{User: user, View: strings.ToLower(title), Title: title, Heading: heading, Description: description}
	if err := h.loadAdminNotificationCount(r.Context(), &data); err != nil {
		log.Printf("load admin notification count: %v", err)
		http.Error(w, "unable to load admin notifications", http.StatusInternalServerError)
		return
	}
	if isHTMXRequest(r) {
		if err := h.tmpl.ExecuteTemplate(w, "admin-section", data); err != nil {
			log.Printf("render admin %s partial: %v", strings.ToLower(title), err)
			http.Error(w, "unable to render admin page", http.StatusInternalServerError)
		}
		return
	}
	if err := h.tmpl.ExecuteTemplate(w, "admin.html", data); err != nil {
		log.Printf("render admin %s page: %v", strings.ToLower(title), err)
		http.Error(w, "unable to render admin page", http.StatusInternalServerError)
	}
}
