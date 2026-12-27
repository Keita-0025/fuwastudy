-- Modify "families" table
ALTER TABLE "families" ADD COLUMN "timezone" text NOT NULL DEFAULT 'Asia/Tokyo', ADD COLUMN "day_rollover_hour" integer NOT NULL DEFAULT 4;
-- Modify "family_sessions" table
ALTER TABLE "family_sessions" ADD COLUMN "active_child_id" text NOT NULL DEFAULT '';
-- Create "children" table
CREATE TABLE "children" (
  "id" text NOT NULL,
  "family_id" text NOT NULL,
  "name" text NOT NULL,
  "theme_id" text NOT NULL DEFAULT 'sky',
  "started_at" timestamptz NOT NULL DEFAULT now(),
  "created_at" timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY ("id"),
  CONSTRAINT "children_family_id_fkey" FOREIGN KEY ("family_id") REFERENCES "families" ("id") ON UPDATE NO ACTION ON DELETE CASCADE
);
-- Create index "idx_children_family" to table: "children"
CREATE INDEX "idx_children_family" ON "children" ("family_id", "created_at");
