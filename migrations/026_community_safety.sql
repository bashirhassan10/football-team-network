-- Staging first. Apply before enabling COMMUNITY_SAFETY_ENABLED=true.
BEGIN;
CREATE TABLE IF NOT EXISTS community_acceptances (
 team_id integer NOT NULL REFERENCES teams(id), version text NOT NULL,
 accepted_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(team_id,version)
);
CREATE TABLE IF NOT EXISTS team_blocks (
 blocker_team_id integer NOT NULL REFERENCES teams(id), blocked_team_id integer NOT NULL REFERENCES teams(id),
 created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(blocker_team_id,blocked_team_id),
 CHECK(blocker_team_id <> blocked_team_id)
);
CREATE INDEX IF NOT EXISTS team_blocks_reverse ON team_blocks(blocked_team_id,blocker_team_id);
CREATE TABLE IF NOT EXISTS community_reports (
 id bigserial PRIMARY KEY, reporter_team_id integer NOT NULL REFERENCES teams(id),
 target_team_id integer NOT NULL REFERENCES teams(id), message_id integer REFERENCES match_messages(id),
 reason text NOT NULL CHECK(reason IN ('HARASSMENT','THREATS','CHILD_SAFETY','SPAM','IMPERSONATION','OTHER')),
 details text NOT NULL DEFAULT '', evidence text NOT NULL,
 status text NOT NULL DEFAULT 'OPEN' CHECK(status IN ('OPEN','REVIEWING','RESOLVED','DISMISSED')),
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 CHECK(reporter_team_id <> target_team_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS community_report_open_message ON community_reports(reporter_team_id,message_id) WHERE message_id IS NOT NULL AND status IN ('OPEN','REVIEWING');
CREATE UNIQUE INDEX IF NOT EXISTS community_report_open_team ON community_reports(reporter_team_id,target_team_id) WHERE message_id IS NULL AND status IN ('OPEN','REVIEWING');
CREATE TABLE IF NOT EXISTS community_suspensions (
 team_id integer PRIMARY KEY REFERENCES teams(id), active boolean NOT NULL DEFAULT true, updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS community_moderation_audit (
 id bigserial PRIMARY KEY, report_id bigint NOT NULL REFERENCES community_reports(id),
 action text NOT NULL, note text NOT NULL, actor text NOT NULL DEFAULT 'ADMIN_API_KEY',
 created_at timestamptz NOT NULL DEFAULT now()
);
COMMIT;
