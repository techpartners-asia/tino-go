package tino

import (
	"time"
)

type BaseResponse struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
}

// login structs
type (
	AuthRequest struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	AuthResponse struct {
		BaseResponse
		Data AuthData `json:"data"`
	}
	AuthData struct {
		User            AuthUserData `json:"user"`
		Token           string       `json:"token"`
		RefreshToken    string       `json:"refresh_token"`
		RefreshExpireAt time.Time    `json:"refresh_expires_at"`
		ExpiresAt       time.Time    `json:"expires_at"`
	}
	BasicAuth struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	AuthUserData struct {
		ID        string          `json:"id"`
		Email     string          `json:"email"`
		Profile   ProfileResponse `json:"profile"`
		Status    string          `json:"status"`
		CreatedAt time.Time       `json:"created_at"`
	}

	ProfileResponse struct {
		Description    string   `json:"description"`
		MerchantCode   string   `json:"merchant_code"`
		MerchantID     string   `json:"merchant_id"`
		MerchantName   string   `json:"merchant_name"`
		MerchantUserID string   `json:"merchant_user_id"`
		Role           string   `json:"role"`
		WalletIDs      []string `json:"wallet_ids"`
	}
)

// invoice structs
type (
	InvoiceRequest struct {
		WalletID      string  `json:"wallet_id"` // Төлбөр хүлээн авах мерчантын хэтэвч
		ExpiresMinute int     `json:"expires_minute"`
		Description   string  `json:"description"`
		Amount        float64 `json:"amount"`
		TransactionID string  `json:"transaction_id"` // third party id
		CallbackURL   string  `json:"callback_url"`
		MetaData      string  `json:"meta_data"`
	}
	InvoiceResponse struct {
		BaseResponse
		Data InvoiceData `json:"data"`
	}
	InvoiceData struct {
		InvoiceID   string    `json:"invoice_id"`
		MerchantID  string    `json:"merchant_id"`
		WalletID    string    `json:"wallet_id"`
		Amount      float64   `json:"amount"`
		Status      string    `json:"status"`
		QrCode      string    `json:"qr_code"`
		DeepLink    string    `json:"deep_link"`
		ExpiresAt   time.Time `json:"expires_at"`
		CallbackURL string    `json:"callback_url"`
		CreatedAt   time.Time `json:"created_at"`
	}

	InvoiceCheckResponse struct {
		BaseResponse
		Data InvoiceCheckData `json:"data"`
	}
	InvoiceCheckData struct {
		InvoiceID          string    `json:"invoice_id"`
		Status             string    `json:"status"`
		Amount             float64   `json:"amount"`
		CouponAmount       float64   `json:"coupon_amount"`
		OriginalAmount     float64   `json:"original_amount"`
		PaidAt             time.Time `json:"paid_at"`
		OrganizationRegNum string    `json:"organization_reg_num"`
		OrganizationName   string    `json:"organization_name"`
		// OrganizationPaidAmount is the part of the invoice an organization paid.
		OrganizationPaidAmount float64 `json:"organization_paid_amount"`
		// UserID is the payer. Empty when Tino cannot identify them.
		UserID string `json:"user_id"`
	}
	InvoiceCallbackResponse struct {
		BaseResponse
		Data InvoiceCallbackData `json:"data"`
	}
	InvoiceCallbackData struct {
		InvoiceID      string  `json:"invoice_id"`
		Status         string  `json:"status"`
		Amount         float64 `json:"amount"`
		CouponAmount   float64 `json:"coupon_amount"`
		OriginalAmount float64 `json:"original_amount"`
	}

	UserResponse struct {
		BaseResponse
		Data UserInfoResponse `json:"data"`
	}

	UserInfoResponse struct {
		ProfilePicture string `json:"profile_picture"`
		ID             string `json:"id"`
		Email          string `json:"email"`
		Phone          string `json:"phone"`
		EbarimtNo      string `json:"ebarimt_no"`
		FirstName      string `json:"first_name"`
		LastName       string `json:"last_name"`
		RegNum         string `json:"reg_num"`
		Gender         string `json:"gender"`
		Address        string `json:"address"`
		Age            int    `json:"age"`
		CountryName    string `json:"country_name"`
		KycStatus      string `json:"kyc_status"`
		// TesoEmployee and Student say which kind of user this is; Tino manages both.
		TesoEmployee bool `json:"teso_employee"`
		Student      bool `json:"student"`
		// DiscountTiers is the user's discount by invoice amount, set per
		// merchant. Empty means no discount.
		DiscountTiers []DiscountTier `json:"discount_tiers"`
	}
	// DiscountTier is one amount band of a user's discount. MaxAmount is nil
	// (JSON null) for the top band, which has no upper limit.
	DiscountTier struct {
		MinAmount       float64  `json:"min_amount"`
		MaxAmount       *float64 `json:"max_amount"`
		DiscountPercent float64  `json:"discount_percent"`
	}
)

// auto-settlement outbox structs
type (
	AutoSettlementOutboxResponse struct {
		BaseResponse
		Data AutoSettlementOutboxData `json:"data"`
	}
	AutoSettlementOutboxData struct {
		InvoiceID       string    `json:"invoice_id"`
		InvoicePaid     bool      `json:"invoice_paid"`
		TransactionID   string    `json:"transaction_id"`
		OutboxID        string    `json:"outbox_id"`
		OutboxStatus    string    `json:"outbox_status"`
		TransferSuccess bool      `json:"transfer_success"`
		LastAttemptAt   time.Time `json:"last_attempt_at"`
	}
)

// notification structs
type (
	// NotificationRequest
	// App: URL path segment of the mini-app (e.g. "zahii"). Required.
	// Auth: Тусдаа username password байгаа шүү
	NotificationRequest struct {
		// Auth is sent as an HTTP Basic Authorization header only. It is
		// deliberately excluded from the JSON body: serialising it there put
		// the plaintext password into the request payload as well, where any
		// request-body logging on the gateway or an intermediary would capture
		// it alongside the header.
		Auth   *BasicAuth `json:"-"`
		App    string     `json:"-"`
		UserID string     `json:"user_id"`
		Title  string     `json:"title"`
		Body   string     `json:"body"`
	}
	NotificationResponse struct {
		BaseResponse
	}
)

// User coupon statuses [Хэрэглэгчийн купоны төлөв]
const (
	UserCouponStatusActive    = "active"    // Ашиглах боломжтой
	UserCouponStatusUsed      = "used"      // Ашигласан
	UserCouponStatusExpired   = "expired"   // Хугацаа дууссан
	UserCouponStatusCancelled = "cancelled" // Цуцлагдсан
	UserCouponStatusInactive  = "inactive"  // Одоогоор ашиглах боломжгүй
)

// Coupon types [Купоны төрөл]
const (
	CouponTypeFixed      = "fixed"
	CouponTypePercentage = "percentage"
)

// merchant coupon structs
type (
	// MerchantUser [Төлбөр хийсэн хэрэглэгчийн мэдээлэл]
	MerchantUser struct {
		UserID    string `json:"user_id"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Phone     string `json:"phone"`
		Email     string `json:"email"`
	}
	MerchantUserResponse struct {
		BaseResponse
		Data MerchantUser `json:"data"`
	}

	// Coupon [Merchant-д боломжтой купон]. Type is "fixed" or "percentage".
	Coupon struct {
		CouponID    string    `json:"coupon_id"`
		Name        string    `json:"name"`
		Type        string    `json:"type"`
		Amount      float64   `json:"amount"`
		Description string    `json:"description"`
		StartDate   time.Time `json:"start_date"`
		EndDate     time.Time `json:"end_date"`
	}
	CouponListResponse struct {
		BaseResponse
		MessageKey string   `json:"message_key"`
		Data       []Coupon `json:"data"`
	}

	// AssignCouponRequest [Купон олгох хүсэлт]
	// RequestID is the idempotency key (up to 100 chars): use the invoice id,
	// one assignment per invoice. It is also sent as the Idempotency-Key header.
	AssignCouponRequest struct {
		UserID    string `json:"user_id"`
		RequestID string `json:"request_id,omitempty"`
	}

	// UserCoupon [Хэрэглэгчид олгосон купон]
	UserCoupon struct {
		UserCouponID string `json:"user_coupon_id"`
		CouponID     string `json:"coupon_id"`
		UserID       string `json:"user_id"`
		Status       string `json:"status"`
		UsedCount    int    `json:"used_count"`
		IsAvailable  bool   `json:"is_available"`
		// ExpiresAt is absent in the cancel and list replies.
		ExpiresAt *time.Time `json:"expires_at,omitempty"`
	}
	UserCouponResponse struct {
		BaseResponse
		Data UserCoupon `json:"data"`
	}

	// AssignCouponResponse [Купон олгосон хариу]
	// Created is true for HTTP 201 (new assignment) and false for 200 (an
	// earlier assignment with the same request_id was replayed).
	AssignCouponResponse struct {
		UserCoupon UserCoupon
		Created    bool
	}

	UserCouponList struct {
		Items       []UserCoupon `json:"items"`
		TotalCount  int          `json:"total_count"`
		CurrentPage int          `json:"current_page"`
		PageSize    int          `json:"page_size"`
	}
	UserCouponListResponse struct {
		BaseResponse
		Data UserCouponList `json:"data"`
	}
)
