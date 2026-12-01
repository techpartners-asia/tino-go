package tino

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"resty.dev/v3"
)

type tino struct {
	authUrl  string
	baseUrl  string
	username string
	password string

	// token is the credential installed by SetToken. The SDK reads it and
	// never populates it on its own: expiry tracking, renewal and
	// deduplication of concurrent logins all belong to the caller, which is
	// the only layer that knows whether the token is shared beyond this
	// process. See Token.
	mu    sync.RWMutex
	token Token

	client *resty.Client
}

// Tino [Tino SDK Interface / Интерфэйс]
//
// # Authentication
//
// This SDK does not manage tokens. Obtain one with [Tino.Login], install it
// with [Tino.SetToken], and every call below carries it. A call made with no
// token installed fails with [ErrNoToken]; a call whose token Tino rejects
// fails with [ErrUnauthorized], which is the signal to log in again and retry.
type Tino interface {
	// Login [Access Token авах] — one request, no caching.
	Login(ctx context.Context) (Token, error)

	// SetToken installs the token subsequent calls carry.
	SetToken(token Token)

	// Token returns the installed token.
	Token() Token

	// CreateInvoice [Нэхэмжлэх үүсгэх]
	CreateInvoice(invoice *InvoiceRequest) (*InvoiceResponse, error)

	// CancelInvoice [Нэхэмжлэх цуцлах]
	CancelInvoice(invoiceId string) (bool, error)

	// CheckInvoice [Нэхэмжлэхийн төлөв шалгах]
	CheckInvoice(invoiceId string) (*InvoiceCheckResponse, error)

	// GetUser [Mini-app хэрэглэгчийн мэдээлэл авах] — зөвхөн mini-app-д ашиглана.
	// token is the mini-app auth token; merchant (QR invoice) flows do not use it.
	GetUser(token string) (*UserInfoResponse, error)

	// SendNotification [Mini-app хэрэглэгчид push notification илгээх]
	SendNotification(req *NotificationRequest) (*NotificationResponse, error)

	// CheckAutoSettlementOutbox [Авто тооцооны outbox invoice шалгах]
	CheckAutoSettlementOutbox(invoiceId string) (*AutoSettlementOutboxResponse, error)

	// GetMerchantUser [Төлбөр хийсэн хэрэглэгчийн мэдээлэл авах]
	// userID comes from [InvoiceCheckData.UserID]. A 404 is an *[APIError].
	GetMerchantUser(userID string) (*MerchantUser, error)

	// ListCoupons [Merchant-д боломжтой купонуудын жагсаалт]
	ListCoupons() ([]Coupon, error)

	// AssignCoupon [Хэрэглэгчид купон олгох]
	// Sends req.RequestID as both the body field and the Idempotency-Key
	// header. Created is true for 201, false when 200 replays an earlier
	// assignment. Errors are *[APIError]: 404 unknown user/coupon, 409 same
	// request_id with a different user or coupon, 422 cannot assign.
	AssignCoupon(couponID string, req AssignCouponRequest) (*AssignCouponResponse, error)

	// ListUserCoupons [Хэрэглэгчийн купонуудын жагсаалт]
	// page defaults to 1 and pageSize to 20 (max 100) on Tino's side when <= 0.
	ListUserCoupons(userID string, page, pageSize int) (*UserCouponList, error)

	// CancelUserCoupon [Олгосон купон цуцлах]
	// userCouponID is the id from [AssignCoupon]. 409 (*[APIError]) means the
	// coupon was already used.
	CancelUserCoupon(userCouponID string) (*UserCoupon, error)
}

// Option defines an option for tino initialization.
type Option func(*tino)

// WithToken [Токеныг эхлүүлэхдээ шингээх]
// Installs a token at construction time, for a caller that already holds a
// valid one — from a shared cache, say — and wants the first call to go out
// authenticated without a login round trip.
func WithToken(token Token) Option {
	return func(t *tino) {
		t.token = token
	}
}

// WithClient [Custom resty.Client ашиглах]
// This is useful for injecting a client with custom timeouts, certificates, etc.
//
// A custom client replaces the default one entirely, so it should set its own
// timeout and response body limit.
func WithClient(client *resty.Client) Option {
	return func(t *tino) {
		if client != nil {
			t.client = client
		}
	}
}

// New [Tino SDK-ийг шинээр үүсгэх]
// authUrl: Нэвтрэлт болон хэрэглэгчийн мэдээлэл авах URL
// baseUrl: Төлбөрийн API-н үндсэн URL
// username: Мерчантын нэвтрэх нэр
// password: Мерчантын нууц үг
//
// New performs no network I/O. The returned client has no token until one is
// installed with [Tino.SetToken] or [WithToken]; see [Tino] on authentication.
func New(authUrl, baseUrl, username, password string, options ...Option) Tino {
	t := &tino{
		authUrl:  strings.TrimSuffix(authUrl, "/"),
		baseUrl:  strings.TrimSuffix(baseUrl, "/"),
		username: username,
		password: password,
		client: resty.New().
			SetTimeout(60 * time.Second).
			SetResponseBodyLimit(maxResponseBodySize),
	}

	for _, opt := range options {
		opt(t)
	}

	return t
}

// CreateInvoice [Нэхэмжлэх үүсгэх]
func (t *tino) CreateInvoice(invoice *InvoiceRequest) (*InvoiceResponse, error) {
	if invoice == nil {
		return nil, errors.New("tino: invoice request is required")
	}

	var response InvoiceResponse
	if err := t.httpRequest(t.baseUrl, invoice, &response, TinoInvoiceCreate, "", nil); err != nil {
		return nil, err
	}

	// The gateway reports business failures as HTTP 200 + {"status":false}.
	// Without this check the caller received a nil error and an invoice with an
	// empty InvoiceID and a zero Amount.
	if !response.Status {
		return nil, fmt.Errorf("tino: create invoice failed: %s",
			messageOr(response.Message, "gateway rejected the invoice"))
	}

	return &response, nil
}

// CancelInvoice [Нэхэмжлэх цуцлах]
func (t *tino) CancelInvoice(invoiceId string) (bool, error) {
	if strings.TrimSpace(invoiceId) == "" {
		return false, errors.New("tino: invoice id is required")
	}

	var response InvoiceResponse
	// `reason` goes through url.Values instead of being concatenated onto the
	// ID: an ID containing '#' used to swallow the whole query string, and one
	// containing '?' produced a malformed duplicate parameter.
	query := url.Values{"reason": []string{"canceled"}}

	if err := t.httpRequest(t.baseUrl, nil, &response, TinoInvoiceCancel, invoiceId, query); err != nil {
		return false, err
	}
	if !response.Status {
		return false, fmt.Errorf("tino: cancel invoice failed: %s",
			messageOr(response.Message, "gateway rejected the cancellation"))
	}
	if response.Data.Status != "cancelled" {
		return false, fmt.Errorf("tino: invoice not cancelled (status: %q)", response.Data.Status)
	}

	return true, nil
}

// CheckInvoice [Нэхэмжлэхийн төлөв шалгах]
func (t *tino) CheckInvoice(invoiceId string) (*InvoiceCheckResponse, error) {
	if strings.TrimSpace(invoiceId) == "" {
		return nil, errors.New("tino: invoice id is required")
	}

	var response InvoiceCheckResponse
	if err := t.httpRequest(t.baseUrl, nil, &response, TinoInvoiceCheck, invoiceId, nil); err != nil {
		return nil, err
	}
	if !response.Status {
		return nil, fmt.Errorf("tino: check invoice failed: %s",
			messageOr(response.Message, "gateway returned an unsuccessful status"))
	}

	return &response, nil
}

// GetUser [Mini-app хэрэглэгчийн мэдээлэл авах] — зөвхөн mini-app-д ашиглана.
// token is the mini-app auth token, looked up at /auth/miniapp/{token};
// merchant (QR invoice) flows do not use it.
func (t *tino) GetUser(token string) (*UserInfoResponse, error) {
	// An empty token used to produce a request to the bare collection endpoint
	// "/auth/miniapp/" rather than a lookup for one user.
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("tino: user token is required")
	}

	var response UserResponse
	if err := t.httpRequest(t.authUrl, nil, &response, TinoGetUser, token, nil); err != nil {
		return nil, err
	}
	if !response.Status {
		return nil, fmt.Errorf("tino: get user failed: %s",
			messageOr(response.Message, "gateway returned an unsuccessful status"))
	}

	return &response.Data, nil
}

// CheckAutoSettlementOutbox [Авто тооцооны outbox invoice шалгах]
func (t *tino) CheckAutoSettlementOutbox(invoiceId string) (*AutoSettlementOutboxResponse, error) {
	if strings.TrimSpace(invoiceId) == "" {
		return nil, errors.New("tino: invoice id is required")
	}

	var response AutoSettlementOutboxResponse
	if err := t.httpRequest(t.baseUrl, nil, &response, TinoAutoSettlementOutboxInvoice, invoiceId, nil); err != nil {
		return nil, err
	}
	if !response.Status {
		return nil, fmt.Errorf("tino: check auto-settlement outbox failed: %s",
			messageOr(response.Message, "gateway returned an unsuccessful status"))
	}

	return &response, nil
}

// SendNotification [Mini-app хэрэглэгчид push notification илгээх]
// Final URL: {baseUrl}/{req.App}/notification
func (t *tino) SendNotification(req *NotificationRequest) (*NotificationResponse, error) {
	if req == nil {
		return nil, errors.New("notification request is required")
	}
	if req.Auth == nil {
		return nil, errors.New("auth request is required")
	}
	if req.Auth.Username == "" {
		return nil, errors.New("auth username request is required")
	}
	if req.Auth.Password == "" {
		return nil, errors.New("auth password request is required")
	}
	if req.App == "" {
		return nil, errors.New("app is required")
	}
	if req.UserID == "" {
		return nil, errors.New("user_id is required")
	}

	// Prefix the app slug onto the endpoint path. Copy TinoSendNotification so
	// the shared api{} global stays immutable across concurrent callers, and
	// escape the slug so it cannot traverse to another endpoint.
	endpoint := api{
		Url:    "/" + url.PathEscape(req.App) + TinoSendNotification.Url,
		Method: TinoSendNotification.Method,
	}

	var response NotificationResponse
	if err := t.httpRequestBasicAuth(t.baseUrl, req, &response, endpoint, "", req.Auth); err != nil {
		return nil, err
	}
	if !response.Status {
		return nil, fmt.Errorf("tino: send notification failed: %s",
			messageOr(response.Message, "gateway returned an unsuccessful status"))
	}

	return &response, nil
}

// GetMerchantUser [Төлбөр хийсэн хэрэглэгчийн мэдээлэл авах]
func (t *tino) GetMerchantUser(userID string) (*MerchantUser, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, errors.New("tino: user id is required")
	}

	var response MerchantUserResponse
	if err := t.httpRequest(t.baseUrl, nil, &response, TinoMerchantUser, userID, nil); err != nil {
		return nil, err
	}
	if !response.Status {
		return nil, fmt.Errorf("tino: get merchant user failed: %s",
			messageOr(response.Message, "gateway returned an unsuccessful status"))
	}

	return &response.Data, nil
}

// ListCoupons [Merchant-д боломжтой купонуудын жагсаалт]
func (t *tino) ListCoupons() ([]Coupon, error) {
	var response CouponListResponse
	if err := t.httpRequest(t.baseUrl, nil, &response, TinoCouponList, "", nil); err != nil {
		return nil, err
	}
	if !response.Status {
		return nil, fmt.Errorf("tino: list coupons failed: %s",
			messageOr(response.Message, "gateway returned an unsuccessful status"))
	}

	return response.Data, nil
}

// AssignCoupon [Хэрэглэгчид купон олгох]
// RequestID, when set, is sent in the body and as the Idempotency-Key header.
func (t *tino) AssignCoupon(couponID string, req AssignCouponRequest) (*AssignCouponResponse, error) {
	if strings.TrimSpace(couponID) == "" {
		return nil, errors.New("tino: coupon id is required")
	}
	if strings.TrimSpace(req.UserID) == "" {
		return nil, errors.New("tino: user id is required")
	}

	var headers map[string]string
	if req.RequestID != "" {
		headers = map[string]string{"Idempotency-Key": req.RequestID}
	}

	var response UserCouponResponse
	status, err := t.do(t.baseUrl, req, &response, TinoCouponAssign, couponID, "/assign", nil, headers)
	if err != nil {
		return nil, err
	}
	if !response.Status {
		return nil, fmt.Errorf("tino: assign coupon failed: %s",
			messageOr(response.Message, "gateway returned an unsuccessful status"))
	}

	return &AssignCouponResponse{
		UserCoupon: response.Data,
		Created:    status == http.StatusCreated,
	}, nil
}

// ListUserCoupons [Хэрэглэгчийн купонуудын жагсаалт]
// page and pageSize are sent only when positive.
func (t *tino) ListUserCoupons(userID string, page, pageSize int) (*UserCouponList, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, errors.New("tino: user id is required")
	}

	query := url.Values{}
	if page > 0 {
		query.Set("page", strconv.Itoa(page))
	}
	if pageSize > 0 {
		query.Set("page_size", strconv.Itoa(pageSize))
	}

	var response UserCouponListResponse
	if _, err := t.do(t.baseUrl, nil, &response, TinoUserCoupons, userID, "/coupons", query, nil); err != nil {
		return nil, err
	}
	if !response.Status {
		return nil, fmt.Errorf("tino: list user coupons failed: %s",
			messageOr(response.Message, "gateway returned an unsuccessful status"))
	}

	return &response.Data, nil
}

// CancelUserCoupon [Олгосон купон цуцлах]
func (t *tino) CancelUserCoupon(userCouponID string) (*UserCoupon, error) {
	if strings.TrimSpace(userCouponID) == "" {
		return nil, errors.New("tino: user coupon id is required")
	}

	var response UserCouponResponse
	if _, err := t.do(t.baseUrl, nil, &response, TinoUserCouponCancel, userCouponID, "/cancel", nil, nil); err != nil {
		return nil, err
	}
	if !response.Status {
		return nil, fmt.Errorf("tino: cancel user coupon failed: %s",
			messageOr(response.Message, "gateway returned an unsuccessful status"))
	}

	return &response.Data, nil
}
