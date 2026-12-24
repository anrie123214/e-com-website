package admin

import (
	"context"
	"database/sql"
	"html/template"
	"log"
	"mime/multipart"
	"net/http"
)

// User is the authenticated user made available to admin page handlers.
type User struct {
	ID       int64
	Email    string
	FullName string
	IsAdmin  bool
}

// UserContextKey is shared with the application's authentication middleware.
type UserContextKey struct{}

// UploadedImage contains the image metadata needed by product creation.
type UploadedImage struct {
	ObjectKey   string
	ImageURL    string
	ContentType string
	Size        int64
}

// ImageStore is the small storage boundary needed by the admin product flow.
type ImageStore interface {
	UploadProductImage(ctx context.Context, productID int64, file multipart.File, header *multipart.FileHeader) (UploadedImage, error)
	DeleteObject(ctx context.Context, objectKey string) error
}

// Handler owns the admin dashboard and its three sections.
type Handler struct {
	db     *sql.DB
	tmpl   *template.Template
	images ImageStore
}

type adminCategory struct {
	ID         int64
	Name       string
	ParentID   int64
	ParentName string
}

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

type adminPageData struct {
	User                User
	Categories          []adminCategory
	Inventory           []adminInventoryProduct
	InventoryCategoryID int64
	InventorySearch     string
	NotificationCount   int
	Notice              string
	Error               string
	View                string
	Title               string
	Heading             string
	Description         string
	Product             productFormValues
}

type adminInventoryProduct struct {
	ID               int64
	VariantID        int64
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

const (
	maxProductDescriptionLength = 500
	maxProductImageSize         = 8 << 20
	maxProductImages            = 6
)

func NewHandler(db *sql.DB, tmpl *template.Template, images ImageStore) *Handler {
	return &Handler{db: db, tmpl: tmpl, images: images}
}

func isHTMXRequest(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	user, _ := r.Context().Value(UserContextKey{}).(User)
	data := adminPageData{User: user, Notice: r.URL.Query().Get("created"), View: "dashboard"}
	if err := h.loadAdminNotificationCount(r.Context(), &data); err != nil {
		log.Printf("load admin notification count: %v", err)
		http.Error(w, "unable to load admin notifications", http.StatusInternalServerError)
		return
	}
	templateName := "admin.html"
	if isHTMXRequest(r) {
		templateName = "admin-dashboard"
	}
	if err := h.tmpl.ExecuteTemplate(w, templateName, data); err != nil {
		log.Printf("render admin page: %v", err)
		http.Error(w, "unable to render admin page", http.StatusInternalServerError)
	}
}
