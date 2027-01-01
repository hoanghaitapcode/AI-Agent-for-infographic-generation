package billing

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	operationBatch    = "batch"
	operationEdit     = "edit"
	operationGenerate = "generate"
)

const maxSafe int64 = 1<<53 - 1
const Sizes = "1024x1024 1280x720 720x1280 1024x768 768x1024 1536x1024 1024x1536 1280x544 1536x1536 2560x1440 1440x2560 2048x1536 1536x2048 2400x1600 1600x2400 2560x1088 2048x2048 3840x2160 2160x3840 3200x2400 2400x3200 3360x2240 2240x3360 3840x1632"

type PriceTier struct {
	Size     string `json:"size"`
	Quality  string `json:"quality"`
	PriceVND int    `json:"priceVnd"`
}
type Prices struct {
	Model                string             `json:"model"`
	DefaultSize          string             `json:"defaultSize"`
	DefaultQuality       string             `json:"defaultQuality"`
	Tiers                []PriceTier        `json:"tiers"`
	EditSurchargeVND     int                `json:"editSurchargeVnd"`
	PromptMaxTokens      int                `json:"promptMaxTokens"`
	PromptFreeTokens     int                `json:"promptFreeTokens"`
	PromptSurchargePer1K int                `json:"promptSurchargePer1kTokens"`
	PromptTokensPerChar  map[string]float64 `json:"promptTokensPerChar"`
	ValidUntil           time.Time          `json:"validUntil"`
}
type Request struct {
	Operation, ProjectID, ArtifactID string
	Input                            json.RawMessage
}
type Item struct {
	AdditionalReferences                     int `json:",omitempty"`
	Prompt, Size, Quality, Binding           string
	Edit, Styled, Compiled, IllustrationOnly bool
}
type Page struct {
	BatchID, PageID, Key string
	Index                int
	Item                 Item
}
type Line struct {
	Index                 int   `json:"index"`
	ReferenceCount        int   `json:"referenceCount"`
	BaseVND               int64 `json:"baseVnd"`
	EditSurchargeVND      int64 `json:"editSurchargeVnd"`
	PromptTokensEstimated int64 `json:"promptTokensEstimated"`
	PromptSurchargeVND    int64 `json:"promptSurchargeVnd"`
	Credits               int64 `json:"credits"`
}
type Quote struct {
	QuoteToken   string    `json:"quoteToken,omitempty"`
	ProjectID    string    `json:"projectId"`
	Operation    string    `json:"operation"`
	Model        string    `json:"model"`
	Size         string    `json:"size"`
	Quality      string    `json:"quality"`
	Units        int       `json:"units"`
	Lines        []Line    `json:"lines"`
	TotalCredits int64     `json:"totalCredits"`
	PriceVersion string    `json:"priceVersion"`
	PricingAsOf  time.Time `json:"pricingAsOf"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

// Only digests, never prompt text, are signed or persisted as approvals.
type Approval struct {
	Quote
	ID, Owner, Environment string
	Bindings, Inputs       []string
	Key                    string `json:"-"`
}

func digest(v any) string {
	data, _ := json.Marshal(v)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
func (s *Service) normalize(i Item) Item {
	if i.Size == "" {
		i.Size = s.cfg.Size
	}
	if i.Quality == "" {
		i.Quality = s.cfg.Quality
	}
	if !i.Edit && !i.Compiled && !i.IllustrationOnly && s.cfg.FormatPrompt != nil {
		i.Prompt = s.cfg.FormatPrompt(i.Prompt, i.Styled)
	}
	i.Binding = ""
	return i
}
func (p *Prices) table() (map[[2]string]int64, error) {
	if p == nil || p.PromptMaxTokens <= 0 || p.PromptFreeTokens < 0 || p.PromptFreeTokens > p.PromptMaxTokens || p.EditSurchargeVND < 0 || p.PromptSurchargePer1K < 0 || int64(p.EditSurchargeVND) > maxSafe {
		return nil, PricingUnavailable
	}
	table := map[[2]string]int64{}
	for _, v := range p.Tiers {
		k := [2]string{v.Size, v.Quality}
		if v.PriceVND <= 0 || int64(v.PriceVND) > maxSafe || table[k] != 0 {
			return nil, PricingUnavailable
		}
		table[k] = int64(v.PriceVND)
	}
	valid := map[[2]string]int64{}
	for _, sz := range strings.Fields(Sizes) {
		for _, q := range []string{"low", "medium", "high"} {
			k := [2]string{sz, q}
			if table[k] == 0 {
				return nil, PricingUnavailable
			}
			valid[k] = table[k]
		}
	}
	return valid, nil
}

func group(r rune) string {
	switch {
	case r < 128:
		return "ascii"
	case unicode.Is(unicode.Latin, r):
		return "latinDau"
	case r >= 0x3000 && r <= 0x303f || r >= 0xff01 && r <= 0xff65:
		return "cjkDau"
	case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana):
		return "cjk"
	case unicode.Is(unicode.Hangul, r):
		return "hangul"
	default:
		return "khac"
	}
}
func (p *Prices) tokens(text string) (int64, error) {
	counts := map[string]int64{}
	for _, r := range text {
		counts[group(r)]++
	}
	total := new(big.Rat)
	for _, name := range []string{"ascii", "latinDau", "cjkDau", "cjk", "hangul", "khac"} {
		factor, ok := new(big.Rat).SetString(strconv.FormatFloat(p.PromptTokensPerChar[name], 'f', -1, 64))
		if !ok || factor.Sign() <= 0 {
			return 0, PricingUnavailable
		}
		total.Add(total, factor.Mul(factor, big.NewRat(counts[name], 1)))
	}
	n, rem := new(big.Int).QuoRem(total.Num(), total.Denom(), new(big.Int))
	if rem.Sign() != 0 {
		n.Add(n, big.NewInt(1))
	}
	if !n.IsInt64() || n.Int64() > int64(p.PromptMaxTokens) || n.Int64() > maxSafe {
		return 0, NewError(422, "prompt_budget_exceeded")
	}
	return n.Int64(), nil
}

func (s *Service) Quote(ctx context.Context, owner, project, operation string, items []Item) (*Quote, error) {
	if s == nil || !s.cfg.SpendingEnabled || len(s.cfg.QuoteKey) < 32 || s.cfg.Pricing == nil {
		return nil, Unavailable
	}
	if len(items) < 1 || len(items) > 5 || operation != operationBatch && (len(items) != 1 || operation != operationGenerate && operation != operationEdit) {
		return nil, InvalidRequest
	}
	p, err := s.cfg.Pricing(ctx)
	now := s.now().UTC()
	if err != nil || p == nil || p.Model != s.cfg.Model || !now.Before(p.ValidUntil) {
		return nil, PricingUnavailable
	}
	table, err := p.table()
	if err != nil {
		return nil, err
	}
	snapshot := *p
	snapshot.ValidUntil = time.Time{}
	q := Quote{ProjectID: project, Model: p.Model, Operation: operation, Units: len(items), PriceVersion: "gpti2-" + digest([]any{"v1", snapshot}), PricingAsOf: p.ValidUntil.UTC().Add(-5 * time.Minute), ExpiresAt: now.Add(5 * time.Minute)}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, Unavailable
	}
	a := Approval{ID: fmt.Sprintf("%x-%x-%x-%x-%x", nonce[:4], nonce[4:6], nonce[6:8], nonce[8:10], nonce[10:]), Owner: owner, Environment: s.cfg.Environment}
	for idx, raw := range items {
		i := s.normalize(raw)
		if idx == 0 {
			q.Size, q.Quality = i.Size, i.Quality
		}
		base := table[[2]string{i.Size, i.Quality}]
		if base == 0 || i.Size != q.Size || i.Quality != q.Quality || i.Edit != (operation == operationEdit) || strings.TrimSpace(i.Prompt) == "" {
			return nil, InvalidRequest
		}
		l, err := p.quoteLine(i, idx+1, base)
		if err != nil {
			return nil, err
		}
		q.TotalCredits += l.Credits
		if q.TotalCredits > maxSafe {
			return nil, PricingUnavailable
		}
		q.Lines = append(q.Lines, l)
		a.Bindings = append(a.Bindings, digest(raw.Binding))
		a.Inputs = append(a.Inputs, digest(i))
	}
	a.Quote = q
	data, err := json.Marshal(a)
	if err != nil {
		return nil, Unavailable
	}
	enc := base64.RawURLEncoding
	q.QuoteToken = enc.EncodeToString(data) + "." + enc.EncodeToString(s.mac(data))
	return &q, nil
}

func (p *Prices) quoteLine(i Item, index int, base int64) (Line, error) {
	tokens, err := p.tokens(i.Prompt)
	if err != nil {
		return Line{}, err
	}
	l := Line{Index: index, BaseVND: base, PromptTokensEstimated: tokens}
	if i.Edit {
		if i.AdditionalReferences < 0 || i.AdditionalReferences > 7 {
			return Line{}, InvalidRequest
		}
		l.ReferenceCount = 1 + i.AdditionalReferences
		l.EditSurchargeVND = int64(p.EditSurchargeVND) * int64(l.ReferenceCount)
	}
	extra := max(int64(0), tokens-int64(p.PromptFreeTokens))
	rate := int64(p.PromptSurchargePer1K)
	if extra > 0 && rate > (maxSafe-999)/extra {
		return Line{}, PricingUnavailable
	}
	l.PromptSurchargeVND = (extra*rate + 999) / 1000
	l.Credits = base + l.EditSurchargeVND + l.PromptSurchargeVND
	return l, nil
}
func (s *Service) mac(data []byte) []byte {
	h := hmac.New(sha256.New, s.cfg.QuoteKey)
	h.Write([]byte("infocraft:quote:v1:"))
	h.Write(data)
	return h.Sum(nil)
}
func (s *Service) Authorize(ctx context.Context, owner, operation, token string, items []Item) (*Approval, error) {
	if s == nil || !s.cfg.SpendingEnabled || len(s.cfg.QuoteKey) < 32 {
		return nil, Unavailable
	}
	if token == "" {
		return nil, QuoteRequired
	}
	body, signature, ok := strings.Cut(token, ".")
	if !ok || len(token) > 16384 {
		return nil, QuoteMismatch
	}
	enc := base64.RawURLEncoding.Strict()
	data, err := enc.DecodeString(body)
	if err != nil || enc.EncodeToString(data) != body || !hmac.Equal([]byte(enc.EncodeToString(s.mac(data))), []byte(signature)) {
		return nil, QuoteMismatch
	}
	var a Approval
	if json.Unmarshal(data, &a) != nil || a.Owner != owner || a.Environment != s.cfg.Environment || a.Model != s.cfg.Model || a.Operation != operation || a.Units != len(items) || len(a.Inputs) != len(items) || len(a.Bindings) != len(items) || len(a.Lines) != len(items) {
		return nil, QuoteMismatch
	}
	if !s.now().Before(a.ExpiresAt) {
		return nil, QuoteExpired
	}
	for j, i := range items {
		if a.Bindings[j] != digest(i.Binding) || a.Inputs[j] != digest(s.normalize(i)) {
			return nil, QuoteMismatch
		}
	}
	return &a, nil
}
