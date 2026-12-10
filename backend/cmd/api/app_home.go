package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"grepmind-near/backend/internal/auth"
	"grepmind-near/backend/pkg/database"
)

const appHomeID = "a6b4ffbb-3f61-414b-96bf-77229724c68a"

var homeSections = []string{"slides", "doctors", "offers", "new", "open", "services", "recommended", "trending", "buy_again", "book_again", "recently_viewed", "sponsored"}
var homeCategories = []string{"food", "grocery", "medicines", "doctors", "cab_auto", "services", "electronics", "shops", "fashion", "hotels_stays", "fitness_wellness", "beauty_salon", "automobile", "education", "home_furniture", "events_catering", "agriculture", "construction"}
var bannerPath = regexp.MustCompile(`^/api/v1/home-banner-images/([0-9]{8}_[a-f0-9]{16}\.(jpg|png|webp))$`)

type homeSection struct {
	Key       string `json:"key"`
	Visible   bool   `json:"visible"`
	Limit     int    `json:"limit"`
	HideEmpty bool   `json:"hide_empty"`
}

type homeCategory struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type homeSlide struct {
	ID             string    `json:"id"`
	ImageURL       string    `json:"image_url"`
	Alt            string    `json:"alt"`
	Size           string    `json:"size"`
	Fit            string    `json:"fit"`
	Placement      string    `json:"placement"`
	StartsAt       time.Time `json:"starts_at"`
	EndsAt         time.Time `json:"ends_at"`
	LocalityIDs    []string  `json:"locality_ids"`
	TargetKind     string    `json:"target_kind"`
	TargetID       string    `json:"target_id"`
	BusinessID     string    `json:"business_id,omitempty"`
	GroceryProduct bool      `json:"grocery_product,omitempty"`
	Paused         bool      `json:"paused"`
	Sponsored      bool      `json:"sponsored"`
}

type homeConfiguration struct {
	Sections   []homeSection  `json:"sections"`
	Categories []homeCategory `json:"categories"`
	Slides     []homeSlide    `json:"slides"`
	Autoplay   int            `json:"autoplay_seconds"`
}

func defaultHomeConfiguration() homeConfiguration {
	config := homeConfiguration{Slides: []homeSlide{}, Categories: []homeCategory{
		{Key: "food"}, {Key: "grocery"}, {Key: "shops"}, {Key: "services"}, {Key: "medicines"},
		{Key: "doctors"}, {Key: "cab_auto"}, {Key: "electronics"}, {Key: "fashion"},
		{Key: "hotels_stays"}, {Key: "beauty_salon"},
	}}
	for _, key := range homeSections {
		config.Sections = append(config.Sections, homeSection{Key: key, Visible: true, Limit: 10, HideEmpty: key == "offers"})
	}
	return config
}

// fillMissingHomeSections appends defaults for any section keys added after
// the config was published (8C.4), keeping older stored configurations
// valid and renderable without an admin re-save.
func fillMissingHomeSections(cfg *homeConfiguration) {
	present := map[string]bool{}
	for _, s := range cfg.Sections {
		present[s.Key] = true
	}
	for _, key := range homeSections {
		if !present[key] {
			cfg.Sections = append(cfg.Sections, homeSection{Key: key, Visible: true, Limit: 10, HideEmpty: key == "offers"})
		}
	}
}

func validateHomeConfiguration(cfg homeConfiguration) error {
	if len(cfg.Sections) != len(homeSections) || len(cfg.Categories) > len(homeCategories) || len(cfg.Slides) > 20 ||
		(cfg.Autoplay != 0 && (cfg.Autoplay < 4 || cfg.Autoplay > 30)) {
		return errors.New("Check the Home section, category, and playback settings.")
	}
	seen := map[string]bool{}
	for _, section := range cfg.Sections {
		if !slices.Contains(homeSections, section.Key) || seen[section.Key] || section.Limit < 1 || section.Limit > 20 {
			return errors.New("Select each Home section once and set its card limit between 1 and 20.")
		}
		seen[section.Key] = true
	}
	clear(seen)
	for _, category := range cfg.Categories {
		if !slices.Contains(homeCategories, category.Key) || seen[category.Key] || utf8.RuneCountInString(category.Label) > 24 {
			return errors.New("Select unique approved categories and use labels of up to 24 characters.")
		}
		seen[category.Key] = true
	}
	clear(seen)
	for _, slide := range cfg.Slides {
		if _, err := uuid.Parse(slide.ID); err != nil || seen[slide.ID] || !bannerPath.MatchString(slide.ImageURL) ||
			strings.TrimSpace(slide.Alt) == "" || utf8.RuneCountInString(slide.Alt) > 160 ||
			!slices.Contains([]string{"compact", "standard"}, slide.Size) || !slices.Contains([]string{"cover", "contain"}, slide.Fit) ||
			!slices.Contains([]string{"home", "below_categories"}, slide.Placement) ||
			slide.StartsAt.IsZero() || !slide.EndsAt.After(slide.StartsAt) || len(slide.LocalityIDs) > 100 {
			return errors.New("Each slide needs a unique ID, uploaded image, description, valid size, placement and schedule.")
		}
		seen[slide.ID] = true
		switch slide.TargetKind {
		case "none", "doctors":
			if slide.TargetID != "" {
				return errors.New("Clear the record ID for slides that open no record.")
			}
		case "category":
			if !slices.Contains(homeCategories, slide.TargetID) {
				return errors.New("Choose an approved category.")
			}
		case "merchant", "product", "offer":
			if _, err := uuid.Parse(slide.TargetID); err != nil {
				return errors.New("Choose a valid destination record.")
			}
		default:
			return errors.New("Choose a supported slide destination.")
		}
		for _, id := range slide.LocalityIDs {
			if _, err := uuid.Parse(id); err != nil {
				return errors.New("Choose valid service areas.")
			}
		}
	}
	return nil
}

func registerAppHome(mux *http.ServeMux, authSvc *auth.Service, synthetic bool) {
	mux.HandleFunc("GET /api/v1/admin/app-ui/home", requireAdmin(authSvc, getAdminHome))
	mux.HandleFunc("PUT /api/v1/admin/app-ui/home", requireAdmin(authSvc, updateAdminHome))
	mux.HandleFunc("GET /api/v1/app-ui/home", func(w http.ResponseWriter, r *http.Request) {
		getPublicHome(authSvc.DB(), w, r, synthetic)
	})
}

type homeConfigRecord struct {
	Revision  int64            `db:"revision" json:"revision"`
	Draft     json.RawMessage  `db:"draft" json:"draft"`
	Published *json.RawMessage `db:"published" json:"published"`
	Previous  *json.RawMessage `db:"previous" json:"previous"`
}

func getAdminHome(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, _ string) {
	var record homeConfigRecord
	err := db.GetContext(r.Context(), &record, `SELECT revision,draft,published,previous FROM app_home_configuration WHERE id=$1`, appHomeID)
	if errors.Is(err, sql.ErrNoRows) {
		record.Draft, _ = json.Marshal(defaultHomeConfiguration())
	} else if err != nil {
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Home settings are unavailable.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, envelope{"data": record})
}

type homeConfigUpdate struct {
	Revision int64             `json:"revision"`
	Action   string            `json:"action"`
	Config   homeConfiguration `json:"config"`
}

func updateAdminHome(_ *auth.Service, db *database.DB, w http.ResponseWriter, r *http.Request, actor string) {
	var input homeConfigUpdate
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || !errors.Is(decoder.Decode(new(any)), io.EOF) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Send a valid Home configuration.")
		return
	}
	if !slices.Contains([]string{"save", "publish", "restore"}, input.Action) {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Choose a valid publishing action.")
		return
	}
	if input.Action != "restore" {
		// Older admin clients may send pre-8C.4 configs; fill new sections
		// with defaults before validating so publishing never breaks.
		fillMissingHomeSections(&input.Config)
		if err := validateHomeConfiguration(input.Config); err != nil {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
	}
	ctx := r.Context()
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Unable to save Home settings.")
		return
	}
	defer tx.Rollback()
	fail := func() { writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Unable to save Home settings.") }
	encodedDefault, _ := json.Marshal(defaultHomeConfiguration())
	defaultDraft := json.RawMessage(encodedDefault)
	if _, err = tx.ExecContext(ctx, `INSERT INTO app_home_configuration(id,draft) VALUES ($1,$2::jsonb) ON CONFLICT DO NOTHING`, appHomeID, string(defaultDraft)); err != nil {
		fail()
		return
	}
	var record homeConfigRecord
	if err = tx.GetContext(ctx, &record, `SELECT revision,draft,published,previous FROM app_home_configuration WHERE id=$1 FOR UPDATE`, appHomeID); err != nil {
		fail()
		return
	}
	if record.Revision != input.Revision || (input.Action == "restore" && record.Previous == nil) {
		writeError(w, http.StatusConflict, "VERSION_CONFLICT", "Refresh Home settings before applying this change.")
		return
	}
	if input.Action != "restore" {
		for _, slide := range input.Config.Slides {
			key := "home-banner/" + bannerPath.FindStringSubmatch(slide.ImageURL)[1]
			var valid bool
			err = tx.GetContext(ctx, &valid, `SELECT EXISTS(SELECT 1 FROM media_uploads WHERE purpose='home-banner' AND object_key=$1)
				AND NOT EXISTS(SELECT 1 FROM unnest($2::uuid[]) AS area(area_id) WHERE NOT EXISTS(
					SELECT 1 FROM platform_delivery_localities l WHERE l.id=area.area_id AND l.is_active AND l.merchant_discovery_enabled))`, key, slide.LocalityIDs)
			if err != nil {
				fail()
				return
			}
			if valid && input.Action == "publish" && !slide.Paused {
				valid, _, err = homeSlideDestination(ctx, tx, slide, "", "", true, false)
				if err != nil {
					fail()
					return
				}
			}
			if !valid {
				writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "A slide has an unavailable image, service area, or destination.")
				return
			}
		}
	}
	if input.Config.Categories == nil {
		input.Config.Categories = []homeCategory{}
	}
	if input.Config.Slides == nil {
		input.Config.Slides = []homeSlide{}
	}
	encoded, _ := json.Marshal(input.Config)
	candidate := json.RawMessage(encoded)
	switch input.Action {
	case "save":
		record.Draft = candidate
	case "publish":
		record.Draft, record.Published, record.Previous = candidate, &candidate, record.Published
		if record.Previous == nil {
			record.Previous = &defaultDraft
		}
	case "restore":
		record.Draft, record.Published, record.Previous = *record.Previous, record.Previous, record.Published
	}
	record.Revision++
	var published, previous any
	if record.Published != nil {
		published = string(*record.Published)
	}
	if record.Previous != nil {
		previous = string(*record.Previous)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE app_home_configuration SET revision=$2,draft=$3::jsonb,published=$4::jsonb,previous=$5::jsonb WHERE id=$1`,
		appHomeID, record.Revision, string(record.Draft), published, previous); err == nil {
		_, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,target_type,target_id)
			VALUES ($1,$2,'app_home_configuration',$3)`, actor, "app_ui.home."+input.Action, appHomeID)
	}
	if err != nil || tx.Commit() != nil {
		fail()
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, envelope{"data": record})
}

type homeQuery interface {
	GetContext(context.Context, any, string, ...any) error
}

type homeDestination struct {
	ID       string `db:"id"`
	Category string `db:"category_slug"`
}

func homeSlideDestination(ctx context.Context, db homeQuery, slide homeSlide, city, locality string, synthetic, live bool) (bool, homeDestination, error) {
	var join, predicate string
	switch slide.TargetKind {
	case "merchant":
		predicate = "b.id=$1"
	case "product":
		join, predicate = "JOIN products p ON p.business_id=b.id", "p.id=$1 AND p.is_published AND p.pack_parent_id IS NULL"
	case "offer":
		join, predicate = "JOIN offers o ON o.business_id=b.id", "o.id=$1 AND o.status='published' AND (NOT $5 OR (o.starts_at<=now() AND o.ends_at>now()))"
	default:
		return true, homeDestination{}, nil
	}
	query := `SELECT b.id::text, b.category_slug FROM businesses b ` + join + ` WHERE ` + predicate +
		` AND b.status='approved' AND ($2 OR NOT b.is_synthetic)
		AND ($3='' OR lower(btrim(b.city))=lower($3)) AND ($4='' OR lower(btrim(b.locality))=lower($4))`
	args := []any{slide.TargetID, synthetic, city, locality}
	if slide.TargetKind == "offer" {
		args = append(args, live)
	}
	var destination homeDestination
	err := db.GetContext(ctx, &destination, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return false, homeDestination{}, nil
	}
	return err == nil, destination, err
}

func getPublicHome(db *database.DB, w http.ResponseWriter, r *http.Request, synthetic bool) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "no-store")
	var published []byte
	err := db.GetContext(ctx, &published, `SELECT published FROM app_home_configuration WHERE id=$1`, appHomeID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && len(published) == 0) {
		writeJSON(w, http.StatusOK, envelope{"data": nil})
		return
	}
	var cfg homeConfiguration
	if err != nil || json.Unmarshal(published, &cfg) != nil {
		writeError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Home settings are unavailable.")
		return
	}
	fillMissingHomeSections(&cfg)
	localityID := r.URL.Query().Get("locality_id")
	var area struct {
		City string `db:"city"`
		Name string `db:"name"`
	}
	if id, err := uuid.Parse(localityID); err == nil {
		err = db.GetContext(ctx, &area, `SELECT d.name AS city,l.name FROM platform_delivery_localities l
			JOIN platform_districts d ON d.id=l.district_id WHERE l.id=$1 AND l.is_active AND d.is_active AND l.merchant_discovery_enabled`, id)
		if err != nil {
			area.Name = ""
		}
	}
	now := time.Now()
	slides := []homeSlide{}
	for _, slide := range cfg.Slides {
		if slide.Paused || slide.StartsAt.After(now) || !slide.EndsAt.After(now) ||
			(len(slide.LocalityIDs) > 0 && (area.Name == "" || !slices.Contains(slide.LocalityIDs, localityID))) {
			continue
		}
		if area.Name == "" && slices.Contains([]string{"merchant", "product", "offer"}, slide.TargetKind) {
			continue
		}
		valid, destination, err := homeSlideDestination(ctx, db, slide, area.City, area.Name, synthetic, true)
		if err == nil && valid {
			slide.BusinessID = destination.ID
			slide.GroceryProduct = slide.TargetKind == "product" &&
				slices.Contains([]string{"grocery", "kirana", "supermarket"}, destination.Category)
			slide.LocalityIDs = nil
			slides = append(slides, slide)
		}
	}
	cfg.Slides = slides
	writeJSON(w, http.StatusOK, envelope{"data": cfg})
}
