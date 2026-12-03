package prompt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/All-Fitness-UNAL/llm-service/internal/domain"
)

func TestTemplateManager_Render(t *testing.T) {
	tm, err := NewTemplateManager("../../prompts")
	if err != nil {
		t.Fatalf("failed to init template manager: %v", err)
	}

	task := &domain.TaskPayload{
		RequestID:   "req-1",
		RequestType: domain.RequestTypeWorkout,
		CreatedAt:   time.Now(),
		UserProfile: domain.UserProfile{
			Age:                  30,
			Height:               180,
			Weight:               78,
			ExperienceLevel:      "intermediate",
			Goal:                 "Muscle Gain",
			TimeAvailability:     45,
			ObjectiveDescription: "Chest and Triceps focus",
		},
		AvailableEquipment: []string{"Dumbbells", "Incline Bench"},
	}

	sys, user, err := tm.Render("workout_v1.tmpl", task)
	if err != nil {
		t.Fatalf("failed to render workout template: %v", err)
	}

	if !strings.Contains(sys, "All Fitness AI Strength & Conditioning Coach") {
		t.Errorf("expected coach persona in system prompt, got: %s", sys)
	}
	if !strings.Contains(user, "Chest and Triceps focus") {
		t.Errorf("expected user objective in user prompt, got: %s", user)
	}
	if !strings.Contains(user, "Dumbbells") {
		t.Errorf("expected equipment in user prompt, got: %s", user)
	}
}

func TestTemplateManager_EmbeddedFallbackLoadsAllTemplates(t *testing.T) {
	tm, err := NewTemplateManager("/nonexistent-prompts-dir")
	if err != nil {
		t.Fatalf("embedded templates should load without a prompts dir: %v", err)
	}

	names := []string{
		"workout_v1.tmpl", "recipe_v1.tmpl", "exercise_v1.tmpl",
		"weekly_routine_v1.tmpl", "diet_day_v1.tmpl", "exercise_alternative_v1.tmpl", "recipe_alternative_v1.tmpl",
	}
	for _, name := range names {
		if _, ok := tm.templates[name]; !ok {
			t.Errorf("template %s not registered", name)
		}
	}
}

func TestTemplates_DiskAndEmbeddedAreIdentical(t *testing.T) {
	entries, err := embeddedTemplates.ReadDir("templates_embedded")
	if err != nil {
		t.Fatalf("read embedded: %v", err)
	}
	for _, e := range entries {
		embedded, _ := embeddedTemplates.ReadFile("templates_embedded/" + e.Name())
		disk, err := os.ReadFile(filepath.Join("../../prompts", e.Name()))
		if err != nil {
			t.Errorf("template %s missing from prompts/: %v", e.Name(), err)
			continue
		}
		if string(disk) != string(embedded) {
			t.Errorf("prompts/%s and templates_embedded/%s differ", e.Name(), e.Name())
		}
	}
}

func TestTemplateManager_RenderData(t *testing.T) {
	tm, err := NewTemplateManager("../../prompts")
	if err != nil {
		t.Fatalf("failed to init template manager: %v", err)
	}

	data := struct {
		*domain.TaskPayload
		Params      domain.DietDayParams
		Constraints string
	}{
		TaskPayload: &domain.TaskPayload{
			RequestType: domain.RequestTypeDietDay,
			UserProfile: domain.UserProfile{DietType: "VEGETARIAN", Allergies: []string{"PEANUT"}},
		},
		Params: domain.DietDayParams{
			DayOfWeek:       "FRIDAY",
			NutritionTarget: domain.Nutrition{Kcal: 1800, ProteinG: 90},
			MealSlots:       []domain.MealSlot{{Type: "LUNCH", TargetKcal: 700}},
		},
		Constraints: "REQUEST_TYPE: GENERATE_DIET_DAY",
	}

	sys, user, err := tm.RenderData("diet_day_v1.tmpl", data)
	if err != nil {
		t.Fatalf("render failed: %v", err)
	}
	if !strings.Contains(sys, "Colombian Spanish (es-CO)") {
		t.Errorf("system prompt must require es-CO, got: %s", sys)
	}
	for _, want := range []string{"REQUEST_TYPE: GENERATE_DIET_DAY", "VEGETARIAN", "PEANUT", "Day: FRIDAY", "1. LUNCH - target 700 kcal", "Protein: 90.0 g"} {
		if !strings.Contains(user, want) {
			t.Errorf("expected %q in user prompt:\n%s", want, user)
		}
	}
}
