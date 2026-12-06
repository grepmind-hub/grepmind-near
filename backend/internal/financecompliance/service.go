package financecompliance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"grepmind-near/backend/internal/financialledger"
	"grepmind-near/backend/pkg/database"
)

type Service struct {
	db *database.DB
}

func NewService(db *database.DB) *Service {
	return &Service{db: db}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{"code": code, "message": message},
	})
}

func (s *Service) authorizeRead(ctx context.Context, actorID string) error {
	return s.db.Transaction(ctx, func(tx *sqlx.Tx) error {
		return financialledger.AuthorizeReadTx(ctx, tx, actorID)
	})
}

func recordAuditTx(ctx context.Context, tx *sqlx.Tx, entityType, entityID, action, actorID, reason string, meta any) error {
	raw, _ := json.Marshal(meta)
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO compliance_audit_events(
		entity_type, entity_id, action, actor_user_id, reason, metadata
	) VALUES($1, $2::uuid, $3, NULLIF($4,'')::uuid, NULLIF($5,''), $6::jsonb)`,
		entityType, entityID, action, actorID, strings.TrimSpace(reason), string(raw))
	return err
}

func handleAuthOrDBErr(w http.ResponseWriter, err error) {
	if errors.Is(err, financialledger.ErrUnauthorized) {
		writeError(w, http.StatusForbidden, "FORBIDDEN", "Insufficient finance compliance permissions.")
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Compliance record not found.")
		return
	}
	msg := err.Error()
	if strings.Contains(msg, "SELF_APPROVAL_FORBIDDEN") {
		writeError(w, http.StatusForbidden, "SELF_APPROVAL_FORBIDDEN", msg)
		return
	}
	if strings.Contains(msg, "INVALID_STATE") || strings.Contains(msg, "OVERLAP") {
		writeError(w, http.StatusConflict, "CONFLICT", msg)
		return
	}
	writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", msg)
}

// --- Platform Legal Profiles ---

func (s *Service) GetPublicBusinessProfile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var profile struct {
		Version           string               `json:"version" db:"version"`
		LegalName         string               `json:"legal_name" db:"legal_name"`
		TradeName         string               `json:"trade_name" db:"trade_name"`
		RegisteredAddress string               `json:"registered_address" db:"registered_address"`
		Synthetic         bool                 `json:"synthetic" db:"synthetic"`
		Details           publicProfileDetails `json:"public_details" db:"-"`
		Registrations     json.RawMessage      `json:"registrations" db:"registrations"`
	}
	var details []byte
	err := s.db.QueryRowxContext(r.Context(), `SELECT p.id::text,legal_name,trade_name,registered_address,is_synthetic_profile,public_details,
		COALESCE((SELECT jsonb_agg(jsonb_build_object('type',r.registration_type,'number',r.registration_number)
			ORDER BY r.registration_type,r.registration_number) FROM approved_public_platform_registrations r WHERE r.legal_profile_id=p.id),'[]'::jsonb)
		FROM platform_legal_profiles p WHERE status='approved' AND effective_from<=now()
			AND (effective_to IS NULL OR effective_to>now())
			AND (NOT is_synthetic_profile OR $1)
		ORDER BY is_synthetic_profile DESC,approved_at DESC NULLS LAST,id LIMIT 1`, publicProfileQA()).Scan(
		&profile.Version, &profile.LegalName, &profile.TradeName, &profile.RegisteredAddress, &profile.Synthetic, &details, &profile.Registrations)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "BUSINESS_PROFILE_UNAVAILABLE", "An approved business profile is unavailable.")
		return
	}
	if err != nil || json.Unmarshal(details, &profile.Details) != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to load business profile.")
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func publicProfileQA() bool {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	return env == "qa" || env == "test"
}
func (s *Service) ListPlatformLegalProfiles(w http.ResponseWriter, r *http.Request, actorID string) {
	if err := s.authorizeRead(r.Context(), actorID); err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	rows := []map[string]any{}
	qRows, err := s.db.QueryxContext(r.Context(), `SELECT id::text, legal_name, trade_name, entity_type, registered_address, state_code,
		COALESCE(pan,'') AS pan, COALESCE(tan,'') AS tan, COALESCE(cin_or_llpin,'') AS cin_or_llpin,
		COALESCE(ca_reference,'') AS ca_reference, effective_from, effective_to, status,
		COALESCE(rejection_reason,'') AS rejection_reason, created_by::text, COALESCE(approved_by::text,'') AS approved_by,
		approved_at, created_at, public_details::text AS public_details_json,is_synthetic_profile
		FROM platform_legal_profiles ORDER BY created_at DESC LIMIT 50`)
	if err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Failed to load platform legal profiles.")
		return
	}
	defer qRows.Close()
	for qRows.Next() {
		m := map[string]any{}
		if err := qRows.MapScan(m); err == nil {
			rows = append(rows, m)
		}
	}
	writeJSON(w, 200, rows)
}

func (s *Service) CreatePlatformLegalProfile(w http.ResponseWriter, r *http.Request, actorID string) {
	var in struct {
		LegalName         string               `json:"legal_name"`
		TradeName         string               `json:"trade_name"`
		EntityType        string               `json:"entity_type"`
		RegisteredAddress string               `json:"registered_address"`
		StateCode         string               `json:"state_code"`
		PAN               string               `json:"pan"`
		TAN               string               `json:"tan"`
		CinOrLlpin        string               `json:"cin_or_llpin"`
		CAReference       string               `json:"ca_reference"`
		Details           publicProfileDetails `json:"public_details"`
		Synthetic         bool                 `json:"synthetic"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, 400, "INVALID_REQUEST", "Invalid JSON payload.")
		return
	}
	var id string
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeTx(r.Context(), tx, actorID, "finance.configure"); err != nil {
			return err
		}
		if in.Synthetic && !publicProfileQA() {
			return financialledger.ErrUnauthorized
		}
		details, err := in.Details.validatedJSON()
		if err != nil {
			return err
		}
		if err := tx.QueryRowxContext(r.Context(), `INSERT INTO platform_legal_profiles(
			legal_name, trade_name, entity_type, registered_address, state_code, pan, tan, cin_or_llpin, ca_reference, status, created_by,public_details,is_synthetic_profile
		) VALUES($1,$2,$3,$4,$5,NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),NULLIF($9,''),'pending_approval',$10,$11::jsonb,$12)
		RETURNING id::text`,
			strings.TrimSpace(in.LegalName), strings.TrimSpace(in.TradeName), strings.TrimSpace(in.EntityType),
			strings.TrimSpace(in.RegisteredAddress), strings.TrimSpace(in.StateCode),
			strings.ToUpper(strings.TrimSpace(in.PAN)), strings.ToUpper(strings.TrimSpace(in.TAN)),
			strings.TrimSpace(in.CinOrLlpin), strings.TrimSpace(in.CAReference), actorID, string(details), in.Synthetic).Scan(&id); err != nil {
			return err
		}
		return recordAuditTx(r.Context(), tx, "platform_legal_profile", id, "created", actorID, in.CAReference, map[string]any{"legal_name": in.LegalName})
	})
	if err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]string{"id": id, "status": "pending_approval"})
}

func (s *Service) DecidePlatformLegalProfile(w http.ResponseWriter, r *http.Request, actorID, profileID string) {
	if _, err := uuid.Parse(profileID); err != nil {
		writeError(w, 400, "INVALID_ID", "Profile ID must be a UUID.")
		return
	}
	var in struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || (in.Decision != "approved" && in.Decision != "rejected") {
		writeError(w, 400, "INVALID_REQUEST", "Decision must be 'approved' or 'rejected'.")
		return
	}
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeTx(r.Context(), tx, actorID, "finance.configure"); err != nil {
			return err
		}
		var createdBy, status string
		var synthetic bool
		if in.Decision == "approved" {
			if _, err := tx.ExecContext(r.Context(), `SELECT pg_advisory_xact_lock(hashtext('platform_legal_profile_approval'))`); err != nil {
				return err
			}
		}
		if err := tx.QueryRowxContext(r.Context(), `SELECT created_by::text, status,is_synthetic_profile FROM platform_legal_profiles WHERE id=$1 FOR UPDATE`, profileID).Scan(&createdBy, &status, &synthetic); err != nil {
			return err
		}
		if synthetic && !publicProfileQA() {
			return financialledger.ErrUnauthorized
		}
		if createdBy == actorID {
			return errors.New("SELF_APPROVAL_FORBIDDEN: creator cannot approve or reject their own platform legal profile")
		}
		if status != "draft" && status != "pending_approval" {
			return errors.New("INVALID_STATE: profile is not pending approval")
		}
		if in.Decision == "approved" {
			var effectiveAt time.Time
			if err := tx.GetContext(r.Context(), &effectiveAt, "SELECT clock_timestamp()"); err != nil {
				return err
			}
			if _, err := tx.ExecContext(r.Context(), `UPDATE platform_legal_profiles
				SET status='superseded', effective_to=$2, updated_at=$2 WHERE status='approved' AND id<>$1 AND is_synthetic_profile=$3`, profileID, effectiveAt, synthetic); err != nil {
				return err
			}
			if _, err := tx.ExecContext(r.Context(), `UPDATE platform_legal_profiles
				SET status='approved', approved_by=$2, approved_at=$3, effective_from=$3, updated_at=$3 WHERE id=$1`, profileID, actorID, effectiveAt); err != nil {
				return err
			}
		} else {
			if _, err := tx.ExecContext(r.Context(), `UPDATE platform_legal_profiles SET status='rejected', rejection_reason=$2, approved_by=$3, approved_at=now(), updated_at=now() WHERE id=$1`, profileID, strings.TrimSpace(in.Reason), actorID); err != nil {
				return err
			}
		}
		return recordAuditTx(r.Context(), tx, "platform_legal_profile", profileID, in.Decision, actorID, in.Reason, nil)
	})
	if err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"id": profileID, "status": in.Decision})
}

// --- Platform Registrations ---

func (s *Service) ListPlatformRegistrations(w http.ResponseWriter, r *http.Request, actorID string) {
	if err := s.authorizeRead(r.Context(), actorID); err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	regType := strings.TrimSpace(r.URL.Query().Get("type"))
	rows := []map[string]any{}
	qRows, err := s.db.QueryxContext(r.Context(), `SELECT id::text, COALESCE(legal_profile_id::text,'') AS legal_profile_id,
		registration_type, registration_number, issuing_authority, COALESCE(state_code,'') AS state_code,
		issued_at, expires_at, COALESCE(document_object_key,'') AS document_object_key, status,
		COALESCE(rejection_reason,'') AS rejection_reason, created_by::text, COALESCE(approved_by::text,'') AS approved_by,
		approved_at, created_at
		FROM platform_registrations
		WHERE ($1 = '' OR registration_type = $1)
		ORDER BY created_at DESC LIMIT 100`, regType)
	if err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Failed to load platform registrations.")
		return
	}
	defer qRows.Close()
	for qRows.Next() {
		m := map[string]any{}
		if err := qRows.MapScan(m); err == nil {
			rows = append(rows, m)
		}
	}
	writeJSON(w, 200, rows)
}

func (s *Service) CreatePlatformRegistration(w http.ResponseWriter, r *http.Request, actorID string) {
	var in struct {
		LegalProfileID     string `json:"legal_profile_id"`
		RegistrationType   string `json:"registration_type"`
		RegistrationNumber string `json:"registration_number"`
		IssuingAuthority   string `json:"issuing_authority"`
		StateCode          string `json:"state_code"`
		IssuedAt           string `json:"issued_at"`
		ExpiresAt          string `json:"expires_at"`
		DocumentObjectKey  string `json:"document_object_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, 400, "INVALID_REQUEST", "Invalid JSON payload.")
		return
	}
	var id string
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeTx(r.Context(), tx, actorID, "finance.configure"); err != nil {
			return err
		}
		if err := tx.QueryRowxContext(r.Context(), `INSERT INTO platform_registrations(
			legal_profile_id, registration_type, registration_number, issuing_authority, state_code, issued_at, expires_at, document_object_key, status, created_by
		) VALUES(NULLIF($1,'')::uuid,$2,$3,$4,NULLIF($5,''),NULLIF($6,'')::date,NULLIF($7,'')::date,NULLIF($8,''),'pending_verification',$9)
		RETURNING id::text`,
			strings.TrimSpace(in.LegalProfileID), strings.TrimSpace(in.RegistrationType), strings.TrimSpace(in.RegistrationNumber),
			strings.TrimSpace(in.IssuingAuthority), strings.TrimSpace(in.StateCode), strings.TrimSpace(in.IssuedAt),
			strings.TrimSpace(in.ExpiresAt), strings.TrimSpace(in.DocumentObjectKey), actorID).Scan(&id); err != nil {
			return err
		}
		return recordAuditTx(r.Context(), tx, "platform_registration", id, "created", actorID, "", map[string]any{"type": in.RegistrationType})
	})
	if err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]string{"id": id, "status": "pending_verification"})
}

func (s *Service) DecidePlatformRegistration(w http.ResponseWriter, r *http.Request, actorID, regID string) {
	if _, err := uuid.Parse(regID); err != nil {
		writeError(w, 400, "INVALID_ID", "Registration ID must be a UUID.")
		return
	}
	var in struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || (in.Decision != "approved" && in.Decision != "rejected" && in.Decision != "suspended") {
		writeError(w, 400, "INVALID_REQUEST", "Decision must be approved, rejected, or suspended.")
		return
	}
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeTx(r.Context(), tx, actorID, "finance.configure"); err != nil {
			return err
		}
		var createdBy string
		if err := tx.QueryRowxContext(r.Context(), `SELECT created_by::text FROM platform_registrations WHERE id=$1 FOR UPDATE`, regID).Scan(&createdBy); err != nil {
			return err
		}
		if createdBy == actorID && in.Decision == "approved" {
			return errors.New("SELF_APPROVAL_FORBIDDEN: creator cannot approve their own registration")
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE platform_registrations SET status=$2, rejection_reason=NULLIF($3,''), approved_by=$4, approved_at=now(), updated_at=now() WHERE id=$1`, regID, in.Decision, strings.TrimSpace(in.Reason), actorID); err != nil {
			return err
		}
		return recordAuditTx(r.Context(), tx, "platform_registration", regID, in.Decision, actorID, in.Reason, nil)
	})
	if err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"id": regID, "status": in.Decision})
}

// --- Merchant Tax Profiles ---

func (s *Service) ListMerchantTaxProfiles(w http.ResponseWriter, r *http.Request, actorID, businessID string) {
	if businessID == "" {
		if err := s.authorizeRead(r.Context(), actorID); err != nil {
			handleAuthOrDBErr(w, err)
			return
		}
	}
	rows := []map[string]any{}
	qRows, err := s.db.QueryxContext(r.Context(), `SELECT p.id::text, p.business_id::text, b.name AS business_name,
		p.legal_business_name, p.trade_name, p.entity_type, COALESCE(p.pan,'') AS pan, COALESCE(p.gstin,'') AS gstin,
		p.gst_classification, p.is_restaurant, COALESCE(p.enrolment_number,'') AS enrolment_number,
		p.turnover_declaration_minor, p.state_code, p.interstate_allowed, COALESCE(p.agreement_version,'') AS agreement_version,
		p.effective_from, p.effective_to, p.status, COALESCE(p.rejection_reason,'') AS rejection_reason,
		p.created_by::text, COALESCE(p.reviewed_by::text,'') AS reviewed_by, p.reviewed_at, p.created_at
		FROM merchant_tax_profiles p
		JOIN businesses b ON b.id = p.business_id
		WHERE ($1 = '' OR p.business_id = $1::uuid)
		ORDER BY p.created_at DESC LIMIT 100`, businessID)
	if err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Failed to load merchant tax profiles.")
		return
	}
	defer qRows.Close()
	for qRows.Next() {
		m := map[string]any{}
		if err := qRows.MapScan(m); err == nil {
			rows = append(rows, m)
		}
	}
	writeJSON(w, 200, rows)
}

func (s *Service) CreateMerchantTaxProfile(w http.ResponseWriter, r *http.Request, actorID, businessID string, isAdmin bool) {
	var in struct {
		BusinessID               string `json:"business_id"`
		LegalBusinessName        string `json:"legal_business_name"`
		TradeName                string `json:"trade_name"`
		EntityType               string `json:"entity_type"`
		PAN                      string `json:"pan"`
		GSTIN                    string `json:"gstin"`
		GSTClassification        string `json:"gst_classification"`
		IsRestaurant             bool   `json:"is_restaurant"`
		EnrolmentNumber          string `json:"enrolment_number"`
		TurnoverDeclarationMinor *int64 `json:"turnover_declaration_minor"`
		StateCode                string `json:"state_code"`
		InterstateAllowed        bool   `json:"interstate_allowed"`
		AgreementVersion         string `json:"agreement_version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, 400, "INVALID_REQUEST", "Invalid JSON payload.")
		return
	}
	targetBiz := businessID
	if targetBiz == "" {
		targetBiz = strings.TrimSpace(in.BusinessID)
	}
	if _, err := uuid.Parse(targetBiz); err != nil {
		writeError(w, 400, "INVALID_ID", "Valid business_id is required.")
		return
	}
	var id string
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if isAdmin {
			if err := financialledger.AuthorizeTx(r.Context(), tx, actorID, "finance.configure"); err != nil {
				return err
			}
		}
		if err := tx.QueryRowxContext(r.Context(), `INSERT INTO merchant_tax_profiles(
			business_id, legal_business_name, trade_name, entity_type, pan, gstin, gst_classification,
			is_restaurant, enrolment_number, turnover_declaration_minor, state_code, interstate_allowed,
			agreement_version, status, created_by
		) VALUES($1::uuid,$2,$3,$4,NULLIF($5,''),NULLIF($6,''),$7,$8,NULLIF($9,''),$10,$11,$12,NULLIF($13,''),'pending_verification',$14)
		RETURNING id::text`,
			targetBiz, strings.TrimSpace(in.LegalBusinessName), strings.TrimSpace(in.TradeName), strings.TrimSpace(in.EntityType),
			strings.ToUpper(strings.TrimSpace(in.PAN)), strings.ToUpper(strings.TrimSpace(in.GSTIN)), strings.TrimSpace(in.GSTClassification),
			in.IsRestaurant, strings.TrimSpace(in.EnrolmentNumber), in.TurnoverDeclarationMinor,
			strings.TrimSpace(in.StateCode), in.InterstateAllowed, strings.TrimSpace(in.AgreementVersion), actorID).Scan(&id); err != nil {
			return err
		}
		return recordAuditTx(r.Context(), tx, "merchant_tax_profile", id, "created", actorID, "", map[string]any{"business_id": targetBiz, "gst_classification": in.GSTClassification, "is_restaurant": in.IsRestaurant})
	})
	if err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]string{"id": id, "status": "pending_verification"})
}

func (s *Service) DecideMerchantTaxProfile(w http.ResponseWriter, r *http.Request, actorID, profileID string) {
	if _, err := uuid.Parse(profileID); err != nil {
		writeError(w, 400, "INVALID_ID", "Profile ID must be a UUID.")
		return
	}
	var in struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || (in.Decision != "approved" && in.Decision != "rejected" && in.Decision != "suspended") {
		writeError(w, 400, "INVALID_REQUEST", "Decision must be approved, rejected, or suspended.")
		return
	}
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeTx(r.Context(), tx, actorID, "finance.configure"); err != nil {
			return err
		}
		var businessID, createdBy string
		if err := tx.QueryRowxContext(r.Context(), `SELECT business_id::text, created_by::text FROM merchant_tax_profiles WHERE id=$1 FOR UPDATE`, profileID).Scan(&businessID, &createdBy); err != nil {
			return err
		}
		if createdBy == actorID && in.Decision == "approved" {
			return errors.New("SELF_APPROVAL_FORBIDDEN: creator cannot approve their own merchant tax profile")
		}
		if in.Decision == "approved" {
			if _, err := tx.ExecContext(r.Context(), `UPDATE merchant_tax_profiles SET effective_to=now(), status='expired', updated_at=now() WHERE business_id=$1::uuid AND status='approved' AND effective_to IS NULL AND id<>$2::uuid`, businessID, profileID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE merchant_tax_profiles SET status=$2, rejection_reason=NULLIF($3,''), reviewed_by=$4::uuid, reviewed_at=now(), updated_at=now() WHERE id=$1::uuid`, profileID, in.Decision, strings.TrimSpace(in.Reason), actorID); err != nil {
			return err
		}
		return recordAuditTx(r.Context(), tx, "merchant_tax_profile", profileID, in.Decision, actorID, in.Reason, map[string]any{"business_id": businessID})
	})
	if err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"id": profileID, "status": in.Decision})
}

// --- Compliance Licences & Expiry Monitoring ---

func (s *Service) ListLicences(w http.ResponseWriter, r *http.Request, actorID, businessID string) {
	if businessID == "" {
		if err := s.authorizeRead(r.Context(), actorID); err != nil {
			handleAuthOrDBErr(w, err)
			return
		}
	}
	expiringDays, _ := strconv.Atoi(r.URL.Query().Get("expiring_within_days"))
	rows := []map[string]any{}
	qRows, err := s.db.QueryxContext(r.Context(), `SELECT l.id::text, l.owner_type, COALESCE(l.business_id::text,'') AS business_id,
		COALESCE(b.name,'Abashyaka Platform') AS owner_name, l.licence_type, l.licence_number, l.issuing_authority,
		COALESCE(l.category_scope,'') AS category_scope, l.issued_at, l.expires_at,
		COALESCE(l.document_object_key,'') AS document_object_key, l.status, COALESCE(l.rejection_reason,'') AS rejection_reason,
		l.created_by::text, COALESCE(l.reviewed_by::text,'') AS reviewed_by, l.reviewed_at, l.created_at
		FROM compliance_licences l
		LEFT JOIN businesses b ON b.id = l.business_id
		WHERE ($1 = '' OR l.business_id = $1::uuid)
		  AND ($2 <= 0 OR (l.expires_at IS NOT NULL AND l.expires_at <= (CURRENT_DATE + ($2 || ' days')::interval)))
		ORDER BY l.expires_at ASC NULLS LAST, l.created_at DESC LIMIT 150`, businessID, expiringDays)
	if err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Failed to load compliance licences.")
		return
	}
	defer qRows.Close()
	for qRows.Next() {
		m := map[string]any{}
		if err := qRows.MapScan(m); err == nil {
			rows = append(rows, m)
		}
	}
	writeJSON(w, 200, rows)
}

func (s *Service) CreateLicence(w http.ResponseWriter, r *http.Request, actorID, businessID string, isAdmin bool) {
	var in struct {
		OwnerType         string `json:"owner_type"`
		BusinessID        string `json:"business_id"`
		LicenceType       string `json:"licence_type"`
		LicenceNumber     string `json:"licence_number"`
		IssuingAuthority  string `json:"issuing_authority"`
		CategoryScope     string `json:"category_scope"`
		IssuedAt          string `json:"issued_at"`
		ExpiresAt         string `json:"expires_at"`
		DocumentObjectKey string `json:"document_object_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, 400, "INVALID_REQUEST", "Invalid JSON payload.")
		return
	}
	ownerType := strings.TrimSpace(in.OwnerType)
	targetBiz := businessID
	if targetBiz != "" {
		ownerType = "merchant"
	} else if ownerType == "merchant" {
		targetBiz = strings.TrimSpace(in.BusinessID)
	}
	var id string
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if isAdmin {
			if err := financialledger.AuthorizeTx(r.Context(), tx, actorID, "finance.configure"); err != nil {
				return err
			}
		}
		if err := tx.QueryRowxContext(r.Context(), `INSERT INTO compliance_licences(
			owner_type, business_id, licence_type, licence_number, issuing_authority, category_scope, issued_at, expires_at, document_object_key, status, created_by
		) VALUES($1,NULLIF($2,'')::uuid,$3,$4,$5,NULLIF($6,''),NULLIF($7,'')::date,NULLIF($8,'')::date,NULLIF($9,''),'pending_verification',$10)
		RETURNING id::text`,
			ownerType, targetBiz, strings.TrimSpace(in.LicenceType), strings.TrimSpace(in.LicenceNumber),
			strings.TrimSpace(in.IssuingAuthority), strings.TrimSpace(in.CategoryScope), strings.TrimSpace(in.IssuedAt),
			strings.TrimSpace(in.ExpiresAt), strings.TrimSpace(in.DocumentObjectKey), actorID).Scan(&id); err != nil {
			return err
		}
		return recordAuditTx(r.Context(), tx, "compliance_licence", id, "created", actorID, "", map[string]any{"owner_type": ownerType, "licence_type": in.LicenceType})
	})
	if err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]string{"id": id, "status": "pending_verification"})
}

func (s *Service) DecideLicence(w http.ResponseWriter, r *http.Request, actorID, licenceID string) {
	if _, err := uuid.Parse(licenceID); err != nil {
		writeError(w, 400, "INVALID_ID", "Licence ID must be a UUID.")
		return
	}
	var in struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || (in.Decision != "approved" && in.Decision != "rejected" && in.Decision != "suspended") {
		writeError(w, 400, "INVALID_REQUEST", "Decision must be approved, rejected, or suspended.")
		return
	}
	err := s.db.Transaction(r.Context(), func(tx *sqlx.Tx) error {
		if err := financialledger.AuthorizeTx(r.Context(), tx, actorID, "finance.configure"); err != nil {
			return err
		}
		var createdBy string
		if err := tx.QueryRowxContext(r.Context(), `SELECT created_by::text FROM compliance_licences WHERE id=$1 FOR UPDATE`, licenceID).Scan(&createdBy); err != nil {
			return err
		}
		if createdBy == actorID && in.Decision == "approved" {
			return errors.New("SELF_APPROVAL_FORBIDDEN: creator cannot approve their own licence")
		}
		if _, err := tx.ExecContext(r.Context(), `UPDATE compliance_licences SET status=$2, rejection_reason=NULLIF($3,''), reviewed_by=$4::uuid, reviewed_at=now(), updated_at=now() WHERE id=$1::uuid`, licenceID, in.Decision, strings.TrimSpace(in.Reason), actorID); err != nil {
			return err
		}
		return recordAuditTx(r.Context(), tx, "compliance_licence", licenceID, in.Decision, actorID, in.Reason, nil)
	})
	if err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"id": licenceID, "status": in.Decision})
}

func (s *Service) ListComplianceAuditEvents(w http.ResponseWriter, r *http.Request, actorID string) {
	if err := s.authorizeRead(r.Context(), actorID); err != nil {
		handleAuthOrDBErr(w, err)
		return
	}
	rows := []map[string]any{}
	qRows, err := s.db.QueryxContext(r.Context(), `SELECT id::text, entity_type, entity_id::text, action, COALESCE(actor_user_id::text,'') AS actor_user_id, COALESCE(reason,'') AS reason, metadata::text, created_at
		FROM compliance_audit_events ORDER BY created_at DESC LIMIT 100`)
	if err != nil {
		writeError(w, 500, "INTERNAL_ERROR", "Failed to load compliance audit events.")
		return
	}
	defer qRows.Close()
	for qRows.Next() {
		m := map[string]any{}
		if err := qRows.MapScan(m); err == nil {
			rows = append(rows, m)
		}
	}
	writeJSON(w, 200, rows)
}
