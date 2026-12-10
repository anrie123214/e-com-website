package main

import (
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"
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
	Name        string
	Description string
	ImageURL    string
	ParentID    int64
	CategoryID  int64
	SKU         string
	Price       string
}

// adminPageData is the shared view model for the admin shell and its HTMX
// partials.
type adminPageData struct {
	User        authenticatedUser
	Categories  []adminCategory
	Notice      string
	Error       string
	View        string
	Title       string
	Heading     string
	Description string
	Product     productFormValues
}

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
	// Serve the inventory view placeholder until stock reporting is implemented.
	a.renderAdminSection(w, r, "Inventory", "Stock levels and product availability will live here.", "Inventory data will be connected to the inventories table next.")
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
	// Validate the submitted product, then save the product, primary image, and
	// first variant together in one transaction.
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid product form", http.StatusBadRequest)
		return
	}

	form := productFormValues{
		Name:        strings.TrimSpace(r.FormValue("name")),
		Description: strings.TrimSpace(r.FormValue("description")),
		ImageURL:    strings.TrimSpace(r.FormValue("image_url")),
		SKU:         strings.TrimSpace(r.FormValue("sku")),
		Price:       strings.TrimSpace(r.FormValue("price")),
	}
	form.ParentID, _ = strconv.ParseInt(r.FormValue("parent_id"), 10, 64)
	form.CategoryID, _ = strconv.ParseInt(r.FormValue("category_id"), 10, 64)

	// Derive the slug from the product name instead of accepting a separate
	// slug field from the administrator.
	name := form.Name
	slug := slugify(name)
	price, priceErr := strconv.ParseInt(form.Price, 10, 64)
	if !validProductName(name) {
		a.renderProductFormError(w, r, form, "Product name may contain only letters, numbers, and spaces.", http.StatusUnprocessableEntity)
		return
	}
	if !validSKU(form.SKU) {
		a.renderProductFormError(w, r, form, "SKU may contain only uppercase letters, numbers, and hyphens.", http.StatusUnprocessableEntity)
		return
	}
	if slug == "" || form.Description == "" || form.ImageURL == "" || form.SKU == "" || form.CategoryID == 0 || priceErr != nil || price < 0 {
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

	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO product_images (product_id, image_url, alt_text, is_primary)
		VALUES ($1, $2, $3, TRUE)`, productID, form.ImageURL, name); err != nil {
		log.Printf("insert product image: %v", err)
		a.renderProductFormError(w, r, form, "Unable to save the product image.", http.StatusUnprocessableEntity)
		return
	}
	if _, err := tx.ExecContext(r.Context(), `
		INSERT INTO product_variants (product_id, sku, price)
		VALUES ($1, $2, $3)`, productID, form.SKU, price); err != nil {
		log.Printf("insert product variant: %v", err)
		a.renderProductFormError(w, r, form, "Unable to save the product variant. Check that the SKU is unique.", http.StatusUnprocessableEntity)
		return
	}
	if err := tx.Commit(); err != nil {
		log.Printf("commit product transaction: %v", err)
		http.Error(w, "unable to create product", http.StatusInternalServerError)
		return
	}

	if isHTMXRequest(r) {
		user, _ := r.Context().Value(userContextKey{}).(authenticatedUser)
		data := adminPageData{User: user, Notice: "Product added", View: "dashboard"}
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
