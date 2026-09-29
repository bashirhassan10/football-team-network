-- Keep rejected verification attempts as history while ensuring a team has
-- at most one active document of each type.
--
-- Run the duplicate check before creating the index so an existing inconsistent
-- database fails with a clear error instead of silently choosing a record.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM verification_documents
        WHERE status IN ('PENDING', 'APPROVED')
        GROUP BY team_id, document_type
        HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION 'duplicate active verification documents must be resolved before migration 009';
    END IF;
END
$$;

CREATE UNIQUE INDEX IF NOT EXISTS uq_verification_documents_active_team_type
    ON verification_documents(team_id, document_type)
    WHERE status IN ('PENDING', 'APPROVED');
