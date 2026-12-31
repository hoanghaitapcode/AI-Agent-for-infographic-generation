package sepay

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// SePay's bank transaction API uses UUIDs. The numeric id in a webhook is
// only a delivery deduplication key, never a gateway transaction UUID.
type Transfer struct {
	Bank, Account, Code string
	Amount              int64
	Created, Expires    time.Time
}

var qrInvoice = regexp.MustCompile(`^IC[A-F0-9]{16}$`)

// TransferCode accepts one complete InfoCraft reference when SePay hasn't
// extracted a code. Never substitute a different code or match a substring.
func TransferCode(code, content string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code != "" && !qrInvoice.MatchString(code) {
		return ""
	}
	found := ""
	for _, word := range strings.FieldsFunc(strings.ToUpper(content), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if !qrInvoice.MatchString(word) {
			continue
		}
		if found != "" || (code != "" && word != code) {
			return ""
		}
		found = word
	}
	if code != "" {
		return code
	}
	return found
}

func (t Transfer) Verify(ctx context.Context, transport http.RoundTripper, token string) Verification {
	retry := Verification{Status: VerificationRetry, Reason: "gateway_unavailable"}
	if strings.TrimSpace(token) == "" {
		return retry
	}
	query := url.Values{"q": {t.Code}, "transfer_type": {"in"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://userapi.sepay.vn/v2/transactions?"+query.Encode(), nil)
	if err != nil {
		return retry
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	v, data := fetchVerification(req, transport)
	if v.HTTPCode != http.StatusOK || len(data) == 0 {
		return v
	}
	var result struct {
		Status string `json:"status"`
		Data   []struct {
			ID      string      `json:"id"`
			Code    string      `json:"code"`
			Content string      `json:"transaction_content"`
			Date    string      `json:"transaction_date"`
			Account string      `json:"account_number"`
			Bank    string      `json:"bank_brand_name"`
			Type    string      `json:"transfer_type"`
			In      json.Number `json:"amount_in"`
			Out     json.Number `json:"amount_out"`
		} `json:"data"`
		Meta struct {
			Pagination struct {
				More  bool `json:"has_more"`
				Total int  `json:"total"`
			} `json:"pagination"`
		} `json:"meta"`
	}
	if !ValidJSON(data) || json.Unmarshal(data, &result) != nil || result.Status != "success" || result.Data == nil {
		return v
	}
	v.Status, v.Reason = VerificationPending, "pending"
	if result.Meta.Pagination.More || result.Meta.Pagination.Total > len(result.Data) {
		v.Status, v.Reason = VerificationReview, "ambiguous_transfer"
		return v
	}
	for _, x := range result.Data {
		// q also matches arbitrary substrings of references and descriptions.
		if t.Code == "" || TransferCode(x.Code, x.Content) != t.Code || !strings.EqualFold(x.Bank, t.Bank) || x.Account != t.Account || x.Type != "in" {
			continue
		}
		id, valid := (Transaction{ID: x.ID}).UUID()
		at, err := time.ParseInLocation(time.DateTime, x.Date, time.FixedZone("ICT", 7*3600))
		// MB may report only the minute of a transfer. Only the exact start
		// of the creation minute is eligible for this exception.
		creationMinute := strings.EqualFold(t.Bank, "MBBank") && at.Equal(t.Created.Truncate(time.Minute))
		if !valid || !money(x.In.String(), t.Amount) || NormalizeAmount(x.Out.String()) != "0" ||
			err != nil || (at.Before(t.Created.Truncate(time.Second)) && !creationMinute) || !at.Before(t.Expires) || v.TransactionID != "" {
			v.Status, v.Reason = VerificationReview, "ambiguous_transfer"
			return v
		}
		v.Status, v.Reason, v.TransactionID = VerificationPaid, "transfer_confirmed", id.String()
	}
	return v
}
