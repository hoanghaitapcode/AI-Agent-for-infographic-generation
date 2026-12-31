package images

// editPayload is the resolved source and selection shared by the reservation and job.
type editPayload struct {
	Region          *EditRegion `json:"region,omitempty"`
	SourceAssetID   string      `json:"sourceAssetId,omitempty"`
	SourceVersionID string      `json:"sourceVersionId,omitempty"`
}

func (e editPayload) hasReferences() bool {
	return e.Region != nil && e.Region.Composition != nil
}

// Multi-image jobs use a separate source key so older workers cannot edit the base alone.
func (e editPayload) writeTo(payload map[string]any) {
	if e.Region != nil {
		payload["region"] = e.Region
	}
	if e.hasReferences() {
		payload["referenceSourceAssetId"] = e.SourceAssetID
	} else {
		payload["sourceAssetId"] = e.SourceAssetID
	}
	if e.SourceVersionID != "" {
		payload["parentVersionId"] = e.SourceVersionID
	}
}

// The persisted keys are also read by the queue and the version history trigger.
type storedEdit struct {
	ReferenceSource string      `json:"referenceSourceAssetId"`
	SourceAsset     string      `json:"sourceAssetId"`
	Region          *EditRegion `json:"region"`
	ParentVersion   string      `json:"parentVersionId"`
}

func (s storedEdit) restore() editPayload {
	edit := editPayload{Region: s.Region, SourceAssetID: s.SourceAsset, SourceVersionID: s.ParentVersion}
	if edit.hasReferences() && s.ReferenceSource != "" {
		edit.SourceAssetID = s.ReferenceSource
	}
	return edit
}
