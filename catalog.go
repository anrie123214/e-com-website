package main

import (
	"context"
	"log"
	"net/http"
)

type product struct {
	Name        string
	Description string
	Price       string
	ImageURL    string
	ImageAlt    string
	ImageClass  string
	ObjectClass string
	Label       string
}

type productPage struct {
	Category string
	Products []product
}

type homePageData struct {
	Category        string
	Products        []product
	IsAuthenticated bool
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

func (a *app) products(w http.ResponseWriter, r *http.Request) {
	category := r.URL.Query().Get("category")
	products, err := a.storefrontProducts(r.Context(), category)
	if err != nil {
		log.Printf("load storefront products: %v", err)
		http.Error(w, "unable to load products", http.StatusInternalServerError)
		return
	}
	if products == nil {
		products = productsByCategory["all"]
		category = "all"
	}

	if err := a.tmpl.ExecuteTemplate(w, "product-grid", productPage{Category: category, Products: products}); err != nil {
		log.Printf("render product grid: %v", err)
		http.Error(w, "unable to render product grid", http.StatusInternalServerError)
	}
}

func (a *app) home(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	products, err := a.storefrontProducts(r.Context(), "all")
	if err != nil {
		log.Printf("load storefront products: %v", err)
		http.Error(w, "unable to load products", http.StatusInternalServerError)
		return
	}
	_, authenticated := a.currentUser(w, r)
	if err := a.tmpl.ExecuteTemplate(w, "index.html", homePageData{Category: "all", Products: products, IsAuthenticated: authenticated}); err != nil {
		log.Printf("render landing page: %v", err)
		http.Error(w, "unable to render page", http.StatusInternalServerError)
	}
}

func (a *app) storefrontProducts(ctx context.Context, category string) ([]product, error) {
	// Keep the original demo tabs while the catalog is being built out, but
	// always include database-backed products in the main All goods view.
	if category != "all" {
		if products, ok := productsByCategory[category]; ok {
			return products, nil
		}
		return productsByCategory["all"], nil
	}

	rows, err := a.db.QueryContext(ctx, `
		SELECT p.name,
		       COALESCE(p.description, ''),
		       TO_CHAR(variant.price, 'FM999G999G999G999') || '₫',
		       COALESCE(image.image_url, ''),
		       COALESCE(image.alt_text, p.name)
		FROM products p
		JOIN LATERAL (
			SELECT price
			FROM product_variants
			WHERE product_id = p.id AND is_active
			ORDER BY id
			LIMIT 1
		) variant ON TRUE
		LEFT JOIN LATERAL (
			SELECT image_url, alt_text
			FROM product_images
			WHERE product_id = p.id
			ORDER BY is_primary DESC, sort_order, id
			LIMIT 1
		) image ON TRUE
		WHERE p.is_active
		ORDER BY p.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	products := make([]product, 0)
	for rows.Next() {
		var item product
		if err := rows.Scan(&item.Name, &item.Description, &item.Price, &item.ImageURL, &item.ImageAlt); err != nil {
			return nil, err
		}
		products = append(products, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(products) == 0 {
		return productsByCategory["all"], nil
	}
	return append(products, productsByCategory["all"]...), nil
}
