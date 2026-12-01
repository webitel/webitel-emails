// Package postgres implements service storage contracts using PostgreSQL.
package postgres

import (
	"context"
	"database/sql"
	stderrors "errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	kiterrors "github.com/webitel/webitel-go-kit/pkg/errors"

	"github.com/webitel/webitel-emails/internal/model"
	"github.com/webitel/webitel-emails/internal/store"
)

// emailProfileFields maps each top-level API field to its read columns in projection order.
// Credentials are never listed; only their presence is exposed.
var emailProfileFields = []struct {
	name    string
	columns []string
}{
	{"id", []string{"p.id"}},
	{"domain_id", []string{"p.domain_id"}},
	{"name", []string{"p.name"}},
	{"description", []string{"p.description"}},
	{"enabled", []string{"p.enabled"}},
	{"email_address", []string{"p.email_address"}},
	{"sender_name", []string{"p.sender_name"}},
	{"reply_to", []string{"p.reply_to"}},
	{"signature", []string{"p.signature"}},
	{"allow_send", []string{"p.allow_send"}},
	{"schema", []string{"p.flow_id", "flow_schema.name AS flow_name"}},
	{"created_at", []string{"p.created_at"}},
	{"created_by", []string{"p.created_by", "COALESCE(created_by.name, created_by.username) AS created_by_name"}},
	{"updated_at", []string{"p.updated_at"}},
	{"updated_by", []string{"p.updated_by", "COALESCE(updated_by.name, updated_by.username) AS updated_by_name"}},
	{"imap", []string{"p.imap_host", "p.imap_port", "p.imap_security", "p.mailbox", "p.fetch_interval_seconds"}},
	{"smtp", []string{"p.smtp_host", "p.smtp_port", "p.smtp_security"}},
	{"auth", []string{
		"p.username", "p.auth_type", "p.oauth_provider", "p.oauth_client_id",
		"p.oauth_refresh_token IS NOT NULL AS oauth_connected",
		"p.password IS NOT NULL AS password_set",
		"p.oauth_client_secret IS NOT NULL AS oauth_client_secret_set",
	}},
	{"connection", []string{"p.connection_state", "p.last_successful_connection_at", "p.connection_error"}},
}

// emailProfileColumns is the full read projection used by single-profile reads.
var emailProfileColumns = emailProfileProjection(nil)

const emailProfileJoins = `
LEFT JOIN directory.wbt_user created_by ON created_by.id = p.created_by
LEFT JOIN directory.wbt_user updated_by ON updated_by.id = p.updated_by
LEFT JOIN flow.acr_routing_scheme flow_schema ON flow_schema.id = p.flow_id AND flow_schema.domain_id = p.domain_id`

// emailProfileProjection selects the requested known fields plus id; unknown and
// repeated names are ignored, and no known field means the full projection.
func emailProfileProjection(fields []string) string {
	requested := make(map[string]bool, len(fields))
	for _, field := range fields {
		requested[strings.TrimSpace(field)] = true
	}

	selectAll := true
	for _, field := range emailProfileFields {
		if requested[field.name] {
			selectAll = false

			break
		}
	}

	columns := make([]string, 0, len(emailProfileFields)+2)
	for _, field := range emailProfileFields {
		if selectAll || field.name == "id" || requested[field.name] {
			columns = append(columns, field.columns...)
		}
	}

	return strings.Join(columns, ", ")
}

func emailProfileSelect(columns string) string {
	return "SELECT " + columns + "\nFROM email.profile p" + emailProfileJoins
}

const (
	defaultEmailProfilePage = 1
	defaultEmailProfileSize = 10
	maxEmailProfileSize     = 5000
)

var emailProfileSortFields = map[string]string{
	"id":               "p.id",
	"name":             "p.name",
	"email_address":    "p.email_address",
	"enabled":          "p.enabled",
	"connection.state": "p.connection_state",
	"created_at":       "p.created_at",
	"updated_at":       "p.updated_at",
}

type emailProfileStore struct {
	db Querier
}

var _ store.EmailProfileStore = (*emailProfileStore)(nil)

// NewEmailProfileStore creates an Email Profile store over the shared database connection.
func NewEmailProfileStore(db Querier) *emailProfileStore {
	return &emailProfileStore{db: db}
}

// emailProfileRecord is the flat SQL scan target. Nullable database values are
// converted to domain-friendly zero values or pointers by mapEmailProfile.
type emailProfileRecord struct {
	ID       int64 `db:"id"`
	DomainID int64 `db:"domain_id"`

	Name        string `db:"name"`
	Description string `db:"description"`
	Enabled     bool   `db:"enabled"`

	EmailAddress string `db:"email_address"`
	SenderName   string `db:"sender_name"`
	ReplyTo      string `db:"reply_to"`
	Signature    string `db:"signature"`
	AllowSend    bool   `db:"allow_send"`

	IMAPHost             string `db:"imap_host"`
	IMAPPort             int32  `db:"imap_port"`
	IMAPSecurity         string `db:"imap_security"`
	SMTPHost             string `db:"smtp_host"`
	SMTPPort             int32  `db:"smtp_port"`
	SMTPSecurity         string `db:"smtp_security"`
	Username             string `db:"username"`
	Mailbox              string `db:"mailbox"`
	FetchIntervalSeconds int32  `db:"fetch_interval_seconds"`

	FlowID         sql.NullInt64  `db:"flow_id"`
	FlowName       sql.NullString `db:"flow_name"`
	AuthType       string         `db:"auth_type"`
	OAuthProvider  sql.NullString `db:"oauth_provider"`
	OAuthClientID  sql.NullString `db:"oauth_client_id"`
	OAuthConnected bool           `db:"oauth_connected"`
	PasswordSet    bool           `db:"password_set"`
	SecretSet      bool           `db:"oauth_client_secret_set"`

	ConnectionState            string         `db:"connection_state"`
	LastSuccessfulConnectionAt sql.NullTime   `db:"last_successful_connection_at"`
	ConnectionError            sql.NullString `db:"connection_error"`

	CreatedAt     time.Time      `db:"created_at"`
	CreatedByID   sql.NullInt64  `db:"created_by"`
	CreatedByName sql.NullString `db:"created_by_name"`
	UpdatedAt     time.Time      `db:"updated_at"`
	UpdatedByID   sql.NullInt64  `db:"updated_by"`
	UpdatedByName sql.NullString `db:"updated_by_name"`
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *emailProfileStore) Locate(ctx context.Context, domainID, id int64) (*model.EmailProfile, error) {
	return s.LocateFields(ctx, domainID, id, nil)
}

func (s *emailProfileStore) LocateFields(ctx context.Context, domainID, id int64, fields []string) (*model.EmailProfile, error) {
	return collectEmailProfile(s.db.Query(
		ctx,
		emailProfileSelect(emailProfileProjection(fields))+" WHERE p.domain_id = $1 AND p.id = $2",
		domainID,
		id,
	))
}

func (s *emailProfileStore) List(ctx context.Context, domainID int64, filter model.EmailProfileFilter) ([]*model.EmailProfile, bool, error) {
	query := emailProfileSelect(emailProfileProjection(filter.Fields)) + " WHERE p.domain_id = $1"
	args := []any{domainID}

	if search := strings.TrimSpace(filter.Query); search != "" {
		args = append(args, likePattern(search))
		match := fmt.Sprintf(" ILIKE $%d ESCAPE '\\'", len(args))
		query += " AND (p.name" + match + " OR p.description" + match + " OR p.email_address" + match + ")"
	}

	query += " ORDER BY " + emailProfileOrderBy(filter.Sort)

	page, size := emailProfilePaging(filter.Page, filter.Size)
	if size > 0 {
		args = append(args, size+1)
		query += fmt.Sprintf(" LIMIT $%d", len(args))

		args = append(args, int64(page-1)*int64(size))
		query += fmt.Sprintf(" OFFSET $%d", len(args))
	}

	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, false, err
	}
	records, err := pgx.CollectRows(rows, pgx.RowToAddrOfStructByNameLax[emailProfileRecord])
	if err != nil {
		return nil, false, err
	}

	profiles := make([]*model.EmailProfile, 0, len(records))
	for _, record := range records {
		profiles = append(profiles, mapEmailProfile(record))
	}

	if size > 0 && len(profiles) > size {
		return profiles[:size], true, nil
	}

	return profiles, false, nil
}

func (s *emailProfileStore) Create(ctx context.Context, params store.CreateEmailProfileParams) (*model.EmailProfile, error) {
	const query = `
INSERT INTO email.profile (
    domain_id,
    name,
    description,
    enabled,
    email_address,
    sender_name,
    reply_to,
    signature,
    allow_send,
    imap_host,
    imap_port,
    imap_security,
    smtp_host,
    smtp_port,
    smtp_security,
    username,
    password,
    mailbox,
    fetch_interval_seconds,
    flow_id,
    auth_type,
    oauth_provider,
    oauth_client_id,
    oauth_client_secret,
    created_by,
    updated_by
) VALUES (
    @domain_id,
    @name,
    @description,
    @enabled,
    @email_address,
    @sender_name,
    @reply_to,
    @signature,
    @allow_send,
    @imap_host,
    @imap_port,
    @imap_security,
    @smtp_host,
    @smtp_port,
    @smtp_security,
    @username,
    @password,
    @mailbox,
    @fetch_interval_seconds,
    @flow_id,
    @auth_type,
    @oauth_provider,
    @oauth_client_id,
    @oauth_client_secret,
    @user_id,
    @user_id
)
RETURNING *`

	args := emailProfileWriteArgs(params.Profile)
	args["domain_id"] = params.DomainID
	args["password"] = params.Password
	args["oauth_client_secret"] = params.OAuthClientSecret
	args["user_id"] = nullIfZero(params.UserID)

	return s.writeReturning(ctx, query, args)
}

func (s *emailProfileStore) Update(ctx context.Context, params store.UpdateEmailProfileParams) (*model.EmailProfile, error) {
	// A nil secret keeps the stored one only while the auth settings it belongs to stay.
	const query = `
UPDATE email.profile SET
    name = @name,
    description = @description,
    enabled = @enabled,
    email_address = @email_address,
    sender_name = @sender_name,
    reply_to = @reply_to,
    signature = @signature,
    allow_send = @allow_send,
    imap_host = @imap_host,
    imap_port = @imap_port,
    imap_security = @imap_security,
    smtp_host = @smtp_host,
    smtp_port = @smtp_port,
    smtp_security = @smtp_security,
    username = @username,
    password = CASE WHEN @auth_type = 'basic' THEN COALESCE(@password, password) ELSE NULL END,
    mailbox = @mailbox,
    fetch_interval_seconds = @fetch_interval_seconds,
    flow_id = @flow_id,
    auth_type = @auth_type,
    oauth_provider = @oauth_provider,
    oauth_client_id = @oauth_client_id,
    oauth_client_secret = CASE
        WHEN @auth_type <> 'oauth2' THEN NULL
        WHEN oauth_provider IS NOT DISTINCT FROM @oauth_provider
            AND oauth_client_id IS NOT DISTINCT FROM @oauth_client_id
            THEN COALESCE(@oauth_client_secret, oauth_client_secret)
        ELSE @oauth_client_secret
    END,
    oauth_refresh_token = CASE
        WHEN @auth_type = 'oauth2'
            AND oauth_provider IS NOT DISTINCT FROM @oauth_provider
            AND oauth_client_id IS NOT DISTINCT FROM @oauth_client_id
            THEN oauth_refresh_token
        ELSE NULL
    END,
    updated_at = now(),
    updated_by = @user_id
WHERE domain_id = @domain_id AND id = @id AND updated_at = @version
RETURNING *`

	args := emailProfileWriteArgs(params.Profile)
	args["domain_id"] = params.DomainID
	args["id"] = params.ID
	args["version"] = params.Version
	args["password"] = params.Password
	args["oauth_client_secret"] = params.OAuthClientSecret
	args["user_id"] = nullIfZero(params.UserID)

	return s.writeReturning(ctx, query, args)
}

// emailProfileWriteArgs names the writable settings shared by Create and Update.
func emailProfileWriteArgs(profile *model.EmailProfile) pgx.NamedArgs {
	return pgx.NamedArgs{
		"name":                   profile.Name,
		"description":            profile.Description,
		"enabled":                profile.Enabled,
		"email_address":          profile.EmailAddress,
		"sender_name":            profile.SenderName,
		"reply_to":               profile.ReplyTo,
		"signature":              profile.Signature,
		"allow_send":             profile.AllowSend,
		"imap_host":              profile.IMAPHost,
		"imap_port":              profile.IMAPPort,
		"imap_security":          profile.IMAPSecurity,
		"smtp_host":              profile.SMTPHost,
		"smtp_port":              profile.SMTPPort,
		"smtp_security":          profile.SMTPSecurity,
		"username":               profile.Username,
		"mailbox":                profile.Mailbox,
		"fetch_interval_seconds": profile.FetchIntervalSeconds,
		"flow_id":                nullableInt64(profile.FlowID),
		"auth_type":              profile.AuthType,
		"oauth_provider":         nullIfEmpty(string(profile.OAuthProvider)),
		"oauth_client_id":        nullIfEmpty(profile.OAuthClientID),
	}
}

func (s *emailProfileStore) GetPassword(ctx context.Context, domainID, id int64) ([]byte, error) {
	const query = `SELECT password FROM email.profile WHERE domain_id = $1 AND id = $2`

	var password []byte
	if err := s.db.QueryRow(ctx, query, domainID, id).Scan(&password); err != nil {
		if stderrors.Is(err, pgx.ErrNoRows) {
			return nil, kiterrors.NotFound(
				"email profile does not exist or access is denied",
				kiterrors.WithID("store.email_profile.not_found"),
				kiterrors.WithCause(err),
			)
		}

		return nil, err
	}

	return password, nil
}

func (s *emailProfileStore) GetOAuthCredentials(ctx context.Context, domainID, id int64) (*store.EmailProfileOAuthCredentials, error) {
	const query = `
SELECT oauth_client_secret, oauth_refresh_token
FROM email.profile
WHERE domain_id = $1 AND id = $2`

	credentials := new(store.EmailProfileOAuthCredentials)
	if err := s.db.QueryRow(ctx, query, domainID, id).Scan(
		&credentials.ClientSecret,
		&credentials.RefreshToken,
	); err != nil {
		if stderrors.Is(err, pgx.ErrNoRows) {
			return nil, kiterrors.NotFound(
				"email profile does not exist or access is denied",
				kiterrors.WithID("store.email_profile.not_found"),
				kiterrors.WithCause(err),
			)
		}

		return nil, err
	}

	return credentials, nil
}

func (s *emailProfileStore) SetOAuthRefreshToken(
	ctx context.Context,
	domainID, id int64,
	refreshToken []byte,
) error {
	// updated_at also invalidates any IMAP session cached against the old token version.
	const query = `
UPDATE email.profile
SET oauth_refresh_token = $1,
    updated_at = now()
WHERE domain_id = $2 AND id = $3
RETURNING id`

	var updatedID int64
	if err := s.db.QueryRow(ctx, query, refreshToken, domainID, id).Scan(&updatedID); err != nil {
		if stderrors.Is(err, pgx.ErrNoRows) {
			return kiterrors.NotFound(
				"email profile does not exist or access is denied",
				kiterrors.WithID("store.email_profile.not_found"),
				kiterrors.WithCause(err),
			)
		}

		return err
	}

	return nil
}

func (s *emailProfileStore) SetOAuthRefreshTokenAndState(
	ctx context.Context,
	domainID, id int64,
	refreshToken []byte,
	state model.EmailConnectionState,
) (*model.EmailProfile, error) {
	// updated_at also invalidates any IMAP session cached against the old token version,
	// so a revoked (Disconnect) or replaced authorization stops an already-open session.
	const query = `
UPDATE email.profile SET
    oauth_refresh_token = $1,
    connection_state = $2,
    connection_error = NULL,
    updated_at = now()
WHERE domain_id = $3 AND id = $4
RETURNING *`

	return s.writeReturning(ctx, query, refreshToken, state, domainID, id)
}

func (s *emailProfileStore) SetConnectionResult(ctx context.Context, domainID, id int64, state model.EmailConnectionState, connectionError string, successful bool) error {
	const query = `
UPDATE email.profile SET
    connection_state = $1,
    last_successful_connection_at = CASE
        WHEN $2 THEN now()
        ELSE last_successful_connection_at
    END,
    connection_error = NULLIF($3, '')
WHERE domain_id = $4 AND id = $5
RETURNING id`

	var updatedID int64
	if err := s.db.QueryRow(
		ctx,
		query,
		state,
		successful,
		connectionError,
		domainID,
		id,
	).Scan(&updatedID); err != nil {
		if stderrors.Is(err, pgx.ErrNoRows) {
			return kiterrors.NotFound(
				"email profile does not exist or access is denied",
				kiterrors.WithID("store.email_profile.not_found"),
				kiterrors.WithCause(err),
			)
		}

		return err
	}

	return nil
}

func (s *emailProfileStore) Delete(ctx context.Context, domainID, id int64) (*model.EmailProfile, error) {
	const query = `
DELETE FROM email.profile
WHERE domain_id = $1 AND id = $2
RETURNING *`

	profile, err := s.writeReturning(ctx, query, domainID, id)
	if err != nil {
		// Threads and Messages reference the profile with ON DELETE RESTRICT so
		// that removing a mailbox never erases its conversation history.
		if isConstraintViolation(err, foreignKeyViolation, "thread_profile_fk", "message_profile_fk") {
			return nil, store.ErrEmailProfileHasHistory
		}

		return nil, err
	}

	return profile, nil
}

// writeReturning wraps a write in a CTE and reads the changed row through the
// same safe projection and scanner used by Locate and List.
func (s *emailProfileStore) writeReturning(ctx context.Context, query string, args ...any) (*model.EmailProfile, error) {
	readBackQuery := "WITH p AS (" + query + ") SELECT " + emailProfileColumns +
		" FROM p" + emailProfileJoins

	return collectEmailProfile(s.db.Query(ctx, readBackQuery, args...))
}

func nullableInt64(value *int64) any {
	if value == nil {
		return nil
	}

	return *value
}

// nullIfEmpty stores an absent optional text as NULL instead of an empty string,
// so partial indexes and checks see it as missing.
func nullIfEmpty(value string) any {
	if value == "" {
		return nil
	}

	return value
}

func nullIfZero(value int64) any {
	if value == 0 {
		return nil
	}

	return value
}

// emailProfilePaging applies API defaults and caps one database request.
// A negative size deliberately disables pagination.
func emailProfilePaging(page, size int32) (int, int) {
	resolvedPage := int(page)
	if resolvedPage <= 0 {
		resolvedPage = defaultEmailProfilePage
	}

	resolvedSize := int(size)
	switch {
	case resolvedSize < 0:
		return defaultEmailProfilePage, -1
	case resolvedSize == 0:
		resolvedSize = defaultEmailProfileSize
	case resolvedSize > maxEmailProfileSize:
		resolvedSize = maxEmailProfileSize
	}

	return resolvedPage, resolvedSize
}

// emailProfileOrderBy accepts only known fields, preventing user-provided SQL
// identifiers from reaching ORDER BY. ID is appended for stable pagination.
func emailProfileOrderBy(sort string) string {
	criteria := strings.Split(sort, ",")
	orderBy := make([]string, 0, len(criteria)+1)
	hasID := false

	for _, criterion := range criteria {
		criterion = strings.TrimSpace(criterion)
		if criterion == "" {
			continue
		}

		direction := "ASC"
		switch criterion[0] {
		case '+':
			criterion = criterion[1:]
		case '-':
			criterion = criterion[1:]
			direction = "DESC"
		}

		field := strings.TrimSpace(criterion)
		column, ok := emailProfileSortFields[field]
		if !ok {
			continue
		}

		orderBy = append(orderBy, column+" "+direction)
		hasID = hasID || field == "id"
	}

	if len(orderBy) == 0 {
		return "p.name ASC, p.id ASC"
	}

	if !hasID {
		orderBy = append(orderBy, "p.id ASC")
	}

	return strings.Join(orderBy, ", ")
}

// collectEmailProfile reads the one profile a query returns; none is a not-found error.
func collectEmailProfile(rows pgx.Rows, err error) (*model.EmailProfile, error) {
	if err != nil {
		return nil, err
	}

	record, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByNameLax[emailProfileRecord])
	if err != nil {
		if stderrors.Is(err, pgx.ErrNoRows) {
			return nil, kiterrors.NotFound(
				"email profile does not exist or access is denied",
				kiterrors.WithID("store.email_profile.not_found"),
				kiterrors.WithCause(err),
			)
		}

		return nil, err
	}

	return mapEmailProfile(record), nil
}

func mapEmailProfile(record *emailProfileRecord) *model.EmailProfile {
	profile := &model.EmailProfile{
		ID:                         record.ID,
		DomainID:                   record.DomainID,
		Name:                       record.Name,
		Description:                record.Description,
		Enabled:                    record.Enabled,
		EmailAddress:               record.EmailAddress,
		SenderName:                 record.SenderName,
		ReplyTo:                    record.ReplyTo,
		Signature:                  record.Signature,
		AllowSend:                  record.AllowSend,
		IMAPHost:                   record.IMAPHost,
		IMAPPort:                   record.IMAPPort,
		IMAPSecurity:               model.EmailConnectionSecurity(record.IMAPSecurity),
		SMTPHost:                   record.SMTPHost,
		SMTPPort:                   record.SMTPPort,
		SMTPSecurity:               model.EmailConnectionSecurity(record.SMTPSecurity),
		Username:                   record.Username,
		Mailbox:                    record.Mailbox,
		FetchIntervalSeconds:       record.FetchIntervalSeconds,
		AuthType:                   model.EmailAuthType(record.AuthType),
		OAuthProvider:              model.EmailOAuthProvider(record.OAuthProvider.String),
		OAuthClientID:              record.OAuthClientID.String,
		OAuthConnected:             record.OAuthConnected,
		PasswordSet:                record.PasswordSet,
		OAuthClientSecretSet:       record.SecretSet,
		FlowName:                   record.FlowName.String,
		ConnectionState:            model.EmailConnectionState(record.ConnectionState),
		LastSuccessfulConnectionAt: nullTimeValue(record.LastSuccessfulConnectionAt),
		ConnectionError:            record.ConnectionError.String,
		CreatedAt:                  record.CreatedAt,
		CreatedBy:                  lookupValue(record.CreatedByID, record.CreatedByName),
		UpdatedAt:                  record.UpdatedAt,
		UpdatedBy:                  lookupValue(record.UpdatedByID, record.UpdatedByName),
	}

	if record.FlowID.Valid {
		profile.FlowID = &record.FlowID.Int64
	}

	return profile
}

func lookupValue(id sql.NullInt64, name sql.NullString) *model.Lookup {
	if !id.Valid {
		return nil
	}

	return &model.Lookup{ID: id.Int64, Name: name.String}
}

func nullTimeValue(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}

	return &value.Time
}
