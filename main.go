package main

import (
	"html/template"
	"log"
	"net/http"
	"os"
)

func main() {
	if err := loadDotEnv(".env"); err != nil {
		log.Fatal(err)
	}

	tmpl := template.Must(template.ParseFiles(
		"templates/pages/index.html",
		"templates/pages/login.html",
		"templates/pages/account.html",
		"templates/partials/product-grid.html",
	))

	db, err := openDatabase()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	store := &app{db: db, tmpl: tmpl, cookieSecure: os.Getenv("COOKIE_SECURE") == "true"}
	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	http.HandleFunc("/partials/products", store.products)
	http.HandleFunc("/login", store.login)
	http.HandleFunc("/logout", store.logout)
	http.Handle("/account", store.requireAuth(http.HandlerFunc(store.account)))
	http.HandleFunc("/", store.home)

	log.Println("storefront running at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
