package main

import (
	"log"
	"net/http"
)

func (a *app) account(w http.ResponseWriter, r *http.Request) {
	user, ok := r.Context().Value(userContextKey{}).(authenticatedUser)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if err := a.tmpl.ExecuteTemplate(w, "account.html", user); err != nil {
		log.Printf("render account page: %v", err)
		http.Error(w, "unable to render account page", http.StatusInternalServerError)
	}
}
