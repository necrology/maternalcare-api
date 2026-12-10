// Package clinical implements the obstetric triage rules used across the
// Android patient app and the web monitoring console.
//
// The engine combines standard pregnancy physiology with the red-flag
// symptoms from POGI/WHO antenatal care guidance:
//
//   - Mean Arterial Pressure (MAP) = DBP + (SBP − DBP) / 3
//   - Hypertension in pregnancy: SBP ≥ 140 or DBP ≥ 90
//   - Severe hypertension:       SBP ≥ 160 or DBP ≥ 110
//   - Pre-eclampsia with severe features: hypertension + a red-flag symptom
//     (severe headache, visual disturbance, epigastric pain, reduced fetal
//     movements)
//   - Fetal distress: DJJ outside 110–160 bpm
//   - Anaemia in pregnancy: Hb < 11 g/dL (severe: Hb < 7 g/dL)
//   - Fever: ≥ 37.6 °C (high fever ≥ 38.5 °C)
//   - Hypoxaemia: SpO2 < 96 % (severe: < 94 %)
//   - Tachypnoea: RR > 24 x/min (bradypnoea < 12 x/min)
package clinical

import (
	"fmt"
	"strings"
)

// Vitals is the measurement set required by the triage engine.
// A zero value means "not measured" and is ignored by the rules.
type Vitals struct {
	Systolic        int
	Diastolic       int
	HeartRate       int
	Temperature     float64
	RespiratoryRate int
	SpO2            int
	DJJ             int
	Hb              float64
	HasHb           bool
	GestationalWeek int
	Symptoms        []string
}

// Result is the triage outcome.
type Result struct {
	Status  string   // "Merah" | "Kuning" | "Hijau"
	Reasons []string // clinical reasoning, in Indonesian
	MAP     float64  // mean arterial pressure, 0 when BP was not measured
}

// RedFlags are the symptoms that mark severe pre-eclampsia when they appear
// together with hypertension.
var RedFlags = []string{
	"Pusing hebat",
	"Pandangan kabur",
	"Nyeri ulu hati",
	"Gerakan janin berkurang",
}

// IsRedFlag reports whether s is a pre-eclampsia red flag (case-insensitive).
func IsRedFlag(s string) bool {
	s = strings.TrimSpace(s)
	for _, f := range RedFlags {
		if strings.EqualFold(s, f) {
			return true
		}
	}
	return false
}

// MeanArterialPressure returns DBP + (SBP − DBP) / 3.
func MeanArterialPressure(sys, dia int) float64 {
	if sys <= 0 || dia <= 0 {
		return 0
	}
	return float64(dia) + float64(sys-dia)/3.0
}

// SplitSymptoms normalises a comma-separated symptom string.
func SplitSymptoms(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Evaluate applies the obstetric triage rules.
//
//	MERAH  – hypertensive crisis, severe pre-eclampsia, fetal distress,
//	         high fever, hypoxaemia, severe anaemia.
//	KUNING – hypertension, hypotension, subfebrile temperature,
//	         tachycardia/bradycardia, mild hypoxaemia, abnormal respiratory
//	         rate, anaemia, or any recorded symptom.
//	HIJAU  – every parameter inside the normal pregnancy range.
func Evaluate(v Vitals) Result {
	var merah, kuning []string
	mapv := MeanArterialPressure(v.Systolic, v.Diastolic)

	hasRedFlag := false
	for _, s := range v.Symptoms {
		if IsRedFlag(s) {
			hasRedFlag = true
			break
		}
	}

	add := func(dst *[]string, format string, args ...any) {
		*dst = append(*dst, fmt.Sprintf(format, args...))
	}

	// ---------- MERAH ----------
	if v.Systolic >= 160 {
		add(&merah, "TD sistolik %d mmHg ≥ 160 (hipertensi berat)", v.Systolic)
	}
	if v.Diastolic >= 110 {
		add(&merah, "TD diastolik %d mmHg ≥ 110 (hipertensi berat)", v.Diastolic)
	}
	if (v.Systolic >= 140 || v.Diastolic >= 90) && hasRedFlag {
		add(&merah, "TD %d/%d mmHg disertai keluhan red-flag preeklampsia", v.Systolic, v.Diastolic)
	}
	if v.Temperature >= 38.5 {
		add(&merah, "Suhu %.1f°C ≥ 38.5 (demam tinggi)", v.Temperature)
	}
	if v.SpO2 > 0 && v.SpO2 < 94 {
		add(&merah, "SpO2 %d%% < 94 (hipoksemia)", v.SpO2)
	}
	if v.DJJ > 0 && v.DJJ < 110 {
		add(&merah, "DJJ %d bpm < 110 (bradikardia janin / gawat janin)", v.DJJ)
	}
	if v.DJJ > 160 {
		add(&merah, "DJJ %d bpm > 160 (takikardia janin)", v.DJJ)
	}
	if v.HasHb && v.Hb > 0 && v.Hb < 7 {
		add(&merah, "Hb %.1f g/dL < 7 (anemia berat)", v.Hb)
	}
	for _, s := range v.Symptoms {
		if strings.EqualFold(strings.TrimSpace(s), "Gerakan janin berkurang") {
			add(&merah, "Keluhan gerakan janin berkurang (curiga gawat janin)")
		}
	}

	// ---------- KUNING ----------
	if v.Systolic >= 140 && v.Systolic < 160 {
		add(&kuning, "TD sistolik %d mmHg (140–159, hipertensi)", v.Systolic)
	}
	if v.Diastolic >= 90 && v.Diastolic < 110 {
		add(&kuning, "TD diastolik %d mmHg (90–109, hipertensi)", v.Diastolic)
	}
	if v.Systolic > 0 && v.Systolic < 90 {
		add(&kuning, "TD sistolik %d mmHg < 90 (hipotensi)", v.Systolic)
	}
	if v.Diastolic > 0 && v.Diastolic < 60 {
		add(&kuning, "TD diastolik %d mmHg < 60 (hipotensi)", v.Diastolic)
	}
	if v.Temperature >= 37.6 && v.Temperature < 38.5 {
		add(&kuning, "Suhu %.1f°C ≥ 37.6 (subfebris)", v.Temperature)
	}
	if v.HeartRate > 100 {
		add(&kuning, "Nadi %d bpm > 100 (takikardia)", v.HeartRate)
	}
	if v.HeartRate > 0 && v.HeartRate < 60 {
		add(&kuning, "Nadi %d bpm < 60 (bradikardia)", v.HeartRate)
	}
	if v.SpO2 >= 94 && v.SpO2 < 96 {
		add(&kuning, "SpO2 %d%% (94–95, saturasi rendah)", v.SpO2)
	}
	if v.RespiratoryRate > 24 {
		add(&kuning, "Laju napas %d x/mnt > 24 (takipnea)", v.RespiratoryRate)
	}
	if v.RespiratoryRate > 0 && v.RespiratoryRate < 12 {
		add(&kuning, "Laju napas %d x/mnt < 12 (bradipnea)", v.RespiratoryRate)
	}
	if mapv >= 105 {
		add(&kuning, "MAP %.0f mmHg ≥ 105 (beban arteri meningkat)", mapv)
	}
	if mapv > 0 && mapv < 65 {
		add(&kuning, "MAP %.0f mmHg < 65 (perfusi rendah)", mapv)
	}
	if v.HasHb && v.Hb >= 7 && v.Hb < 11 {
		add(&kuning, "Hb %.1f g/dL < 11 (anemia kehamilan)", v.Hb)
	}
	for _, s := range v.Symptoms {
		if strings.EqualFold(strings.TrimSpace(s), "Gerakan janin berkurang") {
			continue // already escalated to MERAH above
		}
		add(&kuning, "Keluhan: %s", s)
	}

	if len(merah) > 0 {
		return Result{Status: "Merah", Reasons: merah, MAP: mapv}
	}
	if len(kuning) > 0 {
		return Result{Status: "Kuning", Reasons: kuning, MAP: mapv}
	}
	return Result{
		Status:  "Hijau",
		Reasons: []string{"Seluruh tanda vital dalam batas normal kehamilan"},
		MAP:     mapv,
	}
}
