package main

import (
	"context"
	"html/template"
	"log"
	"net/http"
	"os"
)

func main() {
	if err := loadDotEnv(".env"); err != nil {
		log.Fatal(err)
	}

	r2, err := newR2Store(context.Background())
	if err != nil {
		log.Fatal(err)
	}

	tmpl := template.Must(template.ParseFiles(
		"templates/pages/index.html",
		"templates/pages/login.html",
		"templates/pages/account.html",
		"templates/pages/admin.html",
		"templates/partials/product-grid.html",
	))

	db, err := openDatabase()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	store := &app{db: db, tmpl: tmpl, r2: r2, cookieSecure: os.Getenv("COOKIE_SECURE") == "true"}
	mux := http.NewServeMux()
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	mux.HandleFunc("/partials/products", store.products)
	mux.HandleFunc("/login", store.login)
	mux.HandleFunc("/logout", store.logout)
	mux.Handle("/account", store.requireAuth(http.HandlerFunc(store.account)))
	mux.Handle("/admin", store.requireAdmin(http.HandlerFunc(store.admin)))
	mux.Handle("/admin/sales", store.requireAdmin(http.HandlerFunc(store.adminSales)))
	mux.Handle("/admin/inventory", store.requireAdmin(http.HandlerFunc(store.adminInventory)))
	mux.Handle("/admin/products/delete", store.requireAdmin(http.HandlerFunc(store.deleteProduct)))
	mux.Handle("/admin/categories/children", store.requireAdmin(http.HandlerFunc(store.adminCategoryChildren)))
	mux.Handle("/admin/products/new", store.requireAdmin(http.HandlerFunc(store.adminProductForm)))
	mux.Handle("/admin/products", store.requireAdmin(http.HandlerFunc(store.createProduct)))
	mux.HandleFunc("/", store.home)

	log.Println("storefront running at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
