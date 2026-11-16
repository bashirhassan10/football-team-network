-- Preserve historical verification documents and introduce a distinct coach letter type.
ALTER TABLE verification_documents DROP CONSTRAINT IF EXISTS verification_documents_type_check;
ALTER TABLE verification_documents ADD CONSTRAINT verification_documents_type_check
 CHECK (document_type IN ('REGISTRATION', 'TEAM_ID', 'OWNER_ID', 'COACH_LETTER', 'OTHER'));
