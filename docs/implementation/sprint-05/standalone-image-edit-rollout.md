# Standalone image edits: rollout and rollback

Migration `00013` allows a standalone `edit_image` job to have no target frame
or base revision. Generation jobs still require both. Old workers may claim
any job from the shared queue and old readers assume both columns are
non-null, so do not admit standalone edits while old binaries are running.
Apply the migration, replace all API and worker instances, and only then
allow edit traffic.

To roll back this isolated release:

1. Pause new edits at the API/ingress. Keep edit-aware workers running until
   no edit jobs are queued or running. Do not re-send a paid request whose
   outcome is unknown just to drain the queue.
2. With edit admission still paused, follow the deployment's migration
   rollback process. The `00013` down migration refuses active edit jobs and
   adds reserved compatibility fields to terminal standalone jobs without
   deleting jobs, image versions, or assets. A later upgrade restores their
   targetless representation. If newer migrations have already been deployed,
   review them before any schema downgrade; do not blindly roll them back.
3. Only start the old API/worker binaries after the schema is compatible.
   Turning off the edit UI alone is not a safe rollback for old binaries.

The edit form distinguishes between checking the status of an existing job
and starting a new request. A provider outcome that remains unknown may still
have incurred a charge. Checking status only reads the stored job; it does
not submit an edit or claim to have confirmed the external provider result.
