-- Apply after 025 and existing deletion tables; no account data is erased.
BEGIN;
ALTER TABLE public.account_deletion_requests DROP CONSTRAINT IF EXISTS account_deletion_requests_status_check;
ALTER TABLE public.account_deletion_requests ADD CONSTRAINT account_deletion_requests_status_check
 CHECK(status IN ('PENDING','UNDER_REVIEW','AWAITING_VERIFICATION','REJECTED','APPROVED_FOR_DELETION','COMPLETED','CANCELLED'));
CREATE TABLE IF NOT EXISTS public.deletion_auth_windows (
 team_id integer PRIMARY KEY REFERENCES public.teams(id),
 window_start timestamptz NOT NULL DEFAULT now(), attempts integer NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS deletion_requests_team_created ON public.account_deletion_requests(team_id,created_at DESC);
COMMIT;
