-- +goose NO TRANSACTION
-- +goose Up
-- Messages of a Thread in id order, in any state: the first sender of a new
-- Thread is found without reading the domain's messages. Built concurrently; a
-- leftover invalid index of an interrupted run is dropped first.
DROP INDEX CONCURRENTLY IF EXISTS email.message_domain_thread_id_idx;
CREATE INDEX CONCURRENTLY message_domain_thread_id_idx
    ON email.message (domain_id, thread_id, id);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS email.message_domain_thread_id_idx;
