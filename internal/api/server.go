// Package api 对前端提供 HTTP JSON API。前端静态文件由 Nginx 托管，/api 反向代理到本服务。
package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"assets/internal/auth"
	"assets/internal/code"
	"assets/internal/config"
	"assets/internal/expiry"
	"assets/internal/store"
)

// Server HTTP API 服务。
type Server struct {
	http       *http.Server
	store      *store.Store
	auth       *auth.Manager
	gen        *code.Generator
	provider   string
	ssoSecret  string // 与 PORTAL 共享的 JWT 密钥；空则关闭 SSO 桥接
	ssoCookie  string // PORTAL 签发的 cookie 名
}

// Start 启动 API 服务（非阻塞，返回后可 defer Stop）。
func Start(cfg *config.Config, st *store.Store, mgr *auth.Manager) (*Server, error) {
	ln, err := net.Listen("tcp", cfg.Server.Listen)
	if err != nil {
		return nil, fmt.Errorf("监听 %s 失败: %w", cfg.Server.Listen, err)
	}
	s := &Server{
		store: st, auth: mgr, gen: code.New(), provider: mgr.ProviderName(),
		ssoSecret: cfg.SSO.JWTSecret, ssoCookie: cfg.SSO.CookieName,
	}
	s.http = &http.Server{Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		log.Printf("Assets API 监听 %s（认证后端: %s）", cfg.Server.Listen, s.provider)
		if err := s.http.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("HTTP 服务异常退出: %v", err)
		}
	}()
	return s, nil
}

// Stop 停止服务。
func (s *Server) Stop() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = s.http.Shutdown(ctx)
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/health", s.handleHealth)
	mux.HandleFunc("/api/v1/auth/status", s.handleAuthStatus)
	mux.HandleFunc("/api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("/api/v1/sso/bridge", s.handleSSOBridge)

	guard := s.requireAuth
	mux.Handle("/api/v1/auth/logout", guard(http.HandlerFunc(s.handleLogout)))
	mux.Handle("/api/v1/auth/me", guard(http.HandlerFunc(s.handleMe)))

	mux.Handle("/api/v1/companies", guard(http.HandlerFunc(s.handleCompanies)))
	mux.Handle("/api/v1/companies/", guard(http.HandlerFunc(s.handleCompanyByID)))
	mux.Handle("/api/v1/categories", guard(http.HandlerFunc(s.handleCategories)))
	mux.Handle("/api/v1/categories/", guard(http.HandlerFunc(s.handleCategoryByID)))
	mux.Handle("/api/v1/grades", guard(http.HandlerFunc(s.handleGrades)))
	mux.Handle("/api/v1/locations", guard(http.HandlerFunc(s.handleLocations)))
	mux.Handle("/api/v1/locations/", guard(http.HandlerFunc(s.handleLocationByID)))
	mux.Handle("/api/v1/vendor-models", guard(http.HandlerFunc(s.handleVendorModels)))
	mux.Handle("/api/v1/vendor-models/", guard(http.HandlerFunc(s.handleVendorModelByID)))
	mux.Handle("/api/v1/assets", guard(http.HandlerFunc(s.handleAssets)))
	mux.Handle("/api/v1/assets/code/", guard(http.HandlerFunc(s.handleAssetByCode)))
	mux.Handle("/api/v1/assets/", guard(http.HandlerFunc(s.handleAssetByID)))
	mux.Handle("/api/v1/asset-changes", guard(http.HandlerFunc(s.handleAssetChanges)))
	mux.Handle("/api/v1/code/preview", guard(http.HandlerFunc(s.handleCodePreview)))

	mux.Handle("/api/v1/warranties", guard(http.HandlerFunc(s.handleWarranties)))
	mux.Handle("/api/v1/warranties/", guard(http.HandlerFunc(s.handleWarrantyByID)))
	return mux
}

// authContextKey 登录用户名在请求上下文中的键。
type authContextKey struct{}

// requireAuth 校验 Bearer 令牌。未启用认证时放行。
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.Enabled() {
			next.ServeHTTP(w, r)
			return
		}
		username, _, ok := s.auth.Validate(bearerToken(r))
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="assets"`)
			writeError(w, http.StatusUnauthorized, "未登录或登录已过期")
			return
		}
		ctx := context.WithValue(r.Context(), authContextKey{}, username)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearerToken(r *http.Request) string {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	const prefix = "bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(header[len(prefix):])
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodGet) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "time": time.Now()})
}

type authStatusResponse struct {
	Enabled       bool   `json:"enabled"`
	Provider      string `json:"provider"`
	UserCount     int    `json:"user_count"`
	Authenticated bool   `json:"authenticated"`
	Username      string `json:"username,omitempty"`
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodGet) {
		return
	}
	resp := authStatusResponse{
		Enabled: s.auth.Enabled(), Provider: s.provider, UserCount: s.auth.UserCount(),
	}
	if username, _, ok := s.auth.Validate(bearerToken(r)); ok {
		resp.Authenticated = true
		resp.Username = username
	}
	writeJSON(w, http.StatusOK, resp)
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}
type loginResponse struct {
	Username  string    `json:"username"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodPost) {
		return
	}
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	ok, err := s.auth.Authenticate(strings.TrimSpace(req.Username), req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, "账号或密码错误")
		return
	}
	token, expiresAt, err := s.auth.StartSession(req.Username)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "创建会话失败")
		return
	}
	writeJSON(w, http.StatusOK, loginResponse{Username: req.Username, Token: token, ExpiresAt: expiresAt})
}

// handleSSOBridge POST /api/v1/sso/bridge
// 读同域 PORTAL cookie，验签后换发 Assets 自己的会话令牌。
// 前端路由守卫在本地无 token 时调用，成功即免登录进入 Assets。
func (s *Server) handleSSOBridge(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodPost) {
		return
	}
	if s.ssoSecret == "" || s.ssoCookie == "" {
		writeError(w, http.StatusServiceUnavailable, "SSO 桥接未启用")
		return
	}
	c, err := r.Cookie(s.ssoCookie)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "未登录门户")
		return
	}
	username, err := auth.VerifySSOToken(s.ssoSecret, c.Value)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "SSO 凭证无效："+err.Error())
		return
	}
	token, expiresAt, err := s.auth.StartSession(username)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "创建会话失败")
		return
	}
	writeJSON(w, http.StatusOK, loginResponse{Username: username, Token: token, ExpiresAt: expiresAt})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodPost) {
		return
	}
	s.auth.Logout(bearerToken(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodGet) {
		return
	}
	username, _ := r.Context().Value(authContextKey{}).(string)
	writeJSON(w, http.StatusOK, map[string]any{"username": username})
}

// ---- 码值管理：公司 ----

func (s *Server) handleCompanies(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := s.store.ListCompanies()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, list)
	case http.MethodPost:
		var req struct {
			CompanyCode string `json:"company_code"`
			CompanyName string `json:"company_name"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "请求格式错误")
			return
		}
		id, err := s.store.CreateCompany(req.CompanyCode, req.CompanyName)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": id})
	default:
		writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
	}
}

func (s *Server) handleCompanyByID(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r, "/api/v1/companies/")
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req struct {
			CompanyCode string `json:"company_code"`
			CompanyName string `json:"company_name"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "请求格式错误")
			return
		}
		if err := s.store.UpdateCompany(id, req.CompanyCode, req.CompanyName); err != nil {
			writeCodeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case http.MethodDelete:
		if err := s.store.DeleteCompany(id); err != nil {
			writeCodeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
	}
}

// ---- 码值管理：分类 ----

func (s *Server) handleCategories(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := s.store.ListCategories()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, list)
	case http.MethodPost:
		var req struct {
			CategoryCode string `json:"category_code"`
			CategoryName string `json:"category_name"`
			ParentID     *int64 `json:"parent_id"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "请求格式错误")
			return
		}
		id, err := s.store.CreateCategory(req.CategoryCode, req.CategoryName, req.ParentID)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": id})
	default:
		writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
	}
}

func (s *Server) handleCategoryByID(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r, "/api/v1/categories/")
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req struct {
			CategoryCode string `json:"category_code"`
			CategoryName string `json:"category_name"`
			ParentID     *int64 `json:"parent_id"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "请求格式错误")
			return
		}
		if err := s.store.UpdateCategory(id, req.CategoryCode, req.CategoryName, req.ParentID); err != nil {
			writeCodeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case http.MethodDelete:
		if err := s.store.DeleteCategory(id); err != nil {
			writeCodeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
	}
}

// ---- 密级档位（只读四档）----

func (s *Server) handleGrades(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodGet) {
		return
	}
	list, err := s.store.ListGrades()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// ---- 码值管理：物理放置地点 ----

func (s *Server) handleLocations(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := s.store.ListLocations()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, list)
	case http.MethodPost:
		var req struct {
			LocationCode string `json:"location_code"`
			LocationName string `json:"location_name"`
			SortOrder    int    `json:"sort_order"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "请求格式错误")
			return
		}
		id, err := s.store.CreateLocation(req.LocationCode, req.LocationName, req.SortOrder)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": id})
	default:
		writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
	}
}

func (s *Server) handleLocationByID(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/locations/")
	// /locations/{id}/lock 锁定
	if strings.HasSuffix(rest, "/lock") {
		id, err := strconv.ParseInt(strings.TrimSuffix(rest, "/lock"), 10, 64)
		if err != nil || id <= 0 || !allowMethod(w, r, http.MethodPost) {
			if err == nil && id > 0 {
				writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
			} else {
				writeError(w, http.StatusBadRequest, "非法 ID")
			}
			return
		}
		if err := s.store.LockLocation(id); err != nil {
			writeCodeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	id, ok := parseID(w, r, "/api/v1/locations/")
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req struct {
			LocationCode string `json:"location_code"`
			LocationName string `json:"location_name"`
			SortOrder    int    `json:"sort_order"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "请求格式错误")
			return
		}
		if err := s.store.UpdateLocation(id, req.LocationCode, req.LocationName, req.SortOrder); err != nil {
			writeCodeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case http.MethodDelete:
		if err := s.store.DeleteLocation(id); err != nil {
			writeCodeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
	}
}

// ---- 码值管理：厂商型号四级树 ----

func (s *Server) handleVendorModels(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := s.store.ListVendorModels()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, list)
	case http.MethodPost:
		var req struct {
			NodeType  string `json:"node_type"`
			NodeName  string `json:"node_name"`
			ParentID  int64  `json:"parent_id"`
			SortOrder int    `json:"sort_order"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "请求格式错误")
			return
		}
		id, err := s.store.CreateVendorModelNode(req.NodeType, req.NodeName, req.ParentID, req.SortOrder)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": id})
	default:
		writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
	}
}

func (s *Server) handleVendorModelByID(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/vendor-models/")
	// /vendor-models/{id}/lock 锁定
	if strings.HasSuffix(rest, "/lock") {
		id, err := strconv.ParseInt(strings.TrimSuffix(rest, "/lock"), 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "非法 ID")
			return
		}
		if !allowMethod(w, r, http.MethodPost) {
			return
		}
		if err := s.store.LockVendorModelNode(id); err != nil {
			writeCodeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	id, ok := parseID(w, r, "/api/v1/vendor-models/")
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodPut:
		var req struct {
			NodeName  string `json:"node_name"`
			SortOrder int    `json:"sort_order"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "请求格式错误")
			return
		}
		if err := s.store.UpdateVendorModelNode(id, req.NodeName, req.SortOrder); err != nil {
			writeCodeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case http.MethodDelete:
		if err := s.store.DeleteVendorModelNode(id); err != nil {
			writeCodeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
	}
}

// ---- 资产登记 ----

type assetRequest struct {
	CompanyCode       string `json:"company_code"`
	CategoryCode      string `json:"category_code"`
	GradeCode         string `json:"grade_code"`
	SecretLevel       string `json:"secret_level"`
	AssetName         string `json:"asset_name"`
	Model             string `json:"model"`
	Vendor            string `json:"vendor"`
	ResponsiblePerson string `json:"responsible_person"`
	Department        string `json:"department"`
	SerialNumber      string `json:"serial_number"`
	Location          string `json:"location"`
	Remark            string `json:"remark"`
}

func (s *Server) handleAssets(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := s.store.ListAssets(r.URL.Query().Get("status"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, list)
	case http.MethodPost:
		var req assetRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "请求格式错误")
			return
		}
		if strings.TrimSpace(req.AssetName) == "" {
			writeError(w, http.StatusBadRequest, "资产名称不能为空")
			return
		}
		// 03 档须填合法法定密级；非 03 档忽略 secret_level。
		if code.NeedSecretLevel(req.GradeCode) && !code.ValidSecretLevel(req.SecretLevel) {
			writeError(w, http.StatusBadRequest, "涉密专用(03)资产须填 secret_level（绝密/机密/秘密）")
			return
		}
		if !code.NeedSecretLevel(req.GradeCode) {
			req.SecretLevel = ""
		}

		tx, err := s.store.DB.Begin()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "开启事务失败")
			return
		}
		defer tx.Rollback()
		genResult, err := s.gen.Generate(tx, code.Request{
			CompanyCode: req.CompanyCode, CategoryCode: req.CategoryCode, GradeCode: req.GradeCode,
		})
		if err != nil {
			status := http.StatusBadRequest
			if err == code.ErrNotFound {
				writeError(w, status, "码值不存在："+err.Error())
			} else {
				writeError(w, status, err.Error())
			}
			return
		}
		id, err := s.store.InsertAsset(tx, genResult.AssetCode, genResult.SeqNo, store.NewAssetInput{
			CompanyCode: req.CompanyCode, CategoryCode: req.CategoryCode, GradeCode: req.GradeCode,
			SecretLevel: req.SecretLevel, AssetName: req.AssetName, Model: req.Model, Vendor: req.Vendor,
			ResponsiblePerson: req.ResponsiblePerson, Department: req.Department,
			SerialNumber: req.SerialNumber, Location: req.Location, Remark: req.Remark,
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := tx.Commit(); err != nil {
			writeError(w, http.StatusInternalServerError, "提交事务失败")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": id, "asset_code": genResult.AssetCode, "seq_no": genResult.SeqNo})
	default:
		writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
	}
}

// handleAssetByCode GET /api/v1/assets/code/{code} 按编号查单条台账。
// CMDB 等外部系统按编号实时读责任人/部门/位置/名称/厂商/型号/使用情况等回显。
func (s *Server) handleAssetByCode(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodGet) {
		return
	}
	code := strings.TrimPrefix(r.URL.Path, "/api/v1/assets/code/")
	code = strings.TrimSpace(code)
	if code == "" {
		writeError(w, http.StatusBadRequest, "资产编号不能为空")
		return
	}
	a, err := s.store.GetAssetByCode(code)
	if err != nil {
		if err == sql.ErrNoRows {
			writeError(w, http.StatusNotFound, "编号不存在")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// handleAssetByID 处理 /api/v1/assets/{id}（GET 详情 / PUT 变更）与
// /api/v1/assets/{id}/scrap（POST 报废）。资产不提供删除。
func (s *Server) handleAssetByID(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/assets/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusNotFound, "不支持的路径")
		return
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "非法资产 ID")
		return
	}

	// /assets/{id}/scrap 报废动作
	if len(parts) == 2 {
		if parts[1] != "scrap" {
			writeError(w, http.StatusNotFound, "不支持的路径")
			return
		}
		if !allowMethod(w, r, http.MethodPost) {
			return
		}
		s.scrapAsset(w, r, id)
		return
	}
	if len(parts) != 1 {
		writeError(w, http.StatusNotFound, "不支持的路径")
		return
	}

	// /assets/{id} 详情 / 变更
	switch r.Method {
	case http.MethodGet:
		a, err := s.store.GetAssetByID(id)
		if err != nil {
			if err == sql.ErrNoRows {
				writeError(w, http.StatusNotFound, "资产不存在")
				return
			}
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, a)
	case http.MethodPut:
		var req map[string]*string
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "请求格式错误")
			return
		}
		if err := s.store.UpdateAsset(id, req, currentUser(r)); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
	}
}

func (s *Server) scrapAsset(w http.ResponseWriter, r *http.Request, id int64) {
	var req struct {
		ScrapReason string `json:"scrap_reason"`
		ScrapDate   string `json:"scrap_date"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := s.store.ScrapAsset(id, req.ScrapReason, req.ScrapDate); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// currentUser 取当前登录用户名；未启用认证时记 system。
func currentUser(r *http.Request) string {
	if username, ok := r.Context().Value(authContextKey{}).(string); ok && username != "" {
		return username
	}
	return "system"
}

// handleAssetChanges GET /api/v1/asset-changes?code={code}&limit={n} 查资产变更审计。
func (s *Server) handleAssetChanges(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodGet) {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := s.store.ListChangeLogs(r.URL.Query().Get("code"), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// handleCodePreview 仅预演编号（不落库、不占号），用于界面验证规则。
func (s *Server) handleCodePreview(w http.ResponseWriter, r *http.Request) {
	if !allowMethod(w, r, http.MethodPost) {
		return
	}
	var req struct {
		CompanyCode  string `json:"company_code"`
		CategoryCode string `json:"category_code"`
		GradeCode    string `json:"grade_code"`
		PreviewSeq   int    `json:"preview_seq"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	seq := req.PreviewSeq
	if seq <= 0 {
		seq = 1
	}
	assetCode := strings.TrimSpace(req.CompanyCode) + strings.TrimSpace(req.CategoryCode) +
		fmt.Sprintf("%02d", seq) + strings.TrimSpace(req.GradeCode)
	writeJSON(w, http.StatusOK, map[string]any{"asset_code": assetCode, "seq_no": seq, "preview": true})
}

// ---- 硬件维保（保外）到期台账 ----

// handleWarranties GET 列表（name 过滤 + days_left 计算）/ POST 新增。
func (s *Server) handleWarranties(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := s.store.ListWarranties()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		name := strings.TrimSpace(r.URL.Query().Get("name"))
		now := time.Now()
		for i := range list {
			x := &list[i]
			if name != "" && !strings.Contains(x.Name, name) &&
				!strings.Contains(derefStr(x.AssetCode, ""), name) {
				continue
			}
			if x.WarrantyEnd != nil {
				d := strconv.FormatInt(expiry.DaysLeft(*x.WarrantyEnd, now), 10)
				x.DaysLeft = &d
			}
			list[i] = *x
		}
		writeJSON(w, http.StatusOK, list)
	case http.MethodPost:
		var req struct {
			Name          string `json:"name"`
			DeviceType    string `json:"device_type"`
			Vendor        string `json:"vendor"`
			AssetCode     string `json:"asset_code"`
			SerialNo      string `json:"serial_no"`
			BuyDate       string `json:"buy_date"`
			WarrantyStart string `json:"warranty_start"`
			WarrantyEnd   string `json:"warranty_end"`
			OwnerEmail    string `json:"owner_email"`
			RemindDays    *int   `json:"remind_days"`
			Remark        string `json:"remark"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "请求格式错误")
			return
		}
		if strings.TrimSpace(req.Name) == "" {
			writeError(w, http.StatusBadRequest, "设备名称不能为空")
			return
		}
		remind := req.RemindDays
		if remind == nil {
			d := 30
			remind = &d
		}
		id, err := s.store.InsertWarranty(store.NewWarrantyInput{
			Name: req.Name, DeviceType: req.DeviceType, Vendor: req.Vendor,
			AssetCode: req.AssetCode, SerialNo: req.SerialNo, BuyDate: req.BuyDate,
			WarrantyStart: req.WarrantyStart, WarrantyEnd: req.WarrantyEnd,
			OwnerEmail: req.OwnerEmail, RemindDays: remind, Remark: req.Remark,
		})
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": id})
	default:
		writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
	}
}

// handleWarrantyByID GET / PUT / DELETE /api/v1/warranties/{id}。
func (s *Server) handleWarrantyByID(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r, "/api/v1/warranties/")
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		wt, err := s.store.GetWarranty(id)
		if err != nil {
			if err == sql.ErrNoRows {
				writeError(w, http.StatusNotFound, "记录不存在")
				return
			}
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, wt)
	case http.MethodPut:
		var req struct {
			Name          string `json:"name"`
			DeviceType    string `json:"device_type"`
			Vendor        string `json:"vendor"`
			AssetCode     string `json:"asset_code"`
			SerialNo      string `json:"serial_no"`
			BuyDate       string `json:"buy_date"`
			WarrantyStart string `json:"warranty_start"`
			WarrantyEnd   string `json:"warranty_end"`
			OwnerEmail    string `json:"owner_email"`
			RemindDays    *int   `json:"remind_days"`
			Remark        string `json:"remark"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "请求格式错误")
			return
		}
		if err := s.store.UpdateWarranty(id, store.NewWarrantyInput{
			Name: req.Name, DeviceType: req.DeviceType, Vendor: req.Vendor,
			AssetCode: req.AssetCode, SerialNo: req.SerialNo, BuyDate: req.BuyDate,
			WarrantyStart: req.WarrantyStart, WarrantyEnd: req.WarrantyEnd,
			OwnerEmail: req.OwnerEmail, RemindDays: req.RemindDays, Remark: req.Remark,
		}); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case http.MethodDelete:
		if err := s.store.DeleteWarranty(id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
	}
}

func derefStr(p *string, def string) string {
	if p == nil {
		return def
	}
	return *p
}

// ---- 工具函数 ----

func allowMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method != method {
		writeError(w, http.StatusMethodNotAllowed, "不支持的方法")
		return false
	}
	return true
}

func decodeJSON(r *http.Request, dst any) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, dst)
}

func parseID(w http.ResponseWriter, r *http.Request, prefix string) (int64, bool) {
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	id, err := strconv.ParseInt(strings.Trim(rest, "/"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "非法 ID")
		return 0, false
	}
	return id, true
}

func writeCodeError(w http.ResponseWriter, err error) {
	switch err {
	case store.ErrLocked, store.ErrInUse, store.ErrHasChildren:
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}
