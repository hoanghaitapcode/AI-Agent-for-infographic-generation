package sepay_test

import (
	"infocraft.local/api/internal/billing/sepay"
	"testing"
)

func example() sepay.Config {
	return sepay.Config{
		Environment: "sandbox", TopupsEnabled: true, MerchantID: "EXAMPLE_MERCHANT",
		SecretKey: "infocraft-example-only", IPNSecret: "example-notification-only",
		ReturnOrigin: "https://app.example.org", MinTopupVND: 10000, MaxTopupVND: 5000000,
	}
}

func TestCheckoutContract(t *testing.T) {
	c := example()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	f := c.Checkout("099a4f55-2c50-4490-8517-be4e38b9dbf1", "IC202612280001", "IC_CUS_BAF4017A94FD4A65", 50000)
	if f.Method != "POST" || f.Action != "https://pay-sandbox.sepay.vn/v1/checkout/init" || len(f.Fields) != 13 {
		t.Fatalf("unexpected form: %+v", f)
	}
	names := []string{"order_amount", "merchant", "currency", "operation", "order_description", "order_invoice_number", "customer_id", "payment_method", "success_url", "error_url", "cancel_url", "lang", "signature"}
	for i, n := range names {
		if f.Fields[i].Name != n {
			t.Errorf("field %d expected %s", i, n)
		}
	}
	if f.Fields[7].Value != "BANK_TRANSFER" || f.Fields[11].Value != "vi" || f.Fields[12].Value != "g5k7pssH9G+vN9aZ8HjlLDoWleL0jKbsj/DDgR0Aw/I=" {
		t.Errorf("incorrect signed fields: %+v", f.Fields)
	}
	for _, bad := range []string{"http://site.invalid", "https://app.example.org/path", "https://a@b", "https://a.invalid?d=e", "https://a.invalid#x", "https://a.invalid,e=0"} {
		c.ReturnOrigin = bad
		if c.Validate() == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
