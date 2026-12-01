package auth

import (
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v4"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const merchantWebAudience = "abashyaka-merchant-web"

const merchantWebEligibleSQL = `EXISTS (
	SELECT 1 FROM users u JOIN businesses b ON b.status='approved'
	WHERE u.id=c.user_id AND u.status='active' AND
		(b.owner_user_id=u.id OR EXISTS (SELECT 1 FROM business_members m
			WHERE m.business_id=b.id AND m.user_id=u.id AND m.status='active'))
)`

var merchantWebUsername = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{M}\p{N}-]{0,62}[\p{L}\p{M}\p{N}]$`)
var merchantWebNameSeparator = regexp.MustCompile(`[^\p{L}\p{M}\p{N}]+`)

func merchantUsernameForStore(name, code string) string {
	label := strings.Trim(merchantWebNameSeparator.ReplaceAllString(strings.ToLower(name), "-"), "-")
	// A combining mark cannot start the login identifier.
	for label != "" {
		r, size := utf8.DecodeRuneInString(label)
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			break
		}
		label = label[size:]
	}
	runes := []rune(label)
	if len(runes) > 28 {
		label = strings.TrimRight(string(runes[:28]), "-")
	}
	if label == "" {
		label = "store"
	}
	return label + "-" + strings.ToLower(code)
}

// A valid, fixed bcrypt digest keeps verification work comparable for unknown
// usernames. It cannot authenticate a user because the credential must exist.
const merchantWebDummyHash = "$2a$10$OC.hUSF9Eqrw7P22XKYzYuQETj6NgtvZ3JgZB43AWOgvGJhjXdfSi"

func IsMerchantWebSession(claims *jwt.RegisteredClaims) bool {
	return claims != nil && claims.VerifyAudience(merchantWebAudience, true)
}

func (s *Service) ValidateMerchantRequest(r *http.Request, token string) (*jwt.RegisteredClaims, error) {
	path := r.URL.Path
	businessScope := r.URL.Query().Get("business_id") != "" && r.URL.Query().Get("user_id") == "" &&
		r.URL.Query().Get("request_id") == ""
	allowed := strings.HasPrefix(path, "/api/v1/merchant/") ||
		((path == "/api/v1/events" || path == "/api/v1/notifications") && businessScope) ||
		(strings.HasPrefix(path, "/api/v1/notifications/") && strings.HasSuffix(path, "/read"))
	return s.validateAccessToken(r.Context(), token, allowed)
}

func (s *Service) MerchantWebLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if s == nil || s.db == nil {
		writeError(w, 503, "SIGN_IN_UNAVAILABLE", "Merchant Web sign-in is temporarily unavailable.")
		return
	}
	var body struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		NewPassword string `json:"new_password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&body); err != nil {
		writeError(w, 400, "INVALID_REQUEST", "Enter your username and password.")
		return
	}
	username := strings.ToLower(strings.TrimSpace(body.Username))
	now := s.now()
	if !s.merchantWebLimits.allow("merchant-web-ip", remoteIP(r), now, 60, 15*time.Minute) ||
		!s.merchantWebLimits.allow("merchant-web-user", hashToken(username), now, 10, 15*time.Minute) {
		writeError(w, 429, "TOO_MANY_ATTEMPTS", "Too many sign-in attempts. Try again later.")
		return
	}
	invalid := func() { writeError(w, 401, "INVALID_CREDENTIALS", "Invalid or expired username or password.") }
	unavailable := func() { writeError(w, 503, "SIGN_IN_UNAVAILABLE", "Merchant Web sign-in is temporarily unavailable.") }
	if !merchantWebUsername.MatchString(username) || len(body.Password) == 0 || len(body.Password) > 72 {
		invalid()
		return
	}
	ctx := r.Context()
	var userID, phone, name, version, digest string
	var temporaryUntil sql.NullTime
	err := s.db.QueryRowxContext(ctx, `SELECT u.id::text,u.phone_e164,COALESCE(u.display_name,''),
		c.version::text,c.password_hash,c.temporary_until
		FROM merchant_web_credentials c JOIN users u ON u.id=c.user_id
		WHERE c.username=$1 AND c.revoked_at IS NULL AND `+merchantWebEligibleSQL, username).
		Scan(&userID, &phone, &name, &version, &digest, &temporaryUntil)
	if errors.Is(err, sql.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword([]byte(merchantWebDummyHash), []byte(body.Password))
		invalid()
		return
	}
	if err != nil {
		unavailable()
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(digest), []byte(body.Password)) != nil ||
		(temporaryUntil.Valid && !temporaryUntil.Time.After(now)) {
		invalid()
		return
	}
	if temporaryUntil.Valid && body.NewPassword == "" {
		writeJSON(w, 200, envelope{"data": map[string]bool{"password_change_required": true}})
		return
	}
	var replacement []byte
	if body.NewPassword != "" {
		if !temporaryUntil.Valid || utf8.RuneCountInString(body.NewPassword) < 8 ||
			len(body.NewPassword) > 72 || body.Password == body.NewPassword || strings.TrimSpace(body.NewPassword) == "" {
			writeError(w, 400, "INVALID_PASSWORD", "Choose a different password with at least 8 characters and at most 72 bytes.")
			return
		}
		replacement, err = bcrypt.GenerateFromPassword([]byte(body.NewPassword), bcrypt.DefaultCost)
		if err != nil {
			unavailable()
			return
		}
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		unavailable()
		return
	}
	defer tx.Rollback()
	// Lock the credential version to serialize setup with reset and revocation.
	var currentVersion string
	err = tx.GetContext(ctx, &currentVersion, `SELECT c.version::text FROM merchant_web_credentials c
		WHERE c.user_id=$1 AND c.version=$2 AND c.revoked_at IS NULL
		AND (c.temporary_until IS NULL OR c.temporary_until>$3)
		AND `+merchantWebEligibleSQL+` FOR UPDATE`, userID, version, s.now())
	if errors.Is(err, sql.ErrNoRows) {
		invalid()
		return
	}
	if err != nil {
		unavailable()
		return
	}
	if replacement != nil {
		version = uuid.NewString()
		if _, err = tx.ExecContext(ctx, `UPDATE merchant_web_credentials SET password_hash=$1,
			version=$2,temporary_until=NULL WHERE user_id=$3`, string(replacement), version, userID); err != nil {
			unavailable()
			return
		}
	}
	access, refresh, err := s.issueScopedTokensTx(ctx, tx, userID, r.UserAgent(), remoteIP(r), version)
	if err != nil || tx.Commit() != nil {
		unavailable()
		return
	}
	writeJSON(w, 200, envelope{"data": map[string]any{
		"access_token": access, "refresh_token": refresh,
		"user": map[string]string{"id": userID, "phone_e164": phone, "display_name": name},
	}})
}

type merchantWebMember struct {
	UserID   string `json:"user_id" db:"user_id"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Username string `json:"username"`
	Status   string `json:"status"`
}

const merchantWebMembersSQL = `
	WITH members AS (
		SELECT b.owner_user_id AS user_id,'owner' AS role FROM businesses b WHERE b.id=$1
		UNION ALL
		SELECT m.user_id,m.role FROM business_members m JOIN businesses b ON b.id=m.business_id
		WHERE b.id=$1 AND m.status='active' AND m.user_id<>b.owner_user_id
	)
`

func (s *Service) AdminMerchantWebCredentials(w http.ResponseWriter, r *http.Request, actorID string) {
	w.Header().Set("Cache-Control", "no-store")
	businessID := r.PathValue("id")
	if _, err := uuid.Parse(businessID); err != nil {
		writeError(w, 400, "INVALID_BUSINESS", "Choose a valid merchant.")
		return
	}
	ctx := r.Context()
	unavailable := func() {
		writeError(w, 503, "WEB_ACCESS_UNAVAILABLE", "Merchant Web access could not be updated. Try again.")
	}
	if r.Method == http.MethodGet {
		members := []merchantWebMember{}
		err := s.db.SelectContext(ctx, &members, merchantWebMembersSQL+`
			SELECT u.id::text AS user_id,COALESCE(NULLIF(u.display_name,''),u.phone_e164) AS name,
			m.role,COALESCE(c.username,'') AS username,CASE
				WHEN c.user_id IS NULL THEN 'unissued' WHEN c.revoked_at IS NOT NULL THEN 'revoked'
				WHEN c.temporary_until<=$2 THEN 'expired' WHEN c.temporary_until IS NOT NULL THEN 'temporary'
				ELSE 'active' END AS status
			FROM members m JOIN users u ON u.id=m.user_id AND u.status='active'
			LEFT JOIN merchant_web_credentials c ON c.user_id=u.id ORDER BY m.role,u.display_name,u.id
		`, businessID, s.now())
		if err != nil {
			unavailable()
			return
		}
		writeJSON(w, 200, envelope{"data": members})
		return
	}
	memberID, err := uuid.Parse(r.PathValue("userId"))
	if err != nil {
		writeError(w, 400, "INVALID_MEMBER", "Choose a valid merchant member.")
		return
	}
	userID := memberID.String()
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		unavailable()
		return
	}
	defer tx.Rollback()
	var allowed bool
	err = tx.GetContext(ctx, &allowed, merchantWebMembersSQL+`SELECT EXISTS(
		SELECT 1 FROM members m JOIN users u ON u.id=m.user_id JOIN businesses b ON b.id=$1
		WHERE u.id=$2 AND ($3 OR (b.status='approved' AND u.status='active'))
	)`, businessID, userID, r.Method == http.MethodDelete)
	if err != nil {
		unavailable()
		return
	}
	if !allowed {
		writeError(w, 403, "INVALID_MEMBER", "Choose an active member of an approved merchant.")
		return
	}
	now := s.now()
	action := "merchant_web.reset"
	data := map[string]any{"user_id": userID}
	if r.Method == http.MethodDelete {
		action = "merchant_web.revoked"
		_, err = tx.ExecContext(ctx, `UPDATE merchant_web_credentials SET revoked_at=$1,version=$2
			WHERE user_id=$3 AND revoked_at IS NULL`, now, uuid.NewString(), userID)
		data["status"] = "revoked"
	} else {
		var randomPassword [9]byte
		if _, err := rand.Read(randomPassword[:]); err != nil {
			unavailable()
			return
		}
		password := base64.RawURLEncoding.EncodeToString(randomPassword[:])
		digest, hashErr := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if hashErr != nil {
			unavailable()
			return
		}
		var name, code, ownerID string
		if err := tx.QueryRowContext(ctx, `SELECT name,merchant_code,owner_user_id::text FROM businesses WHERE id=$1`,
			businessID).Scan(&name, &code, &ownerID); err != nil {
			unavailable()
			return
		}
		username := merchantUsernameForStore(name, code)
		var alreadyUsed bool
		if err := tx.GetContext(ctx, &alreadyUsed, `SELECT EXISTS(
			SELECT 1 FROM merchant_web_credentials WHERE username=$1 AND user_id<>$2
		)`, username, userID); err != nil {
			unavailable()
			return
		}
		if userID != ownerID || alreadyUsed {
			username += "-" + userID[:8]
		}
		expires := now.Add(24 * time.Hour)
		err = tx.GetContext(ctx, &username, `INSERT INTO merchant_web_credentials
			(user_id,username,password_hash,version,temporary_until) VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT(user_id) DO UPDATE SET password_hash=EXCLUDED.password_hash,version=EXCLUDED.version,
			username=CASE WHEN merchant_web_credentials.username ~ '^merchant-[a-f0-9]{32}$'
				THEN EXCLUDED.username ELSE merchant_web_credentials.username END,
			temporary_until=EXCLUDED.temporary_until,revoked_at=NULL RETURNING username`,
			userID, username, string(digest), uuid.NewString(), expires)
		data["username"], data["temporary_password"], data["expires_at"] = username, password, expires
	}
	if err == nil {
		_, err = tx.ExecContext(ctx, `INSERT INTO audit_logs(actor_user_id,action,target_type,target_id,reason)
			VALUES($1,$2,'merchant_web_user',$3,$4)`, actorID, action, userID, businessID)
	}
	if err != nil || tx.Commit() != nil {
		unavailable()
		return
	}
	writeJSON(w, 200, envelope{"data": data})
}
