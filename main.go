package main

import (
	"html/template"
	"log"
	"net/http"
)

type product struct {
	Name        string
	Description string
	Price       string
	ImageClass  string
	ObjectClass string
	Label       string
}

type productPage struct {
	Category string
	Products []product
}

var productsByCategory = map[string][]product{
	"all": {
		{Name: "Sunday mug", Description: "Hand-thrown stoneware", Price: "320,000₫", ImageClass: "clay", ObjectClass: "mug", Label: "New"},
		{Name: "Daily carry bottle", Description: "Insulated stainless steel", Price: "690,000₫", ImageClass: "moss", ObjectClass: "bottle"},
		{Name: "Soft light candle", Description: "Cedarwood · 45 hour burn", Price: "450,000₫", ImageClass: "butter", ObjectClass: "candle", Label: "Bestseller"},
	},
	"home": {
		{Name: "Sunday mug", Description: "Hand-thrown stoneware", Price: "320,000₫", ImageClass: "clay", ObjectClass: "mug", Label: "New"},
		{Name: "Soft light candle", Description: "Cedarwood · 45 hour burn", Price: "450,000₫", ImageClass: "butter", ObjectClass: "candle", Label: "Bestseller"},
	},
	"carry": {
		{Name: "Daily carry bottle", Description: "Insulated stainless steel", Price: "690,000₫", ImageClass: "moss", ObjectClass: "bottle"},
	},
}

func main() {
	tmpl := template.Must(template.ParseFiles(
		"templates/pages/index.html",
		"templates/partials/product-grid.html",
	))

	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
	http.HandleFunc("/partials/products", func(w http.ResponseWriter, r *http.Request) {
		category := r.URL.Query().Get("category")
		products, ok := productsByCategory[category]
		if !ok {
			products = productsByCategory["all"]
			category = "all"
		}

		if err := tmpl.ExecuteTemplate(w, "product-grid", productPage{Category: category, Products: products}); err != nil {
			log.Printf("render product grid: %v", err)
			http.Error(w, "unable to render product grid", http.StatusInternalServerError)
		}
	})
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}

		if err := tmpl.ExecuteTemplate(w, "index.html", productPage{Category: "all", Products: productsByCategory["all"]}); err != nil {
			log.Printf("render landing page: %v", err)
			http.Error(w, "unable to render page", http.StatusInternalServerError)
		}
	})

	log.Println("storefront running at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
