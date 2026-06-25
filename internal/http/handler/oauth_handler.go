package handler

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	bq "cloud.google.com/go/bigquery"
	"github.com/fortii-ai/data-modeling-poc/internal/connector"
	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/fortii-ai/data-modeling-poc/pkg/config"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// OAuthHandler manages the Google OAuth 2.0 consent flow for BigQuery.
//
// Flow:
//   1. Frontend → GET /api/v1/oauth/bigquery/start?name=...&project=...
//   2. Handler builds Google consent URL and redirects the browser there.
//   3. Google authenticates the user and redirects to:
//      GET /api/v1/oauth/bigquery/callback?code=...&state=...
//   4. Handler exchanges the code for access+refresh tokens, saves a new
//      "bigquery" connection in the DB, triggers auto-sync, then redirects
//      the browser back to the frontend.
type OAuthHandler struct {
	cfg      config.BigQueryConfig
	connRepo ports.ConnectionRepository
	assetSvc ports.ConnectionAssetService
}

func NewOAuthHandler(cfg config.BigQueryConfig, connRepo ports.ConnectionRepository, assetSvc ports.ConnectionAssetService) *OAuthHandler {
	return &OAuthHandler{cfg: cfg, connRepo: connRepo, assetSvc: assetSvc}
}

// oauthCfg builds the oauth2.Config from the stored app credentials.
func (h *OAuthHandler) oauthCfg() *oauth2.Config {
	return &oauth2.Config{
		ClientID:     h.cfg.ClientID,
		ClientSecret: h.cfg.ClientSecret,
		RedirectURL:  h.cfg.RedirectURI,
		Scopes:       []string{bq.Scope},
		Endpoint:     google.Endpoint,
	}
}

type bqOAuthState struct {
	Name      string `json:"name"`
	ProjectID string `json:"project_id"`
}

// GET /api/v1/oauth/bigquery/config — lets the frontend check whether BigQuery
// OAuth credentials are configured before showing the BigQuery tab.
func (h *OAuthHandler) Config(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"configured": h.cfg.ClientID != ""})
}

// GET /api/v1/oauth/bigquery/start?name=myconn&project=my-gcp-project
// Redirects the browser to the Google consent screen.
func (h *OAuthHandler) Start(c *gin.Context) {
	if h.cfg.ClientID == "" {
		apperrors.HandleError(c, apperrors.NewValidationError(
			"BigQuery OAuth is not configured — set BQ_CLIENT_ID and BQ_CLIENT_SECRET"))
		return
	}
	name := c.Query("name")
	project := c.Query("project")
	if name == "" || project == "" {
		apperrors.HandleError(c, apperrors.NewValidationError("name and project query params are required"))
		return
	}
	stateJSON, _ := json.Marshal(bqOAuthState{Name: name, ProjectID: project})
	state := base64.URLEncoding.EncodeToString(stateJSON)
	authURL := h.oauthCfg().AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.ApprovalForce)
	c.Redirect(http.StatusFound, authURL)
}

// GET /api/v1/oauth/bigquery/callback?code=...&state=...
// Called by Google after the user grants access. Exchanges the code for tokens,
// creates the connection, runs discovery, then redirects to the frontend.
func (h *OAuthHandler) Callback(c *gin.Context) {
	// Check for denial from Google.
	if errParam := c.Query("error"); errParam != "" {
		desc := c.Query("error_description")
		if desc == "" {
			desc = errParam
		}
		h.redirectErr(c, "Google denied access: "+desc)
		return
	}

	stateB64 := c.Query("state")
	stateJSON, err := base64.URLEncoding.DecodeString(stateB64)
	if err != nil {
		h.redirectErr(c, "invalid OAuth state")
		return
	}
	var state bqOAuthState
	if err := json.Unmarshal(stateJSON, &state); err != nil {
		h.redirectErr(c, "invalid OAuth state")
		return
	}

	// Exchange authorization code for access + refresh tokens.
	tok, err := h.oauthCfg().Exchange(c.Request.Context(), c.Query("code"))
	if err != nil {
		h.redirectErr(c, "token exchange failed: "+err.Error())
		return
	}

	// Build the credential blob that BigQueryConnector will read on every call.
	creds := connector.BigQueryCredentials{
		ProjectID:    state.ProjectID,
		AccessToken:  tok.AccessToken,
		RefreshToken: tok.RefreshToken,
		TokenExpiry:  tok.Expiry,
		ClientID:     h.cfg.ClientID,
		ClientSecret: h.cfg.ClientSecret,
	}
	credsJSON, _ := json.Marshal(creds)

	// Persist the connection.
	conn := &domain.Connection{
		ID:            uuid.New(),
		AccountID:     domain.DefaultAccountID,
		Name:          state.Name,
		ConnectorType: "bigquery",
		Config:        credsJSON,
	}
	saved, err := h.connRepo.CreateConnection(c.Request.Context(), conn)
	if err != nil {
		h.redirectErr(c, "failed to save connection: "+err.Error())
		return
	}

	// Auto-discover datasets and tables (non-fatal if it fails — user can re-sync).
	if _, err := h.assetSvc.SyncAll(c.Request.Context(), saved.ID); err != nil {
		fmt.Printf("[oauth] bigquery sync warning for conn %s: %v\n", saved.ID, err)
	}

	// Send browser back to the frontend with the new connection ID.
	frontend := h.cfg.FrontendURL
	if frontend == "" {
		frontend = "http://localhost:3000"
	}
	c.Redirect(http.StatusFound, fmt.Sprintf("%s?bq_connected=%s&bq_name=%s",
		frontend, saved.ID, url.QueryEscape(state.Name)))
}

func (h *OAuthHandler) redirectErr(c *gin.Context, msg string) {
	frontend := h.cfg.FrontendURL
	if frontend == "" {
		frontend = "http://localhost:3000"
	}
	c.Redirect(http.StatusFound, fmt.Sprintf("%s?bq_error=%s", frontend, url.QueryEscape(msg)))
}
