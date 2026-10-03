package versions

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/editing"
)

// DocumentSaver defines the editing operations required by restore.
type DocumentSaver interface {
	Save(ctx context.Context, owner, project pgtype.UUID, baseRevision int32, raw json.RawMessage) (json.RawMessage, error)
	Get(ctx context.Context, owner, project pgtype.UUID) (json.RawMessage, error)
}

// VersionGetter defines the snapshot retrieval contract.
type VersionGetter interface {
	Get(ctx context.Context, owner, project pgtype.UUID, revision int32) (json.RawMessage, error)
}

// RestoreService coordinates restoring a historical snapshot into a new revision.
type RestoreService struct {
	getter VersionGetter
	saver  DocumentSaver
}

func NewRestoreService(getter VersionGetter, saver DocumentSaver) *RestoreService {
	return &RestoreService{getter: getter, saver: saver}
}

// Restore reads the source snapshot, keeps the current document identity,
// sets candidate.revision = baseRevision, and passes it through editing.Service.Save.
func (s *RestoreService) Restore(ctx context.Context, owner, project pgtype.UUID, sourceRevision, baseRevision int32) (json.RawMessage, error) {
	if sourceRevision < 1 || baseRevision < 1 {
		return nil, &editing.InvalidDocument{Message: "sourceRevision and baseRevision must be positive integers."}
	}

	// 1. Đọc snapshot nguồn. Nếu project không tồn tại hoặc không thuộc owner, trả pgx.ErrNoRows -> 404.
	sourceRaw, err := s.getter.Get(ctx, owner, project, sourceRevision)
	if err != nil {
		return nil, err
	}

	// 2. Đọc document hiện tại để lấy đúng DocumentID của row.
	currentRaw, err := s.saver.Get(ctx, owner, project)
	if err != nil {
		return nil, err
	}
	currentDoc, err := editing.Parse(currentRaw)
	if err != nil {
		return nil, fmt.Errorf("current document is invalid: %w", err)
	}

	// 3. Parse nội dung của snapshot nguồn.
	candidate, err := editing.Parse(sourceRaw)
	if err != nil {
		return nil, fmt.Errorf("source snapshot is invalid: %w", err)
	}

	// 4. Giữ nguyên DocumentID của tài liệu hiện tại, đặt revision = baseRevision.
	candidate.DocumentID = currentDoc.DocumentID
	candidate.Revision = baseRevision

	candidateRaw, err := json.Marshal(candidate)
	if err != nil {
		return nil, fmt.Errorf("failed to serialize candidate spec: %w", err)
	}

	// 5. Đi qua đường Save dùng chung của editing.Service:
	// - Kiểm tra khóa project -> document
	// - Kiểm tra stale baseRevision (trả 409 conflict nếu khác)
	// - Kiểm tra locks của bản hiện tại: ValidateLocks(previous, next) (trả 422 nếu vi phạm)
	// - Kiểm tra assets của snapshot phải tồn tại và thuộc project (trả 422 nếu thiếu)
	// - Tăng revision lên baseRevision + 1
	// - Tạo snapshot mới và cập nhật updated_at trong cùng một transaction (rollback nếu lỗi)
	return s.saver.Save(ctx, owner, project, baseRevision, candidateRaw)
}
