-- name: InsertPlanningDirectionSet :exec
INSERT INTO planning_direction_sets (id, project_id, artifact_id, analysis_id, brief_id, snapshot)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: GetPlanningDirectionSet :one
SELECT snapshot FROM planning_direction_sets WHERE project_id = $1 AND artifact_id = $2 AND id = $3;
