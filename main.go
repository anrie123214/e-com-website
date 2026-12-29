package main

import (
	"context"
	"html/template"
	"log"
	"net/http"
	"os"

	adminpkg "e-com-website/internal/admin"
	passwordresetpkg "e-com-website/internal/passwordreset"
	storagepkg "e-com-website/internal/storage"
)

func main() {
	if err := loadDotEnv(".env"); err != nil {
		log.Fatal(err)
	}

	r2, err := storagepkg.NewR2Store(context.Background())
	if err != nil {
		log.Fatal(err)
	}

	tmpl := template.Must(template.ParseFiles(
		"templates/pages/index.html",
		"templates/pages/login.html",
		"templates/pages/reset-password.html",
		"templates/pages/account.html",
		"templates/pages/product.html",
		"templates/pages/cart.html",
		"templates/pages/admin.html",
		"templates/partials/product-grid.html",
	))

	db, err := openDatabase()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	adminHandler := adminpkg.NewHandler(db, tmpl, r2)
	passwordResetHandler := passwordresetpkg.NewPasswordResetHandler(db, tmpl)
	store := &app{db: db, tmpl: tmpl, cookieSecure: os.Getenv("COOKIE_SECURE") == "true"}
	mux := http.NewServeMux()
	mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	mux.HandleFunc("/partials/products", store.products)
	mux.HandleFunc("/products/", store.productDetail)
	mux.Handle("/cart", store.requireAuth(http.HandlerFunc(store.cart)))
	mux.Handle("/cart/items", store.requireAuth(http.HandlerFunc(store.addToCart)))
	mux.Handle("/cart/items/remove", store.requireAuth(http.HandlerFunc(store.removeFromCart)))
	mux.HandleFunc("/login", store.login)
	mux.HandleFunc("/register", store.register)
	mux.HandleFunc("/forgot-password", passwordResetHandler.ForgotPassword)
	mux.HandleFunc("/reset-password", passwordResetHandler.ResetPassword)
	mux.HandleFunc("/logout", store.logout)
	mux.Handle("/account", store.requireAuth(http.HandlerFunc(store.account)))
	mux.Handle("/admin", store.requireAdmin(http.HandlerFunc(adminHandler.Dashboard)))
	mux.Handle("/admin/sales", store.requireAdmin(http.HandlerFunc(adminHandler.Sales)))
	mux.Handle("/admin/inventory", store.requireAdmin(http.HandlerFunc(adminHandler.Inventory)))
	mux.Handle("/admin/inventory/save", store.requireAdmin(http.HandlerFunc(adminHandler.SaveInventory)))
	mux.Handle("/admin/products/delete", store.requireAdmin(http.HandlerFunc(adminHandler.DeleteProduct)))
	mux.Handle("/admin/categories/children", store.requireAdmin(http.HandlerFunc(adminHandler.CategoryChildren)))
	mux.Handle("/admin/products/new", store.requireAdmin(http.HandlerFunc(adminHandler.ProductForm)))
	mux.Handle("/admin/products", store.requireAdmin(http.HandlerFunc(adminHandler.CreateProduct)))
	mux.HandleFunc("/", store.home)

	log.Println("storefront running at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
