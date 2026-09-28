CREATE TABLE IF NOT EXISTS verification_documents (
    id BIGSERIAL PRIMARY KEY,
    team_id INTEGER NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    document_type VARCHAR(50) NOT NULL,
    storage_key TEXT NOT NULL UNIQUE,
    original_filename TEXT NOT NULL,
    content_type VARCHAR(100) NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 10485760),
    sha256 CHAR(64) NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'APPROVED', 'REJECTED')),
    rejection_reason TEXT,
    uploaded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    reviewed_at TIMESTAMPTZ,
    reviewed_by TEXT,
    CONSTRAINT verification_documents_type_check
        CHECK (document_type IN ('REGISTRATION', 'TEAM_ID', 'OWNER_ID', 'OTHER')),
    CONSTRAINT verification_documents_review_check CHECK (
        (status = 'PENDING' AND reviewed_at IS NULL AND reviewed_by IS NULL)
        OR
        (status IN ('APPROVED', 'REJECTED') AND reviewed_at IS NOT NULL AND reviewed_by IS NOT NULL)
    ),
    CONSTRAINT verification_documents_rejection_check CHECK (
        (status = 'REJECTED' AND rejection_reason IS NOT NULL AND btrim(rejection_reason) <> '')
        OR
        (status <> 'REJECTED' AND rejection_reason IS NULL)
    )
);

CREATE INDEX IF NOT EXISTS idx_verification_documents_team_id
    ON verification_documents(team_id);

CREATE INDEX IF NOT EXISTS idx_verification_documents_status
    ON verification_documents(status);

CREATE INDEX IF NOT EXISTS idx_verification_documents_team_status
    ON verification_documents(team_id, status);
