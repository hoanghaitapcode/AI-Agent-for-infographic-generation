// Package sepay implements the gateway protocol. Only merchant configuration
// and persisted order data may contribute to checkout or verification URLs.
package sepay

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

const environmentSandbox = "sandbox"

type Config struct {
	Environment                                    string
	TopupsEnabled                                  bool
	MerchantID, SecretKey, IPNSecret, ReturnOrigin string
	MinTopupVND, MaxTopupVND                       int64
}

func (c Config) Validate() error {
	if c.Environment != environmentSandbox && c.Environment != "production" {
		return errors.New("invalid SePay environment")
	}
	if c.MinTopupVND <= 0 || c.MinTopupVND > c.MaxTopupVND || c.MaxTopupVND > 1<<53-1 {
		return errors.New("invalid top-up limits")
	}
	// Credentials remain necessary for outstanding orders when admission stops.
	if c.MerchantID == "" || c.MerchantID == "0" || len(c.MerchantID) > 128 ||
		strings.ContainsAny(c.MerchantID, " \r\n\t:,=") || strings.TrimSpace(c.SecretKey) == "" ||
		strings.TrimSpace(c.IPNSecret) == "" || c.SecretKey == c.IPNSecret ||
		strings.ContainsAny(c.SecretKey+c.IPNSecret, "\r\n") ||
		(c.Environment == environmentSandbox && strings.HasPrefix(c.SecretKey, "spsk_live_")) ||
		(c.Environment == "production" && strings.HasPrefix(c.SecretKey, "spsk_test_")) {
		return errors.New("missing or inconsistent SePay credentials")
	}
	origin, err := url.Parse(c.ReturnOrigin)
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil ||
		strings.ContainsAny(origin.Host, ",=") || strings.TrimSuffix(c.ReturnOrigin, "/") != "https://"+origin.Host {
		return errors.New("SePay requires a trusted HTTPS return origin")
	}
	return nil
}

type Field struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}
type Form struct {
	Method string  `json:"method"`
	Action string  `json:"action"`
	Fields []Field `json:"fields"`
}

func (c Config) endpoint(host string) string {
	if c.Environment == environmentSandbox {
		host += "-sandbox"
	}
	return "https://" + host + ".sepay.vn/v1/"
}

// Checkout signs the ordered, unescaped values before adding the two unsigned fields.
func (c Config) Checkout(id, invoice, customer string, amount int64) Form {
	back := strings.TrimSuffix(c.ReturnOrigin, "/") + "/billing/orders/" + id
	price := strconv.FormatInt(amount, 10)
	fields := []Field{
		{"order_amount", price}, {"merchant", c.MerchantID}, {"currency", currencyVND},
		{"operation", "PURCHASE"}, {"order_description", "InfoCraft " + price},
		{"order_invoice_number", invoice}, {"customer_id", customer}, {"payment_method", bankTransfer},
		{"success_url", back}, {"error_url", back}, {"cancel_url", back},
	}
	values := make([]string, 0, len(fields))
	for _, f := range fields {
		if f.Value != "" && f.Value != "0" {
			values = append(values, f.Name+"="+f.Value)
		}
	}
	mac := hmac.New(sha256.New, []byte(c.SecretKey))
	mac.Write([]byte(strings.Join(values, ",")))
	fields = append(fields, Field{"lang", "vi"}, Field{"signature", base64.StdEncoding.EncodeToString(mac.Sum(nil))})
	return Form{Method: "POST", Action: c.endpoint("pay") + "checkout/init", Fields: fields}
}
