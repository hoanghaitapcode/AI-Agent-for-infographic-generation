package httpserver

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/billing"
	imgprovider "infocraft.local/api/internal/images/provider"
	"infocraft.local/api/internal/platform/config"
	"strconv"
	"strings"
)

// ConfigureBilling runs before any worker can claim jobs. A database that has
// already processed payments must never silently revert to free platform jobs.
func ConfigureBilling(ctx context.Context, pool *pgxpool.Pool, c config.RuntimeConfig, env func(string) string) (*billing.Service, *imgprovider.GPTi2Pricing, error) {
	enabled, err := config.ParseBool("BILLING_ENABLED", env("BILLING_ENABLED"), false)
	if err != nil {
		return nil, nil, err
	}
	topups, err := config.ParseBool("BILLING_TOPUPS_ENABLED", env("BILLING_TOPUPS_ENABLED"), false)
	if err != nil {
		return nil, nil, err
	}
	spending, err := config.ParseBool("BILLING_SPENDING_ENABLED", env("BILLING_SPENDING_ENABLED"), false)
	if err != nil {
		return nil, nil, err
	}
	if !enabled {
		if topups || spending {
			return nil, nil, errors.New("payment operations require BILLING_ENABLED")
		}
		return nil, nil, checkDisabledBilling(ctx, pool)
	}
	if pool == nil {
		return nil, nil, errors.New("billing requires PostgreSQL")
	}
	if spending && c.ImageProviderMode != config.ProviderModeReal {
		return nil, nil, errors.New("billing spending requires a real system image provider")
	}
	limits := []int64{10000, 5000000}
	for i, name := range []string{"BILLING_MIN_TOPUP_VND", "BILLING_MAX_TOPUP_VND"} {
		if value := env(name); value != "" {
			limits[i], err = strconv.ParseInt(value, 10, 64)
			if err != nil {
				return nil, nil, errors.New("invalid " + name)
			}
		}
	}
	p := billing.PaymentConfig{Environment: env("SEPAY_ENVIRONMENT"), TopupsEnabled: topups, MerchantID: env("SEPAY_MERCHANT_ID"), SecretKey: env("SEPAY_MERCHANT_SECRET"), IPNSecret: env("SEPAY_IPN_SECRET"), ReturnOrigin: env("BILLING_RETURN_ORIGIN"), MinTopupVND: limits[0], MaxTopupVND: limits[1]}
	key := env("BILLING_QUOTE_SECRET")
	if len(strings.TrimSpace(key)) < 32 || key == p.SecretKey || key == p.IPNSecret {
		return nil, nil, errors.New("BILLING_QUOTE_SECRET requires an independent key of at least 32 bytes")
	}
	prices := imgprovider.NewGPTi2Pricing(c.GPTI2Model, c.GPTI2Size, c.GPTI2Quality)
	model, size, quality := prices.Defaults()
	cfg := billing.Config{PaymentConfig: p, QuoteKey: []byte(key), SpendingEnabled: spending, Model: model, Size: size, Quality: quality, FormatPrompt: imgprovider.FormatGenerationPrompt, Pricing: prices.Current}
	if p.Environment == "production" {
		cfg.QR = billing.QRConfig{
			Bank: strings.TrimSpace(env("SEPAY_QR_BANK")), Account: strings.TrimSpace(env("SEPAY_QR_ACCOUNT")),
			WebhookSecret: strings.TrimSpace(env("SEPAY_WEBHOOK_SECRET")), Token: strings.TrimSpace(env("SEPAY_API_TOKEN")),
		}
	}
	if c.ImageProviderMode == config.ProviderModeReal {
		gateway := imgprovider.NewGPTi2Adapter(imgprovider.Config{APIKey: c.GPTI2APIKey, BaseURL: c.GPTI2BaseURL})
		cfg.LookupCost = gateway.LookupCost
	}
	wallet := billing.New(pool, cfg)
	if err := wallet.BindPaymentEnvironment(ctx); err != nil {
		return nil, nil, err
	}
	return wallet, prices, nil
}

func checkDisabledBilling(ctx context.Context, pool *pgxpool.Pool) error {
	if pool != nil {
		var migrated, bound bool
		if err := pool.QueryRow(ctx, "SELECT to_regclass('public.payment_merchant') IS NOT NULL").Scan(&migrated); err != nil {
			return errors.New("cannot check payment migration")
		}
		if migrated {
			if err := pool.QueryRow(ctx, "SELECT EXISTS(SELECT FROM public.payment_merchant)").Scan(&bound); err != nil || bound {
				return errors.New("payment database requires BILLING_ENABLED, pause admission with the individual switches")
			}
		}
	}
	return nil
}
