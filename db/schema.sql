-- ============================================================
-- MaternalCare Database Schema — PostgreSQL
-- Sistem Informasi Monitoring TTV Ibu Hamil & ANC
-- ============================================================

-- NOTE: create the database and connect to it BEFORE running this file:
--   createdb maternalcare && psql -d maternalcare -f schema.sql

-- --------------------------------------------------------
-- USERS: Admin / Bidan / Dokter
-- --------------------------------------------------------
CREATE TABLE IF NOT EXISTS users (
    id            BIGSERIAL PRIMARY KEY,
    username      VARCHAR(100)  UNIQUE NOT NULL,
    email         VARCHAR(255)  UNIQUE NOT NULL,
    password_hash VARCHAR(255)  NOT NULL,
    full_name     VARCHAR(150)  NOT NULL,
    role          VARCHAR(30)   DEFAULT 'bidan',
    is_active     BOOLEAN       DEFAULT TRUE,
    created_at    TIMESTAMPTZ   DEFAULT NOW(),
    updated_at    TIMESTAMPTZ   DEFAULT NOW()
);

COMMENT ON COLUMN users.role IS 'admin | dokter | bidan | pasien';
COMMENT ON COLUMN patients.user_id IS 'Akun login pasien (role=pasien) pemilik data ini';

-- --------------------------------------------------------
-- PATIENTS: Data ibu hamil
-- --------------------------------------------------------
CREATE TABLE IF NOT EXISTS patients (
    id                BIGSERIAL PRIMARY KEY,
    user_id           BIGINT         REFERENCES users(id) ON DELETE SET NULL,
    nik               VARCHAR(16)    UNIQUE NOT NULL,
    full_name         VARCHAR(150)   NOT NULL,
    birth_date        DATE,
    phone             VARCHAR(20),
    address           TEXT,
    emergency_contact VARCHAR(150),
    emergency_phone   VARCHAR(20),
    gravida           SMALLINT       DEFAULT 0,
    para              SMALLINT       DEFAULT 0,
    has_hypertension  BOOLEAN        DEFAULT FALSE,
    has_diabetes      BOOLEAN        DEFAULT FALSE,
    blood_type        VARCHAR(5),
    lmp_date          DATE,                          -- Hari Pertama Haid Terakhir
    hpl               DATE,                          -- Tanggal Perkiraan Persalinan
    status            VARCHAR(30)    DEFAULT 'aktif',
    trimester         SMALLINT,                      -- 1..3, derived from LMP
    pregnancy_days    INTEGER,                       -- days since LMP
    created_at        TIMESTAMPTZ   DEFAULT NOW(),
    updated_at        TIMESTAMPTZ   DEFAULT NOW()
);

COMMENT ON COLUMN patients.status IS 'aktif | selesai | melahirkan | abortus';

-- Compute gestational info before insert
CREATE OR REPLACE FUNCTION calc_pregnancy_info(p_lmp DATE)
RETURNS TABLE(trimester SMALLINT, pregnancy_days INTEGER) AS $$
BEGIN
    RETURN QUERY
    SELECT
        GREATEST(1, LEAST(3, CEIL((CURRENT_DATE - p_lmp)::numeric / 70)))::SMALLINT,
        (CURRENT_DATE - p_lmp)::INTEGER;
END;
$$ LANGUAGE plpgsql;

-- --------------------------------------------------------
-- MONITORING ANCS: Kunjungan ANC + Tanda-tanda Vital
-- --------------------------------------------------------
CREATE TABLE IF NOT EXISTS monitoring_ancs (
    id                   BIGSERIAL PRIMARY KEY,
    patient_id           BIGINT REFERENCES patients(id) ON DELETE CASCADE,
    visit_date           DATE           NOT NULL,
    gestational_week     SMALLINT,
    bp_systolic          SMALLINT,                     -- Tekanan Darah Sistolik
    bp_diastolic         SMALLINT,                     -- Tekanan Darah Diastolik
    heart_rate           SMALLINT,                     -- Nadi Ibu (bpm)
    temperature          NUMERIC(4,1),                 -- Suhu Tubuh (°C)
    respiratory_rate     SMALLINT,                     -- Laju Napas (x/mnt)
    spo2                 SMALLINT,                     -- SpO2 (%)
    djj                  SMALLINT,                     -- Denyut Jantung Janin (bpm)
    rbu                  VARCHAR(10),                  -- Rute Bawah Urinary
    hb_level             NUMERIC(4,1),                 -- Hemoglobin (g/dL)
    uterine_height       NUMERIC(5,1),                 -- Tinggi Fundus Uteri (cm)
    vaccination_tt       BOOLEAN       DEFAULT FALSE,  -- Imunisasi TT
    tetanus_toxoid_done  BOOLEAN       DEFAULT FALSE,
    fever                BOOLEAN       DEFAULT FALSE,
    headache             BOOLEAN       DEFAULT FALSE,
    edema                BOOLEAN       DEFAULT FALSE,
    symptoms             TEXT,                         -- Keluhan penyerta (comma-separated)
    complications        TEXT,
    recommendation       TEXT,
    notes                TEXT,
    created_by           BIGINT REFERENCES users(id),
    created_at           TIMESTAMPTZ   DEFAULT NOW()
);

-- Status computed column view
CREATE OR REPLACE VIEW monitoring_status AS
SELECT
    ma.*,
    CASE
        WHEN ma.bp_systolic >= 160 OR ma.bp_diastolic >= 110 THEN 'Bahaya'
        WHEN ma.bp_systolic >= 140 OR ma.bp_diastolic >= 90 THEN 'Waspada'
        WHEN ma.djj IS NOT NULL AND (ma.djj < 110 OR ma.djj > 160) THEN 'Waspada'
        WHEN ma.temperature >= 38.0 OR ma.fever THEN 'Waspada'
        WHEN ma.spo2 IS NOT NULL AND ma.spo2 < 95 THEN 'Bahaya'
        WHEN ma.hb_level IS NOT NULL AND ma.hb_level < 11 THEN 'Waspada'
        ELSE 'Normal'
    END AS clinical_status
FROM monitoring_ancs ma;

-- --------------------------------------------------------
-- APPOINTMENTS: Jadwal kunjungan
-- --------------------------------------------------------
CREATE TABLE IF NOT EXISTS appointments (
    id              BIGSERIAL PRIMARY KEY,
    patient_id      BIGINT REFERENCES patients(id) ON DELETE CASCADE,
    scheduled_date  DATE           NOT NULL,
    type            VARCHAR(50)    DEFAULT 'checkup',
    notes           TEXT,
    status          VARCHAR(30)    DEFAULT 'scheduled',
    created_by      BIGINT REFERENCES users(id),
    created_at      TIMESTAMPTZ    DEFAULT NOW()
);

COMMENT ON COLUMN appointments.type IS 'checkup | ultrasound | laboratory | emergency';
COMMENT ON COLUMN appointments.status IS 'scheduled | completed | cancelled | no_show';

-- --------------------------------------------------------
-- SESSIONS: Token management
-- --------------------------------------------------------
CREATE TABLE IF NOT EXISTS sessions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash    VARCHAR(64)  UNIQUE NOT NULL,
    expires_at    TIMESTAMPTZ NOT NULL,
    created_at    TIMESTAMPTZ DEFAULT NOW(),
    last_used_at  TIMESTAMPTZ DEFAULT NOW()
);

-- --------------------------------------------------------
-- INDEXES
-- --------------------------------------------------------
CREATE INDEX IF NOT EXISTS idx_patients_nik ON patients(nik);
CREATE INDEX IF NOT EXISTS idx_patients_status ON patients(status);
CREATE INDEX IF NOT EXISTS idx_patients_lmp ON patients(lmp_date);
CREATE INDEX IF NOT EXISTS idx_monitoring_patient ON monitoring_ancs(patient_id, visit_date DESC);
CREATE INDEX IF NOT EXISTS idx_appointments_patient ON appointments(patient_id, scheduled_date);
CREATE INDEX IF NOT EXISTS idx_sessions_token ON sessions(token_hash);
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);

-- --------------------------------------------------------
-- VIEWS
-- --------------------------------------------------------
CREATE OR REPLACE VIEW patient_summary AS
SELECT
    p.id, p.nik, p.full_name, p.phone, p.blood_type,
    p.status, p.gravida, p.para,
    p.lmp_date, p.hpl,
    CASE
        WHEN p.lmp_date IS NOT NULL THEN GREATEST(1, LEAST(3, CEIL((CURRENT_DATE - p.lmp_date)::numeric / 70)))::SMALLINT
        ELSE NULL
    END AS trimester,
    CASE WHEN p.lmp_date IS NOT NULL THEN (CURRENT_DATE - p.lmp_date)::INTEGER ELSE NULL END AS pregnancy_days,
    (SELECT COUNT(*)::INT FROM monitoring_ancs ma WHERE ma.patient_id = p.id) AS total_visits,
    (SELECT MAX(ma.visit_date) FROM monitoring_ancs ma WHERE ma.patient_id = p.id) AS last_visit_date,
    (SELECT ma.bp_systolic FROM monitoring_ancs ma WHERE ma.patient_id = p.id AND ma.bp_systolic IS NOT NULL ORDER BY ma.visit_date DESC LIMIT 1) AS latest_systolic,
    (SELECT ma.bp_diastolic FROM monitoring_ancs ma WHERE ma.patient_id = p.id AND ma.bp_diastolic IS NOT NULL ORDER BY ma.visit_date DESC LIMIT 1) AS latest_diastolic
FROM patients p
WHERE p.status = 'aktif';

-- --------------------------------------------------------
-- SEED DATA
-- --------------------------------------------------------
INSERT INTO users (username, email, password_hash, full_name, role) VALUES
('admin', 'admin@maternalcare.local', '$2b$12$8peYQ7yH8VLDynrbxEDVvuyqclA0E1XEI0TT04Ex/htT/kykAKuJq', 'Administrator', 'admin')
ON CONFLICT (email) DO NOTHING;

-- Sample dummy patients (idempotent on NIK)
INSERT INTO patients (nik, full_name, birth_date, phone, gravida, para, lmp_date, hpl, status) VALUES
('3201010101010001', 'Dewi Kartika Sari', '1995-03-15', '081234567890', 2, 1, '2024-09-01', '2025-06-08', 'aktif'),
('3201010101010002', 'Siti Nurhaliza Putri', '1998-07-22', '081234567891', 1, 0, '2024-10-10', '2025-07-17', 'aktif'),
('3201010101010003', 'Rina Wulandari', '1992-11-08', '081234567892', 3, 2, '2024-08-15', '2025-05-22', 'aktif')
ON CONFLICT (nik) DO NOTHING;

-- Sample dummy monitoring records (resolve ids by NIK, idempotent by visit_date+patient)
INSERT INTO monitoring_ancs (patient_id, visit_date, gestational_week, bp_systolic, bp_diastolic, heart_rate, temperature, respiratory_rate, spo2, djj, hb_level, uterine_height, vaccination_tt, tetanus_toxoid_done, notes, created_by)
SELECT p.id, v.visit_date::date, v.week, v.sys, v.dia, v.hr, v.temp, v.rr, v.spo2, v.djj, v.hb, v.uh, v.tt, v.ttd, v.notes,
       (SELECT id FROM users ORDER BY id LIMIT 1)
FROM (VALUES
  ('3201010101010001', '2024-10-15', 7,  120, 80, 78, 36.5, 18, 99, NULL, NULL, NULL, FALSE, FALSE, 'Kunjungan pertama ANC. Pasien dalam kondisi baik.'),
  ('3201010101010001', '2024-12-01', 14, 118, 76, 82, 36.6, 19, 98, 145,  12.1, NULL, TRUE,  TRUE,  'Trimester 1 selesai. Hasil lab normal.'),
  ('3201010101010001', '2025-01-15', 21, 122, 80, 84, 36.7, 18, 98, 148,  11.8, 18.5, TRUE,  FALSE, 'Trimester 2. BB bertambah 4 kg.'),
  ('3201010101010002', '2024-11-20', 9,  130, 85, 80, 36.8, 20, 97, NULL, 12.5, NULL, FALSE, FALSE, 'ANC pertama. TD sedikit tinggi, pantau.'),
  ('3201010101010002', '2024-12-25', 16, 126, 82, 81, 36.5, 18, 99, 150,  12.0, 16.0, TRUE,  TRUE,  'Perkembangan lancar.'),
  ('3201010101010003', '2024-09-25', 6,  140, 92, 88, 37.0, 22, 96, NULL, 10.5, NULL, FALSE, FALSE, 'TD tinggi — risiko hipertensi kehamilan.')
) AS v(nik, visit_date, week, sys, dia, hr, temp, rr, spo2, djj, hb, uh, tt, ttd, notes)
JOIN patients p ON p.nik = v.nik
WHERE NOT EXISTS (
  SELECT 1 FROM monitoring_ancs m WHERE m.patient_id = p.id AND m.visit_date = v.visit_date::date
);
