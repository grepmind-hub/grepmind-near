-- Each supplier/merchant maintains its own sequential invoice series (GST Rule 46).
-- Scope document_number uniqueness to (series_id, document_number) so two
-- different merchants do not collide on MRC-INV/2026-27/000001.

ALTER TABLE billing_documents
    DROP CONSTRAINT IF EXISTS billing_documents_document_number_key;

ALTER TABLE billing_documents
    ADD CONSTRAINT billing_documents_series_document_number_key UNIQUE (series_id, document_number);
