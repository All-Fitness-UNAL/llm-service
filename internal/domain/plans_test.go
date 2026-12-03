package domain

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestTaskPayload_UnmarshalWidenedProfile(t *testing.T) {
	raw := `{
		"request_id": "6f1c0000-0000-4000-8000-000000000000",
		"request_type": "GENERATE_WEEKLY_ROUTINE",
		"created_at": "2026-11-02T14:00:00Z",
		"user_profile": {
			"user_id": "u_ab12cd34ef56", "age": 28, "height": 165.0, "weight": 62.5,
			"experience_level": "BEGINNER", "goal": "GAIN_MUSCLE", "time_availability": 45,
			"diet_description": "", "objective_description": "",
			"sex": "FEMALE", "days_per_week": 3, "location": "GYM",
			"injuries": "Molestia leve en rodilla derecha", "diet_type": "OMNIVORE",
			"allergies": ["LACTOSE", "OTHER"], "other_allergy": "Kiwi",
			"disliked_foods": "Hígado, berenjena", "meals_per_day": 4
		},
		"available_equipment": ["DUMBBELLS", "BARBELL", "BENCH", "GYM_MACHINES"],
		"parameters": { "language": "es-CO", "comment": "Prefiero más ejercicios de pierna" }
	}`

	var task TaskPayload
	if err := json.Unmarshal([]byte(raw), &task); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	p := task.UserProfile
	if p.DaysPerWeek != 3 || p.Sex != "FEMALE" || p.Location != "GYM" || p.MealsPerDay != 4 ||
		len(p.Allergies) != 2 || p.OtherAllergy != "Kiwi" || p.DislikedFoods != "Hígado, berenjena" ||
		p.DietType != "OMNIVORE" || p.Injuries == "" {
		t.Errorf("widened profile not parsed: %+v", p)
	}
	if err := task.Validate(); err != nil {
		t.Errorf("expected valid task, got: %v", err)
	}
}

func planTask(rt RequestType, params string) TaskPayload {
	task := TaskPayload{RequestID: "req-1", RequestType: rt}
	if params != "" {
		_ = json.Unmarshal([]byte(params), &task.Parameters)
	}
	return task
}

func TestTaskPayload_ValidatePlanTypes(t *testing.T) {
	valid := map[string]TaskPayload{
		"weekly":       planTask(RequestTypeWeeklyRoutine, `{"language": "es-CO"}`),
		"weekly nil":   planTask(RequestTypeWeeklyRoutine, ""),
		"diet day":     planTask(RequestTypeDietDay, `{"day_of_week": "MONDAY", "nutrition_target": {"kcal": 2150.0, "protein_g": 140}, "meal_slots": [{"type": "BREAKFAST", "target_kcal": 540}], "avoid_recipe_names": []}`),
		"exercise alt": planTask(RequestTypeExerciseAlternative, `{"reason": "TOO_EASY", "day_title": null, "current_exercise": {"name": "Plancha", "sets": 3, "reps": null, "duration_seconds": 30, "rest_seconds": 45, "suggested_weight_kg": null}, "other_exercises_today": []}`),
		"recipe alt":   planTask(RequestTypeRecipeAlternative, `{"reason": "NO_INGREDIENTS", "meal_type": "SNACK", "meal_target_kcal": 250, "current_recipe": {"name": "Yogur con mango"}, "other_meals_today": []}`),
	}
	for name, task := range valid {
		if err := task.Validate(); err != nil {
			t.Errorf("%s: expected valid, got: %v", name, err)
		}
	}

	weeklyTooMany := planTask(RequestTypeWeeklyRoutine, "")
	weeklyTooMany.UserProfile.DaysPerWeek = 8

	invalid := map[string]TaskPayload{
		"weekly days_per_week 8": weeklyTooMany,
		"diet bad day":           planTask(RequestTypeDietDay, `{"day_of_week": "LUNES", "meal_slots": [{"type": "LUNCH"}]}`),
		"diet no slots":          planTask(RequestTypeDietDay, `{"day_of_week": "MONDAY", "meal_slots": []}`),
		"diet bad slot type":     planTask(RequestTypeDietDay, `{"day_of_week": "MONDAY", "meal_slots": [{"type": "BRUNCH"}]}`),
		"diet slots wrong type":  planTask(RequestTypeDietDay, `{"day_of_week": "MONDAY", "meal_slots": "BREAKFAST"}`),
		"exercise bad reason":    planTask(RequestTypeExerciseAlternative, `{"reason": "BORED", "current_exercise": {"name": "Plancha"}}`),
		"exercise no current":    planTask(RequestTypeExerciseAlternative, `{"reason": "PAIN"}`),
		"recipe bad reason":      planTask(RequestTypeRecipeAlternative, `{"reason": "PAIN", "meal_type": "LUNCH", "current_recipe": {"name": "Ajiaco"}}`),
		"recipe bad meal type":   planTask(RequestTypeRecipeAlternative, `{"reason": "DISLIKE", "meal_type": "BRUNCH", "current_recipe": {"name": "Ajiaco"}}`),
		"recipe no current":      planTask(RequestTypeRecipeAlternative, `{"reason": "DISLIKE", "meal_type": "LUNCH"}`),
	}
	for name, task := range invalid {
		err := task.Validate()
		if err == nil {
			t.Errorf("%s: expected validation error", name)
		} else if errors.Is(err, ErrUnsupportedRequestType) {
			t.Errorf("%s: parameter errors must not be reported as unsupported type: %v", name, err)
		}
	}
}

func TestPlanOutputs_NullSerialization(t *testing.T) {
	reps := 10
	ex := Exercise{Name: "Sentadilla", MuscleGroup: "Piernas", Sets: 3, Reps: &reps, RestSeconds: 60, Instructions: "Baja controlado."}
	out, _ := json.Marshal(ExerciseAlternative{Exercise: ex})
	want := `{"exercise":{"name":"Sentadilla","muscle_group":"Piernas","sets":3,"reps":10,"duration_seconds":null,"rest_seconds":60,"suggested_weight_kg":null,"instructions":"Baja controlado."}}`
	if string(out) != want {
		t.Errorf("unexpected serialization:\n got %s\nwant %s", out, want)
	}
}
