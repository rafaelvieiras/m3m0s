-- +goose Up
-- Clear the extraction tag that leaked into extracted facts (#65).
--
-- The retroactive job copies the metadata of the entry it is repairing into
-- every fact it creates, so a repaired raw fallback handed its own
-- "raw-fallback" tag (and the "auto" capture marker) to the facts. Those facts
-- are healthy: they came out of a successful extraction. The tag made Insights
-- count them as a pending repair that would never be retried — the job skips
-- anything that already has source_content_ref — so the backlog it feeds never
-- goes down.
--
-- An entry with the tag AND a source reference is by definition one of those
-- facts: a genuine raw fallback of a piece has no reference (the reference is
-- written only when the piece extracted). Safe to run on any database: on a
-- clean one it matches no row.
UPDATE entries
SET metadata_json = json_remove(metadata_json, '$.extraction', '$.capture')
WHERE json_extract(metadata_json, '$.extraction') = 'raw-fallback'
  AND json_extract(metadata_json, '$.source_content_ref') IS NOT NULL;

-- +goose Down
-- Nothing to undo: the tag carried no information about the entry itself.
SELECT 1;
