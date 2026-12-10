-- ============================================================
-- MaternalCare — add missing vital-sign columns
-- Safe to re-run (IF NOT EXISTS)
-- ============================================================

ALTER TABLE monitoring_ancs ADD COLUMN IF NOT EXISTS heart_rate       SMALLINT;
ALTER TABLE monitoring_ancs ADD COLUMN IF NOT EXISTS temperature      NUMERIC(4,1);
ALTER TABLE monitoring_ancs ADD COLUMN IF NOT EXISTS respiratory_rate SMALLINT;
ALTER TABLE monitoring_ancs ADD COLUMN IF NOT EXISTS spo2             SMALLINT;
ALTER TABLE monitoring_ancs ADD COLUMN IF NOT EXISTS djj              SMALLINT;
ALTER TABLE monitoring_ancs ADD COLUMN IF NOT EXISTS symptoms         TEXT;
ALTER TABLE monitoring_ancs ADD COLUMN IF NOT EXISTS notes            TEXT;
