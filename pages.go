package main

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// adminCategory is a category option used by the administrator forms.
// ParentID is zero for a top-level category.
type adminCategory struct {
	ID         int64
	Name       string
	ParentID   int64
	ParentName string
}

// productFormValues holds the raw product form values so they can be
// redisplayed when validation fails.
type productFormValues struct {
	Name             string
	Description      string
	ParentID         int64
	CategoryID       int64
	SKU              string
	Price            string
	QuantityOnHand   string
	ReservedQuantity string
}

// adminPageData is the shared view model for the admin shell and its HTMX
// partials.
type adminPageData struct {
	User              authenticatedUser
	Categories        []adminCategory
	Inventory         []adminInventoryProduct
	NotificationCount int
	Notice            string
	Error             string
	View              string
	Title             string
	Heading           string
	Description       string
	Product           productFormValues
}

type adminInventoryProduct struct {
	ID               int64
	Name             string
	Description      string
	Category         string
	Subcategory      string
	SKU              string
	Price            string
	QuantityOnHand   int
	ReservedQuantity int
	ImageURL         string
	ImageAlt         string
}

const maxProductDescriptionLength = 500

func (a *app) account(w http.ResponseWriter, r *http.Request) {
	// Render the signed-in account page using the user placed in the request
	// context by requireAuth.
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

func (a *app) admin(w http.ResponseWriter, r *http.Request) {
	// Render the admin dashboard shell for normal requests, or only the
	// dashboard content when HTMX is swapping the main panel.
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	user, _ := r.Context().Value(userContextKey{}).(authenticatedUser)
	data := adminPageData{User: user, Notice: r.URL.Query().Get("created"), View: "dashboard"}
	if err := a.loadAdminNotificationCount(r.Context(), &data); err != nil {
		log.Printf("load admin notification count: %v", err)
		http.Error(w, "unable to load admin notifications", http.StatusInternalServerError)
		return
	}
	templateName := "admin.html"
	if isHTMXRequest(r) {
		templateName = "admin-dashboard"
	}
	if err := a.tmpl.ExecuteTemplate(w, templateName, data); err != nil {
		log.Printf("render admin page: %v", err)
		http.Error(w, "unable to render admin page", http.StatusInternalServerError)
	}
}

func (a *app) adminProductForm(w http.ResponseWriter, r *http.Request) {
	// Load the product form and its category hierarchy. HTMX receives only the
	// form partial so the shared admin shell stays in place.
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	user, _ := r.Context().Value(userContextKey{}).(authenticatedUser)
	data := adminPageData{User: user, Notice: r.URL.Query().Get("created"), View: "product"}
	if err := a.loadAdminNotificationCount(r.Context(), &data); err != nil {
		log.Printf("load admin notification count: %v", err)
		http.Error(w, "unable to load admin notifications", http.StatusInternalServerError)
		return
	}
	if err := a.loadAdminCategories(r, &data); err != nil {
		log.Printf("load admin categories: %v", err)
		http.Error(w, "unable to load product form", http.StatusInternalServerError)
		return
	}
	if isHTMXRequest(r) {
		if err := a.tmpl.ExecuteTemplate(w, "admin-product-form", data); err != nil {
			log.Printf("render product form partial: %v", err)
			http.Error(w, "unable to render product form", http.StatusInternalServerError)
		}
		return
	}
	if err := a.tmpl.ExecuteTemplate(w, "admin.html", data); err != nil {
		log.Printf("render product form: %v", err)
		http.Error(w, "unable to render product form", http.StatusInternalServerError)
	}
}

func (a *app) adminSales(w http.ResponseWriter, r *http.Request) {
	// Serve the sales view placeholder until order reporting is implemented.
	a.renderAdminSection(w, r, "Sales", "Orders and sales reporting will live here.", "Sales data will be connected to the orders tables next.")
}

func (a *app) adminInventory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	user, _ := r.Context().Value(userContextKey{}).(authenticatedUser)
	data := adminPageData{User: user, Notice: r.URL.Query().Get("deleted"), View: "inventory"}
	if err := a.loadAdminNotificationCount(r.Context(), &data); err != nil {
		log.Printf("load admin notification count: %v", err)
		http.Error(w, "unable to load admin notifications", http.StatusInternalServerError)
		return
	}
	if err := a.loadAdminInventory(r, &data); err != nil {
		log.Printf("load admin inventory: %v", err)
		http.Error(w, "unable to load inventory", http.StatusInternalServerError)
		return
	}
	if isHTMXRequest(r) {
		if err := a.tmpl.ExecuteTemplate(w, "admin-inventory", data); err != nil {
			log.Printf("render admin inventory partial: %v", err)
			http.Error(w, "unable to render inventory", http.StatusInternalServerError)
		}
		return
	}
	if err := a.tmpl.ExecuteTemplate(w, "admin.html", data); err != nil {
		log.Printf("render admin inventory: %v", err)
		http.Error(w, "unable to render inventory", http.StatusInternalServerError)
	}
}

func (a *app) loadAdminInventory(r *http.Request, data *adminPageData) error {
	rows, err := a.db.QueryContext(r.Context(), `
		SELECT p.id,
		       p.name,
		       COALESCE(p.description, ''),
		       COALESCE(parent.name, ''),
		       category.name,
		       COALESCE(variant.sku, ''),
		       COALESCE(TO_CHAR(variant.price, 'FM999G999G999G999') || '₫', ''),
		       COALESCE(inventory.quantity_on_hand, 0),
		       COALESCE(inventory.reserved_quantity, 0),
		       COALESCE(image.image_url, ''),
		       COALESCE(image.alt_text, p.name)
		FROM products p
		JOIN categories category ON category.id = p.category_id
		LEFT JOIN categories parent ON parent.id = category.parent_id
		LEFT JOIN LATERAL (
			SELECT id, sku, price
			FROM product_variants
			WHERE product_id = p.id AND is_active
			ORDER BY id
			LIMIT 1
		) variant ON TRUE
		LEFT JOIN inventories inventory ON inventory.variant_id = variant.id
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
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var item adminInventoryProduct
		if err := rows.Scan(
			&item.ID,
			&item.Name,
			&item.Description,
			&item.Category,
			&item.Subcategory,
			&item.SKU,
			&item.Price,
			&item.QuantityOnHand,
			&item.ReservedQuantity,
			&item.ImageURL,
			&item.ImageAlt,
		); err != nil {
			return err
		}
		data.Inventory = append(data.Inventory, item)
	}
	return rows.Err()
}

func (a *app) loadAdminNotificationCount(ctx context.Context, data *adminPageData) error {
	return a.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM inventories inventory
		JOIN product_variants variant ON variant.id = inventory.variant_id
		JOIN products product ON product.id = variant.product_id
		WHERE product.is_active
		  AND inventory.reserved_quantity > 0
		  AND inventory.reserved_quantity >= inventory.quantity_on_hand`).Scan(&data.NotificationCount)
}

func (a *app) deleteProduct(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid product form", http.StatusBadRequest)
		return
	}
	productID, err := strconv.ParseInt(r.FormValue("product_id"), 10, 64)
	if err != nil || productID <= 0 {
		http.Error(w, "invalid product", http.StatusBadRequest)
		return
	}

	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		log.Printf("begin product removal: %v", err)
		http.Error(w, "unable to remove product", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(r.Context(), `
		SELECT object_key
		FROM product_images
		WHERE product_id = $1 AND object_key IS NOT NULL
		FOR UPDATE`, productID)
	if err != nil {
		log.Printf("load product image keys: %v", err)
		http.Error(w, "unable to remove product", http.StatusInternalServerError)
		return
	}
	var objectKeys []string
	for rows.Next() {
		var objectKey string
		if err := rows.Scan(&objectKey); err != nil {
			rows.Close()
			http.Error(w, "unable to remove product", http.StatusInternalServerError)
			return
		}
		objectKeys = append(objectKeys, objectKey)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		http.Error(w, "unable to remove product", http.StatusInternalServerError)
		return
	}
	rows.Close()

	var productExists bool
	if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM products WHERE id = $1)`, productID).Scan(&productExists); err != nil {
		log.Printf("check product: %v", err)
		http.Error(w, "unable to remove product", http.StatusInternalServerError)
		return
	}
	if !productExists {
		http.Error(w, "product not found", http.StatusNotFound)
		return
	}

	var hasHistory bool
	err = tx.QueryRowContext(r.Context(), `
		SELECT EXISTS (
			SELECT 1
			FROM order_items oi
			JOIN product_variants pv ON pv.id = oi.variant_id
			WHERE pv.product_id = $1
		) OR EXISTS (
			SELECT 1
			FROM stock_movements sm
			JOIN product_variants pv ON pv.id = sm.variant_id
			WHERE pv.product_id = $1
		)`, productID).Scan(&hasHistory)
	if err != nil {
		log.Printf("check product history: %v", err)
		http.Error(w, "unable to remove product", http.StatusInternalServerError)
		return
	}

	notice := "Product removed"
	if hasHistory {
		// Preserve products referenced by orders or stock movements so those
		// historical records remain valid. The product is still removed from
		// the active catalog.
		if _, err := tx.ExecContext(r.Context(), `UPDATE products SET is_active = FALSE, updated_at = NOW() WHERE id = $1 AND is_active`, productID); err != nil {
			log.Printf("archive product: %v", err)
			http.Error(w, "unable to remove product", http.StatusInternalServerError)
			return
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE product_variants SET is_active = FALSE, updated_at = NOW() WHERE product_id = $1`, productID); err != nil {
			log.Printf("archive product variants: %v", err)
			http.Error(w, "unable to remove product", http.StatusInternalServerError)
			return
		}
		notice = "Product archived because it has order history"
	} else {
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM cart_items WHERE variant_id IN (SELECT id FROM product_variants WHERE product_id = $1)`, productID); err != nil {
			log.Printf("remove product cart items: %v", err)
			http.Error(w, "unable to remove product", http.StatusInternalServerError)
			return
		}
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM inventories WHERE variant_id IN (SELECT id FROM product_variants WHERE product_id = $1)`, productID); err != nil {
			log.Printf("remove product inventory: %v", err)
			http.Error(w, "unable to remove product", http.StatusInternalServerError)
			return
		}
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM product_variants WHERE product_id = $1`, productID); err != nil {
			log.Printf("remove product variants: %v", err)
			http.Error(w, "unable to remove product", http.StatusInternalServerError)
			return
		}
		var removedProductID int64
		if err := tx.QueryRowContext(r.Context(), `DELETE FROM products WHERE id = $1 RETURNING id`, productID).Scan(&removedProductID); err != nil {
			log.Printf("remove product: %v", err)
			http.Error(w, "product not found", http.StatusNotFound)
			return
		}
	}
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM product_images WHERE product_id = $1`, productID); err != nil {
		log.Printf("remove product image metadata: %v", err)
		http.Error(w, "unable to remove product", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		log.Printf("commit product removal: %v", err)
		http.Error(w, "unable to remove product", http.StatusInternalServerError)
		return
	}

	cleanupContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, objectKey := range objectKeys {
		if err := a.r2.deleteObject(cleanupContext, objectKey); err != nil {
			log.Printf("delete R2 object %s: %v", objectKey, err)
		}
	}

	if isHTMXRequest(r) {
		user, _ := r.Context().Value(userContextKey{}).(authenticatedUser)
		data := adminPageData{User: user, Notice: notice, View: "inventory"}
		if err := a.loadAdminNotificationCount(r.Context(), &data); err != nil {
			log.Printf("load admin notification count: %v", err)
			http.Error(w, "unable to load admin notifications", http.StatusInternalServerError)
			return
		}
		if err := a.loadAdminInventory(r, &data); err != nil {
			log.Printf("reload admin inventory: %v", err)
			http.Error(w, "unable to reload inventory", http.StatusInternalServerError)
			return
		}
		if err := a.tmpl.ExecuteTemplate(w, "admin-inventory", data); err != nil {
			log.Printf("render updated admin inventory: %v", err)
			http.Error(w, "unable to render inventory", http.StatusInternalServerError)
		}
		return
	}
	http.Redirect(w, r, "/admin/inventory?"+url.Values{"deleted": []string{notice}}.Encode(), http.StatusSeeOther)
}

func (a *app) renderAdminSection(w http.ResponseWriter, r *http.Request, title, heading, description string) {
	// Render either a complete admin page or an HTMX content fragment for a
	// dashboard section.
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	user, _ := r.Context().Value(userContextKey{}).(authenticatedUser)
	data := adminPageData{User: user, View: strings.ToLower(title), Title: title, Heading: heading, Description: description}
	if err := a.loadAdminNotificationCount(r.Context(), &data); err != nil {
		log.Printf("load admin notification count: %v", err)
		http.Error(w, "unable to load admin notifications", http.StatusInternalServerError)
		return
	}
	if isHTMXRequest(r) {
		if err := a.tmpl.ExecuteTemplate(w, "admin-section", data); err != nil {
			log.Printf("render admin %s partial: %v", strings.ToLower(title), err)
			http.Error(w, "unable to render admin page", http.StatusInternalServerError)
		}
		return
	}
	if err := a.tmpl.ExecuteTemplate(w, "admin.html", data); err != nil {
		log.Printf("render admin %s page: %v", strings.ToLower(title), err)
		http.Error(w, "unable to render admin page", http.StatusInternalServerError)
	}
}

func isHTMXRequest(r *http.Request) bool {
	// HTMX marks requests that expect an HTML fragment with HX-Request.
	return r.Header.Get("HX-Request") == "true"
}

func (a *app) loadAdminCategories(r *http.Request, data *adminPageData) error {
	// Load both parent and child categories so the form can build its dependent
	// category and subcategory selects.
	rows, err := a.db.QueryContext(r.Context(), `
		SELECT c.id, c.name, COALESCE(parent.id, 0), COALESCE(parent.name, '')
		FROM categories c
		LEFT JOIN categories parent ON parent.id = c.parent_id
		ORDER BY parent.id NULLS FIRST, c.name`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var category adminCategory
		if err := rows.Scan(&category.ID, &category.Name, &category.ParentID, &category.ParentName); err != nil {
			return err
		}
		data.Categories = append(data.Categories, category)
	}
	return rows.Err()
}

func (a *app) adminCategoryChildren(w http.ResponseWriter, r *http.Request) {
	// Return only the child options for the parent category selected in the
	// product form.
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	parentID, err := strconv.ParseInt(r.URL.Query().Get("parent_id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid category", http.StatusBadRequest)
		return
	}

	rows, err := a.db.QueryContext(r.Context(), `
		SELECT id, name
		FROM categories
		WHERE parent_id = $1
		ORDER BY name`, parentID)
	if err != nil {
		log.Printf("load child categories: %v", err)
		http.Error(w, "unable to load subcategories", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	data := adminPageData{}
	for rows.Next() {
		var category adminCategory
		if err := rows.Scan(&category.ID, &category.Name); err != nil {
			http.Error(w, "unable to load subcategories", http.StatusInternalServerError)
			return
		}
		data.Categories = append(data.Categories, category)
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "unable to load subcategories", http.StatusInternalServerError)
		return
	}
	if err := a.tmpl.ExecuteTemplate(w, "admin-subcategory-options", data); err != nil {
		log.Printf("render child categories: %v", err)
		http.Error(w, "unable to render subcategories", http.StatusInternalServerError)
	}
}

func (a *app) createProduct(w http.ResponseWriter, r *http.Request) {
	// Validate the submitted product, upload its images to R2, then save the
	// product, image metadata, and first variant together in one transaction.
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, int64(maxProductImageSize*maxProductImages+2<<20))
	if err := r.ParseMultipartForm(int64(maxProductImageSize * maxProductImages)); err != nil {
		http.Error(w, "invalid product form", http.StatusBadRequest)
		return
	}

	form := productFormValues{
		Name:             strings.TrimSpace(r.FormValue("name")),
		Description:      strings.TrimSpace(r.FormValue("description")),
		SKU:              strings.TrimSpace(r.FormValue("sku")),
		Price:            strings.TrimSpace(r.FormValue("price")),
		QuantityOnHand:   strings.TrimSpace(r.FormValue("quantity_on_hand")),
		ReservedQuantity: strings.TrimSpace(r.FormValue("reserved_quantity")),
	}
	form.ParentID, _ = strconv.ParseInt(r.FormValue("parent_id"), 10, 64)
	form.CategoryID, _ = strconv.ParseInt(r.FormValue("category_id"), 10, 64)
	if utf8.RuneCountInString(form.Description) > maxProductDescriptionLength {
		a.renderProductFormError(w, r, form, "Description must be 500 characters or fewer.", http.StatusUnprocessableEntity)
		return
	}
	imageHeaders := r.MultipartForm.File["images"]
	if len(imageHeaders) == 0 {
		a.renderProductFormError(w, r, form, "Choose at least one product image.", http.StatusUnprocessableEntity)
		return
	}
	if len(imageHeaders) > maxProductImages {
		a.renderProductFormError(w, r, form, "You can upload up to six product images.", http.StatusUnprocessableEntity)
		return
	}
	for _, header := range imageHeaders {
		if header.Size <= 0 || header.Size > maxProductImageSize {
			a.renderProductFormError(w, r, form, "Each product image must be smaller than 8 MB.", http.StatusUnprocessableEntity)
			return
		}
	}

	// Derive the slug from the product name instead of accepting a separate
	// slug field from the administrator.
	name := form.Name
	slug := slugify(name)
	price, priceErr := strconv.ParseInt(form.Price, 10, 64)
	quantityOnHand, quantityOnHandErr := strconv.ParseInt(form.QuantityOnHand, 10, 32)
	reservedQuantity, reservedQuantityErr := strconv.ParseInt(form.ReservedQuantity, 10, 32)
	if !validProductName(name) {
		a.renderProductFormError(w, r, form, "Product name may contain only letters, numbers, and spaces.", http.StatusUnprocessableEntity)
		return
	}
	if !validSKU(form.SKU) {
		a.renderProductFormError(w, r, form, "SKU may contain only uppercase letters, numbers, and hyphens.", http.StatusUnprocessableEntity)
		return
	}
	if quantityOnHandErr != nil || reservedQuantityErr != nil || quantityOnHand <= 0 || reservedQuantity <= 0 {
		a.renderProductFormError(w, r, form, "Quantity on hand and reserved quantity must both be greater than zero.", http.StatusUnprocessableEntity)
		return
	}
	if reservedQuantity > quantityOnHand {
		a.renderProductFormError(w, r, form, "Reserved quantity cannot be greater than quantity on hand.", http.StatusUnprocessableEntity)
		return
	}
	if slug == "" || form.Description == "" || form.SKU == "" || form.CategoryID == 0 || priceErr != nil || price < 0 {
		a.renderProductFormError(w, r, form, "Please complete every product field with a valid value.", http.StatusUnprocessableEntity)
		return
	}

	// Use one transaction so a failed image or variant insert cannot leave a
	// partially-created product behind.
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		log.Printf("begin product transaction: %v", err)
		http.Error(w, "unable to create product", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()
	uploadedImages := make([]uploadedImage, 0, len(imageHeaders))
	committed := false
	defer func() {
		if committed {
			return
		}
		cleanupContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, image := range uploadedImages {
			if err := a.r2.deleteObject(cleanupContext, image.ObjectKey); err != nil {
				log.Printf("clean up R2 object %s: %v", image.ObjectKey, err)
			}
		}
	}()

	var productID int64
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO products (category_id, name, slug, description)
		SELECT id, $2, $3, $4
		FROM categories
		WHERE id = $1 AND parent_id IS NOT NULL
		RETURNING id`, form.CategoryID, name, slug, form.Description).Scan(&productID)
	if err != nil {
		log.Printf("insert product: %v", err)
		a.renderProductFormError(w, r, form, "Unable to create product. Check that the category is a subcategory and the product name is unique.", http.StatusUnprocessableEntity)
		return
	}

	for index, header := range imageHeaders {
		file, err := header.Open()
		if err != nil {
			log.Printf("open product image: %v", err)
			a.renderProductFormError(w, r, form, "Unable to read one of the product images.", http.StatusUnprocessableEntity)
			return
		}
		image, uploadErr := a.r2.uploadProductImage(r.Context(), productID, file, header)
		_ = file.Close()
		if uploadErr != nil {
			log.Printf("upload product image: %v", uploadErr)
			a.renderProductFormError(w, r, form, uploadErr.Error(), http.StatusUnprocessableEntity)
			return
		}
		uploadedImages = append(uploadedImages, image)
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO product_images (product_id, image_url, object_key, content_type, file_size_bytes, alt_text, sort_order, is_primary)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			productID, image.ImageURL, image.ObjectKey, image.ContentType, image.Size, name, index, index == 0); err != nil {
			log.Printf("insert product image: %v", err)
			a.renderProductFormError(w, r, form, "Unable to save the product image.", http.StatusUnprocessableEntity)
			return
		}
	}
	var variantID int64
	if err := tx.QueryRowContext(r.Context(), `
		INSERT INTO product_variants (product_id, sku, price)
		VALUES ($1, $2, $3)
		RETURNING id`, productID, form.SKU, price).Scan(&variantID); err != nil {
		log.Printf("insert product variant: %v", err)
		a.renderProductFormError(w, r, form, "Unable to save the product variant. Check that the SKU is unique.", http.StatusUnprocessableEntity)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO inventories (variant_id, quantity_on_hand, reserved_quantity)
		VALUES ($1, $2, $3)`, variantID, quantityOnHand, reservedQuantity); err != nil {
		log.Printf("insert product inventory: %v", err)
		a.renderProductFormError(w, r, form, "Unable to initialize product inventory.", http.StatusUnprocessableEntity)
		return
	}
	if err := tx.Commit(); err != nil {
		log.Printf("commit product transaction: %v", err)
		http.Error(w, "unable to create product", http.StatusInternalServerError)
		return
	}
	committed = true

	if isHTMXRequest(r) {
		user, _ := r.Context().Value(userContextKey{}).(authenticatedUser)
		data := adminPageData{User: user, Notice: "Product added", View: "dashboard"}
		if err := a.loadAdminNotificationCount(r.Context(), &data); err != nil {
			log.Printf("load admin notification count: %v", err)
			http.Error(w, "unable to load admin notifications", http.StatusInternalServerError)
			return
		}
		if err := a.tmpl.ExecuteTemplate(w, "admin-dashboard", data); err != nil {
			log.Printf("render admin dashboard partial: %v", err)
			http.Error(w, "unable to render admin dashboard", http.StatusInternalServerError)
		}
		return
	}

	http.Redirect(w, r, "/admin?"+url.Values{"created": []string{"Product added"}}.Encode(), http.StatusSeeOther)
}

func (a *app) renderProductFormError(w http.ResponseWriter, r *http.Request, form productFormValues, message string, status int) {
	// Reload the form with the submitted values and an inline error message.
	// HTMX errors use status 200 so the fragment is still swapped into the page.
	user, _ := r.Context().Value(userContextKey{}).(authenticatedUser)
	data := adminPageData{User: user, Error: message, View: "product", Product: form}
	if !isHTMXRequest(r) {
		if err := a.loadAdminNotificationCount(r.Context(), &data); err != nil {
			log.Printf("load admin notification count: %v", err)
			http.Error(w, "unable to load admin notifications", http.StatusInternalServerError)
			return
		}
	}
	if err := a.loadAdminCategories(r, &data); err != nil {
		log.Printf("reload product form: %v", err)
		http.Error(w, "unable to reload product form", http.StatusInternalServerError)
		return
	}

	templateName := "admin.html"
	if isHTMXRequest(r) {
		templateName = "admin-product-form"
		status = http.StatusOK
	}
	w.WriteHeader(status)
	if err := a.tmpl.ExecuteTemplate(w, templateName, data); err != nil {
		log.Printf("render product form error: %v", err)
	}
}

func slugify(value string) string {
	// Convert a product name into a lowercase, hyphen-separated URL identifier.
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	lastWasDash := false
	for _, char := range value {
		switch {
		case unicode.IsLetter(char), unicode.IsDigit(char):
			builder.WriteRune(unicode.ToLower(char))
			lastWasDash = false
		case unicode.IsSpace(char) && !lastWasDash && builder.Len() > 0:
			builder.WriteByte('-')
			lastWasDash = true
		}
	}
	return strings.Trim(builder.String(), "-")
}

func validProductName(value string) bool {
	// Product names may contain letters, numbers, and whitespace only.
	if value == "" {
		return false
	}
	for _, char := range value {
		if !unicode.IsLetter(char) && !unicode.IsDigit(char) && !unicode.IsSpace(char) {
			return false
		}
	}
	return true
}

func validSKU(value string) bool {
	// SKUs use the compact format expected by the catalog, such as MUG-SUN-001.
	if value == "" {
		return false
	}
	for _, char := range value {
		if (char < 'A' || char > 'Z') && (char < '0' || char > '9') && char != '-' {
			return false
		}
	}
	return true
}
