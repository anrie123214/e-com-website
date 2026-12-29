package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"strings"
)

type product struct {
	Slug        string
	Name        string
	Description string
	Price       string
	ImageURL    string
	ImageAlt    string
}

type productPage struct {
	Category string
	Products []product
}

type homePageData struct {
	Category        string
	Products        []product
	IsAuthenticated bool
	IsAdmin         bool
}

type productImage struct {
	URL string
	Alt string
}

type productDetailPage struct {
	Slug              string
	Name              string
	Description       string
	Price             string
	SKU               string
	Category          string
	Subcategory       string
	Brand             string
	AddedOn           string
	VariantID         int64
	AvailableQuantity int
	Images            []productImage
	IsAuthenticated   bool
	IsAdmin           bool
	AddedToCart       bool
}

func (a *app) products(w http.ResponseWriter, r *http.Request) {
	category := r.URL.Query().Get("category")
	if category == "" {
		category = "all"
	}
	products, err := a.storefrontProducts(r.Context(), category)
	if err != nil {
		log.Printf("load storefront products: %v", err)
		http.Error(w, "unable to load products", http.StatusInternalServerError)
		return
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
	user, authenticated := a.currentUser(w, r)
	data := homePageData{Category: "all", Products: products, IsAuthenticated: authenticated, IsAdmin: user.IsAdmin}
	if err := a.tmpl.ExecuteTemplate(w, "index.html", data); err != nil {
		log.Printf("render landing page: %v", err)
		http.Error(w, "unable to render page", http.StatusInternalServerError)
	}
}

func (a *app) storefrontProducts(ctx context.Context, category string) ([]product, error) {
	rows, err := a.db.QueryContext(ctx, `
		SELECT p.slug,
		       p.name,
		       COALESCE(p.description, ''),
		       TO_CHAR(variant.price, 'FM999G999G999G999') || '₫',
		       COALESCE(image.image_url, ''),
		       COALESCE(image.alt_text, p.name)
		FROM products p
		JOIN categories category ON category.id = p.category_id
		LEFT JOIN categories parent_category ON parent_category.id = category.parent_id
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
		  AND ($1 = 'all' OR LOWER(COALESCE(parent_category.name, category.name)) = LOWER($1))
		ORDER BY p.created_at DESC`, category)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	products := make([]product, 0)
	for rows.Next() {
		var item product
		if err := rows.Scan(&item.Slug, &item.Name, &item.Description, &item.Price, &item.ImageURL, &item.ImageAlt); err != nil {
			return nil, err
		}
		products = append(products, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return products, nil
}

func (a *app) productDetail(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimPrefix(r.URL.Path, "/products/")
	if slug == "" || strings.Contains(slug, "/") {
		http.NotFound(w, r)
		return
	}

	data, err := a.loadProductDetail(r.Context(), slug)
	if err != nil {
		if err == sql.ErrNoRows {
			http.NotFound(w, r)
			return
		}
		log.Printf("load product detail: %v", err)
		http.Error(w, "unable to load product", http.StatusInternalServerError)
		return
	}
	user, authenticated := a.currentUser(w, r)
	data.IsAuthenticated = authenticated
	data.IsAdmin = user.IsAdmin
	data.AddedToCart = authenticated && !user.IsAdmin && r.URL.Query().Get("added") == "1"

	if err := a.tmpl.ExecuteTemplate(w, "product.html", data); err != nil {
		log.Printf("render product detail: %v", err)
		http.Error(w, "unable to render product", http.StatusInternalServerError)
	}
}

func (a *app) loadProductDetail(ctx context.Context, slug string) (productDetailPage, error) {
	var data productDetailPage
	err := a.db.QueryRowContext(ctx, `
		SELECT p.slug,
		       p.name,
		       COALESCE(p.description, ''),
		       TO_CHAR(variant.price, 'FM999G999G999G999') || '₫',
		       variant.sku,
		       category.name,
		       COALESCE(parent_category.name, ''),
		       COALESCE(p.brand, ''),
		       TO_CHAR(p.created_at, 'DD Mon YYYY'),
		       variant.id,
		       GREATEST(COALESCE(inventory.quantity_on_hand, 0) - COALESCE(inventory.reserved_quantity, 0), 0)
		FROM products p
		JOIN categories category ON category.id = p.category_id
		LEFT JOIN categories parent_category ON parent_category.id = category.parent_id
		JOIN LATERAL (
			SELECT id, sku, price
			FROM product_variants
			WHERE product_id = p.id AND is_active
			ORDER BY id
			LIMIT 1
		) variant ON TRUE
		LEFT JOIN inventories inventory ON inventory.variant_id = variant.id
		WHERE p.slug = $1 AND p.is_active`, slug).Scan(
		&data.Slug, &data.Name, &data.Description, &data.Price, &data.SKU,
		&data.Category, &data.Subcategory, &data.Brand, &data.AddedOn,
		&data.VariantID, &data.AvailableQuantity,
	)
	if err != nil {
		return productDetailPage{}, err
	}

	rows, err := a.db.QueryContext(ctx, `
		SELECT image_url, COALESCE(alt_text, $1)
		FROM product_images
		WHERE product_id = (SELECT id FROM products WHERE slug = $2)
		ORDER BY is_primary DESC, sort_order, id`, data.Name, slug)
	if err != nil {
		return productDetailPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var image productImage
		if err := rows.Scan(&image.URL, &image.Alt); err != nil {
			return productDetailPage{}, err
		}
		data.Images = append(data.Images, image)
	}
	if err := rows.Err(); err != nil {
		return productDetailPage{}, err
	}
	return data, nil
}
