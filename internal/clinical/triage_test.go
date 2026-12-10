package clinical

import (
	"testing"
)

func TestMeanArterialPressure(t *testing.T) {
	// MAP = DBP + (SBP − DBP)/3 = 80 + (120−80)/3 = 93.33
	got := MeanArterialPressure(120, 80)
	if diff := got - 93.333; diff > 0.01 || diff < -0.01 {
		t.Fatalf("MeanArterialPressure(120,80) = %.3f, want 93.333", got)
	}
	if MeanArterialPressure(0, 0) != 0 {
		t.Fatal("unmeasured BP should yield MAP 0")
	}
}

func TestEvaluateNormalPregnancyIsHijau(t *testing.T) {
	r := Evaluate(Vitals{
		Systolic: 120, Diastolic: 80, HeartRate: 84,
		Temperature: 36.6, RespiratoryRate: 18, SpO2: 98, DJJ: 142,
		Hb: 12.1, HasHb: true, GestationalWeek: 28,
	})
	if r.Status != "Hijau" {
		t.Fatalf("status = %s (%v), want Hijau", r.Status, r.Reasons)
	}
}

func TestEvaluateSevereHypertensionIsMerah(t *testing.T) {
	for _, v := range []Vitals{
		{Systolic: 160, Diastolic: 100},
		{Systolic: 150, Diastolic: 110},
	} {
		r := Evaluate(v)
		if r.Status != "Merah" {
			t.Fatalf("BP %d/%d status = %s, want Merah", v.Systolic, v.Diastolic, r.Status)
		}
	}
}

func TestEvaluateHypertensionPlusRedFlagIsMerah(t *testing.T) {
	r := Evaluate(Vitals{
		Systolic: 145, Diastolic: 95,
		Symptoms: []string{"Pusing hebat"},
	})
	if r.Status != "Merah" {
		t.Fatalf("hypertension + red flag status = %s, want Merah", r.Status)
	}
	// Same BP without the red flag stays Kuning.
	r = Evaluate(Vitals{Systolic: 145, Diastolic: 95})
	if r.Status != "Kuning" {
		t.Fatalf("isolated hypertension status = %s, want Kuning", r.Status)
	}
}

func TestEvaluateFetalDistressIsMerah(t *testing.T) {
	for _, djj := range []int{104, 168} {
		if r := Evaluate(Vitals{DJJ: djj}); r.Status != "Merah" {
			t.Fatalf("DJJ %d status = %s, want Merah", djj, r.Status)
		}
	}
	if r := Evaluate(Vitals{DJJ: 145}); r.Status != "Hijau" {
		t.Fatalf("DJJ 145 status = %s, want Hijau", r.Status)
	}
}

func TestEvaluateAnaemia(t *testing.T) {
	if r := Evaluate(Vitals{Hb: 6.2, HasHb: true}); r.Status != "Merah" {
		t.Fatalf("Hb 6.2 status = %s, want Merah", r.Status)
	}
	if r := Evaluate(Vitals{Hb: 10.2, HasHb: true}); r.Status != "Kuning" {
		t.Fatalf("Hb 10.2 status = %s, want Kuning", r.Status)
	}
	if r := Evaluate(Vitals{Hb: 12.5, HasHb: true}); r.Status != "Hijau" {
		t.Fatalf("Hb 12.5 status = %s, want Hijau", r.Status)
	}
}

func TestEvaluateFeverAndHypoxaemia(t *testing.T) {
	if r := Evaluate(Vitals{Temperature: 38.6}); r.Status != "Merah" {
		t.Fatalf("fever 38.6 status = %s, want Merah", r.Status)
	}
	if r := Evaluate(Vitals{Temperature: 37.8}); r.Status != "Kuning" {
		t.Fatalf("fever 37.8 status = %s, want Kuning", r.Status)
	}
	if r := Evaluate(Vitals{SpO2: 93}); r.Status != "Merah" {
		t.Fatalf("SpO2 93 status = %s, want Merah", r.Status)
	}
	if r := Evaluate(Vitals{SpO2: 95}); r.Status != "Kuning" {
		t.Fatalf("SpO2 95 status = %s, want Kuning", r.Status)
	}
}

func TestEvaluateRespiratoryRate(t *testing.T) {
	if r := Evaluate(Vitals{RespiratoryRate: 26}); r.Status != "Kuning" {
		t.Fatalf("RR 26 status = %s, want Kuning", r.Status)
	}
	if r := Evaluate(Vitals{RespiratoryRate: 10}); r.Status != "Kuning" {
		t.Fatalf("RR 10 status = %s, want Kuning", r.Status)
	}
	if r := Evaluate(Vitals{RespiratoryRate: 18}); r.Status != "Hijau" {
		t.Fatalf("RR 18 status = %s, want Hijau", r.Status)
	}
}

func TestEvaluateReducedFetalMovementIsMerah(t *testing.T) {
	r := Evaluate(Vitals{Symptoms: []string{"Gerakan janin berkurang"}})
	if r.Status != "Merah" {
		t.Fatalf("reduced fetal movement status = %s, want Merah", r.Status)
	}
}

func TestIsRedFlag(t *testing.T) {
	for _, s := range []string{"pusing hebat", "PANDANGAN KABUR", " Nyeri ulu hati "} {
		if !IsRedFlag(s) {
			t.Fatalf("IsRedFlag(%q) = false, want true", s)
		}
	}
	if IsRedFlag("Mual") {
		t.Fatal("IsRedFlag(\"Mual\") = true, want false")
	}
}

func TestSplitSymptoms(t *testing.T) {
	got := SplitSymptoms(" Pusing hebat , ,Pandangan kabur ")
	if len(got) != 2 || got[0] != "Pusing hebat" || got[1] != "Pandangan kabur" {
		t.Fatalf("SplitSymptoms = %#v", got)
	}
}
