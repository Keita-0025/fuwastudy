-- Modify "families" table
ALTER TABLE "families" ADD COLUMN "line_report_frequency" text NOT NULL DEFAULT 'daily';
-- Modify "line_reports" table
ALTER TABLE "line_reports" ADD COLUMN "child_id" text NOT NULL DEFAULT '', ADD COLUMN "trigger_source" text NOT NULL DEFAULT 'manual', ADD COLUMN "retry_key" text NOT NULL DEFAULT '';
-- Create index "idx_line_reports_scheduled_unique" to table: "line_reports"
CREATE UNIQUE INDEX "idx_line_reports_scheduled_unique" ON "line_reports" ("family_id", "child_id", "report_date") WHERE ((trigger_source = 'scheduled'::text) AND (status = ANY (ARRAY['sent'::text, 'preview_saved'::text])));
