package tino

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Real sandbox capture, 2026-12-01.
const couponListFixture = `{"status":true,"data":[{"coupon_id":"a686b707-47b4-45e4-a918-3437481d4ae5","name":"Magic box 30k","type":"fixed","amount":30000,"description":"Magic box 30k","start_date":"2026-11-30T00:00:00Z","end_date":"2026-12-31T00:00:00Z"}],"message":"Амжилттай","message_key":"response.success"}`

const userCouponJSON = `{"status":true,"data":{"user_coupon_id":"uc1","coupon_id":"c1","user_id":"u1","status":"active","used_count":0,"is_available":true,"expires_at":"2026-12-17T12:00:00+08:00"}}`

func errBody(w http.ResponseWriter, code int, msg, key string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	fmt.Fprintf(w, `{"status":false,"message":%q,"message_key":%q}`, msg, key)
}

func TestInvoiceCheckUserID(t *testing.T) {
	s, _ := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		jsonOK(w, map[string]any{"status": true, "data": map[string]any{"invoice_id": "i", "status": "paid", "user_id": "U-1"}})
	})
	res, err := newAuthed(t, s.URL, s.URL).CheckInvoice("i")
	if err != nil || res.Data.UserID != "U-1" {
		t.Fatalf("got %+v, %v", res, err)
	}
}

func TestGetMerchantUser(t *testing.T) {
	var method, path string
	s, c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		jsonOK(w, map[string]any{"status": true, "data": map[string]any{
			"user_id": "u1", "first_name": "A", "last_name": "B", "phone": "99", "email": "a@b.c"}})
	})
	u, err := newAuthed(t, s.URL, s.URL).GetMerchantUser("u1")
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodGet || path != "/merchant/users/u1" || c.get(&c.authz) != "Bearer TOK" {
		t.Fatalf("method=%s path=%s auth=%s", method, path, c.get(&c.authz))
	}
	if *u != (MerchantUser{UserID: "u1", FirstName: "A", LastName: "B", Phone: "99", Email: "a@b.c"}) {
		t.Fatalf("got %+v", u)
	}
	if _, err := newAuthed(t, s.URL, s.URL).GetMerchantUser(" "); err == nil {
		t.Fatal("empty id must fail")
	}
}

func TestListCoupons(t *testing.T) {
	var method, path string
	s, c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, couponListFixture)
	})
	list, err := newAuthed(t, s.URL, s.URL).ListCoupons()
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodGet || path != "/merchant/coupons" || c.get(&c.authz) != "Bearer TOK" {
		t.Fatalf("method=%s path=%s", method, path)
	}
	if len(list) != 1 || list[0].CouponID != "a686b707-47b4-45e4-a918-3437481d4ae5" ||
		list[0].Type != CouponTypeFixed || list[0].Amount != 30000 ||
		list[0].StartDate.Year() != 2026 || list[0].EndDate.Month() != 12 {
		t.Fatalf("got %+v", list)
	}
}

func TestAssignCoupon(t *testing.T) {
	for _, tc := range []struct {
		code    int
		created bool
	}{{http.StatusCreated, true}, {http.StatusOK, false}} {
		var method, path, idem, ctype string
		s, c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			method, path, idem, ctype = r.Method, r.URL.Path, r.Header.Get("Idempotency-Key"), r.Header.Get("Content-Type")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tc.code)
			fmt.Fprint(w, userCouponJSON)
		})
		res, err := newAuthed(t, s.URL, s.URL).AssignCoupon("c1", AssignCouponRequest{UserID: "u1", RequestID: "inv-9"})
		if err != nil {
			t.Fatalf("%d: %v", tc.code, err)
		}
		if method != http.MethodPost || path != "/merchant/coupons/c1/assign" || idem != "inv-9" ||
			ctype != "application/json" || c.get(&c.authz) != "Bearer TOK" {
			t.Fatalf("%d: method=%s path=%s idem=%q", tc.code, method, path, idem)
		}
		if got := c.get(&c.body); !strings.Contains(got, `"user_id":"u1"`) || !strings.Contains(got, `"request_id":"inv-9"`) {
			t.Fatalf("body %s", got)
		}
		if res.Created != tc.created || res.UserCoupon.UserCouponID != "uc1" || !res.UserCoupon.IsAvailable ||
			res.UserCoupon.ExpiresAt == nil {
			t.Fatalf("%d: got %+v", tc.code, res)
		}
	}
}

func TestAssignCouponNoRequestIDSendsNoHeader(t *testing.T) {
	var has bool
	s, c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, has = r.Header["Idempotency-Key"]
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, userCouponJSON)
	})
	if _, err := newAuthed(t, s.URL, s.URL).AssignCoupon("c1", AssignCouponRequest{UserID: "u1"}); err != nil {
		t.Fatal(err)
	}
	if has || strings.Contains(c.get(&c.body), "request_id") {
		t.Fatalf("header=%v body=%s", has, c.get(&c.body))
	}
	if _, err := newAuthed(t, s.URL, s.URL).AssignCoupon("c1", AssignCouponRequest{}); err == nil {
		t.Fatal("missing user_id must fail")
	}
}

func TestListUserCoupons(t *testing.T) {
	var method, path, rawQuery string
	s, c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		method, path, rawQuery = r.Method, r.URL.Path, r.URL.RawQuery
		jsonOK(w, map[string]any{"status": true, "data": map[string]any{
			"items": []map[string]any{{"user_coupon_id": "uc1", "coupon_id": "c1", "user_id": "u1",
				"status": "used", "used_count": 1, "is_available": false}},
			"total_count": 1, "current_page": 2, "page_size": 5}})
	})
	cl := newAuthed(t, s.URL, s.URL)
	l, err := cl.ListUserCoupons("u1", 2, 5)
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodGet || path != "/merchant/users/u1/coupons" || rawQuery != "page=2&page_size=5" ||
		c.get(&c.authz) != "Bearer TOK" {
		t.Fatalf("method=%s path=%s q=%s", method, path, rawQuery)
	}
	if l.TotalCount != 1 || l.CurrentPage != 2 || l.PageSize != 5 || len(l.Items) != 1 ||
		l.Items[0].Status != UserCouponStatusUsed || l.Items[0].ExpiresAt != nil {
		t.Fatalf("got %+v", l)
	}
	if _, err := cl.ListUserCoupons("u1", 0, 0); err != nil || rawQuery != "" {
		t.Fatalf("defaults: q=%q err=%v", rawQuery, err)
	}
}

func TestCancelUserCoupon(t *testing.T) {
	var method, path, body string
	s, c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		jsonOK(w, map[string]any{"status": true, "data": map[string]any{
			"user_coupon_id": "uc1", "coupon_id": "c1", "user_id": "u1", "status": "cancelled",
			"used_count": 0, "is_available": false}})
	})
	res, err := newAuthed(t, s.URL, s.URL).CancelUserCoupon("uc1")
	if err != nil {
		t.Fatal(err)
	}
	body = c.get(&c.body)
	if method != http.MethodPost || path != "/merchant/user-coupons/uc1/cancel" || body != "" ||
		c.get(&c.authz) != "Bearer TOK" {
		t.Fatalf("method=%s path=%s body=%q", method, path, body)
	}
	if res.Status != UserCouponStatusCancelled || res.IsAvailable {
		t.Fatalf("got %+v", res)
	}
}

// Every new method maps each error class to an *APIError (or ErrUnauthorized).
func TestCouponErrorClasses(t *testing.T) {
	calls := map[string]func(cl Tino) error{
		"GetMerchantUser": func(cl Tino) error { _, err := cl.GetMerchantUser("u"); return err },
		"ListCoupons":     func(cl Tino) error { _, err := cl.ListCoupons(); return err },
		"AssignCoupon": func(cl Tino) error {
			_, err := cl.AssignCoupon("c", AssignCouponRequest{UserID: "u", RequestID: "r"})
			return err
		},
		"ListUserCoupons":  func(cl Tino) error { _, err := cl.ListUserCoupons("u", 1, 20); return err },
		"CancelUserCoupon": func(cl Tino) error { _, err := cl.CancelUserCoupon("uc"); return err },
	}
	for name, call := range calls {
		for _, code := range []int{400, 404, 409, 422, 500, 503} {
			s, _ := newServer(t, func(w http.ResponseWriter, r *http.Request) {
				errBody(w, code, "Нэхэмжлэл олдсонгүй", "payments.invoice.not_found")
			})
			err := call(newAuthed(t, s.URL, s.URL))
			var apiErr *APIError
			if !errors.As(err, &apiErr) || errors.Is(err, ErrUnauthorized) {
				t.Fatalf("%s/%d: want *APIError, got %v", name, code, err)
			}
			if apiErr.StatusCode != code || apiErr.Message != "Нэхэмжлэл олдсонгүй" ||
				apiErr.MessageKey != "payments.invoice.not_found" {
				t.Fatalf("%s/%d: %+v", name, code, apiErr)
			}
			if !strings.Contains(err.Error(), fmt.Sprintf("(Status: %d)", code)) {
				t.Fatalf("%s/%d: text %q lost the (Status: N) suffix", name, code, err)
			}
		}
		for _, code := range []int{401, 403} {
			s, _ := newServer(t, func(w http.ResponseWriter, r *http.Request) {
				errBody(w, code, "bad token", "auth.invalid")
			})
			err := call(newAuthed(t, s.URL, s.URL))
			var apiErr *APIError
			if !errors.Is(err, ErrUnauthorized) || errors.As(err, &apiErr) {
				t.Fatalf("%s/%d: want ErrUnauthorized only, got %v", name, code, err)
			}
		}
	}
}

func TestAPIErrorNonJSONBodyAndExistingMethods(t *testing.T) {
	s, _ := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprint(w, "<html>bad gateway</html>")
	})
	_, err := newAuthed(t, s.URL, s.URL).CheckInvoice("i")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 502 || apiErr.Message != "" {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(err.Error(), "-Tino response error: <html>bad gateway</html> (Status: 502)") {
		t.Fatalf("existing error text changed: %q", err)
	}
}

func TestCouponNoToken(t *testing.T) {
	if _, err := New("http://x", "http://x", "u", "p").ListCoupons(); !errors.Is(err, ErrNoToken) {
		t.Fatalf("got %v", err)
	}
}
