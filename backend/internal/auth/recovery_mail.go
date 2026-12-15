package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

func NewResendRecoveryMailSender(apiKey, sender string) RecoveryMailSender {
	if apiKey == "" || sender == "" {
		return nil
	}
	client := &http.Client{
		Timeout: 8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return func(ctx context.Context, recipient, code string) error {
		body, err := json.Marshal(map[string]any{
			"from": sender, "to": []string{recipient}, "subject": "InfoCraft | Google account recovery",
			"text": "Mã khôi phục InfoCraft / InfoCraft recovery code\n\n" + code +
				"\n\nNhập mã trong tab InfoCraft đã yêu cầu. Không chia sẻ mã này.\n" +
				"Enter the code in the InfoCraft tab that requested it. Do not share this code.",
		})
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+apiKey)
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			return fmt.Errorf("recovery email provider returned HTTP %d", res.StatusCode)
		}
		return nil
	}
}
