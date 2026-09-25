package generation

type InputRequest struct {
	InputType string `json:"inputType"`
	Content   string `json:"content"`
	URL       string `json:"url,omitempty"`
}

type Template struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Industry     string `json:"industry"`
	Type         string `json:"type"`
	ThumbnailUrl string `json:"thumbnailUrl"`
}

type BrandKitPreset struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	PrimaryColor string `json:"primaryColor"`
	FontFamily   string `json:"fontFamily"`
}

type AnalysisResult struct {
	SuggestedType      string           `json:"suggestedType"`
	Confidence         float64          `json:"confidence"`
	Reasoning          string           `json:"reasoning"`
	SuggestedTemplates []Template       `json:"suggestedTemplates"`
	BrandKitOptions    []BrandKitPreset `json:"brandKitOptions"`
	ProcessingTime     int              `json:"processingTime"`
}

type RenderRequest struct {
	Type       string                 `json:"type"`
	TemplateID string                 `json:"templateId"`
	Data       map[string]interface{} `json:"data"`
	BrandKit   struct {
		PrimaryColor string `json:"primaryColor"`
		FontFamily   string `json:"fontFamily"`
		LogoUrl      string `json:"logoUrl"`
	} `json:"brandKit"`
	Canvas struct {
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"canvas"`
}

type TemplateData struct {
	PrimaryColor string
	FontFamily   string
	Width        int
	Height       int
}
