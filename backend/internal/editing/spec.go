package editing

import "github.com/jackc/pgx/v5/pgtype"

// Spec preserves all schema-validated element fields, independently of Fabric.
type Spec struct {
	SchemaVersion int              `json:"schemaVersion"`
	DocumentID    pgtype.UUID      `json:"documentId"`
	Revision      int32            `json:"revision"`
	Canvas        map[string]any   `json:"canvas"`
	Theme         map[string]any   `json:"theme"`
	Elements      []map[string]any `json:"elements"`
}

type InvalidDocument struct{ Message string }

func (e *InvalidDocument) Error() string { return e.Message }

type Conflict struct{ CurrentRevision int32 }

func (e *Conflict) Error() string { return "Document has changed in another session." }
