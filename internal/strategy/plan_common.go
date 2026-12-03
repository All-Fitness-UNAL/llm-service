package strategy

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/All-Fitness-UNAL/llm-service/internal/domain"
	"github.com/All-Fitness-UNAL/llm-service/internal/openrouter"
	"github.com/All-Fitness-UNAL/llm-service/internal/prompt"
)

// Shared building blocks for the plan request types (weekly routine, diet day and alternatives).

// planView is the template data for plan request types: the task itself (so templates keep
// using .UserProfile / .AvailableEquipment), its typed parameters and a machine-readable
// constraints block that is also restated in repair prompts.
type planView struct {
	*domain.TaskPayload
	Params      interface{}
	Constraints string
}

// renderPlanMessages renders a plan template into system and user chat messages.
func renderPlanMessages(tm *prompt.TemplateManager, templateName string, view planView) ([]openrouter.ChatMessage, error) {
	sysPrompt, userPrompt, err := tm.RenderData(templateName, view)
	if err != nil {
		return nil, fmt.Errorf("failed to render %s: %w", templateName, err)
	}

	return []openrouter.ChatMessage{
		{Role: "system", Content: sysPrompt},
		{Role: "user", Content: userPrompt},
	}, nil
}

// constraintLine is one "KEY: value" line of a constraints block.
type constraintLine struct {
	key   string
	value string
}

// formatConstraints renders "KEY: value" lines, flattening values to a single line so that
// user-provided text can never forge an extra constraint line.
func formatConstraints(rt domain.RequestType, lines ...constraintLine) string {
	var b strings.Builder
	b.WriteString("REQUEST_TYPE: ")
	b.WriteString(string(rt))
	b.WriteString("\nOUTPUT_LANGUAGE: es-CO")
	for _, l := range lines {
		b.WriteString("\n")
		b.WriteString(l.key)
		b.WriteString(": ")
		b.WriteString(singleLine(l.value))
	}
	return b.String()
}

// schemaWithConstraints appends the constraints block to a schema for repair prompts.
func schemaWithConstraints(schema, constraints string) string {
	return schema + "\n\nREQUEST CONSTRAINTS (must also hold):\n" + constraints
}

func singleLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func joinInts(values []int) string {
	parts := make([]string, 0, len(values))
	for _, v := range values {
		parts = append(parts, strconv.Itoa(v))
	}
	return strings.Join(parts, ", ")
}

// decodeParams decodes task parameters, tolerating a nil task.
func decodeParams(task *domain.TaskPayload, dst interface{}) error {
	if task == nil {
		return nil
	}
	return task.DecodeParameters(dst)
}

// --- Wire types: pointers detect missing required fields before conversion to domain types ---

type wireExercise struct {
	Name              *string  `json:"name"`
	MuscleGroup       *string  `json:"muscle_group"`
	Sets              *int     `json:"sets"`
	Reps              *int     `json:"reps"`
	DurationSeconds   *int     `json:"duration_seconds"`
	RestSeconds       *int     `json:"rest_seconds"`
	SuggestedWeightKg *float64 `json:"suggested_weight_kg"`
	Instructions      *string  `json:"instructions"`
}

type wireIngredient struct {
	Name   *string  `json:"name"`
	Amount *float64 `json:"amount"`
	Unit   *string  `json:"unit"`
}

type wireNutrition struct {
	Kcal     *int     `json:"kcal"`
	ProteinG *float64 `json:"protein_g"`
	CarbsG   *float64 `json:"carbs_g"`
	FatG     *float64 `json:"fat_g"`
}

type wireRecipe struct {
	Name        *string          `json:"name"`
	Ingredients []wireIngredient `json:"ingredients"`
	Steps       []string         `json:"steps"`
	PrepMinutes *int             `json:"prep_minutes"`
	PerServing  *wireNutrition   `json:"per_serving"`
}

func requireString(path string, v *string) (string, error) {
	if v == nil || strings.TrimSpace(*v) == "" {
		return "", fmt.Errorf("'%s' must be a non-empty string", path)
	}
	return strings.TrimSpace(*v), nil
}

func requireIntRange(path string, v *int, minV, maxV int) (int, error) {
	if v == nil {
		return 0, fmt.Errorf("'%s' is required (integer %d-%d)", path, minV, maxV)
	}
	if *v < minV || *v > maxV {
		return 0, fmt.Errorf("'%s' must be an integer between %d and %d, got %d", path, minV, maxV, *v)
	}
	return *v, nil
}

func requireNonNegative(path string, v *float64) (float64, error) {
	if v == nil {
		return 0, fmt.Errorf("'%s' is required (number >= 0)", path)
	}
	if *v < 0 {
		return 0, fmt.Errorf("'%s' must be >= 0, got %v", path, *v)
	}
	return *v, nil
}

// toDomain validates an exercise object against the contract rules.
func (w *wireExercise) toDomain(path string) (domain.Exercise, error) {
	var ex domain.Exercise
	var err error

	if w == nil {
		return ex, fmt.Errorf("'%s' must be an exercise object", path)
	}
	if ex.Name, err = requireString(path+".name", w.Name); err != nil {
		return ex, err
	}
	if ex.MuscleGroup, err = requireString(path+".muscle_group", w.MuscleGroup); err != nil {
		return ex, err
	}
	if ex.Instructions, err = requireString(path+".instructions", w.Instructions); err != nil {
		return ex, err
	}
	if ex.Sets, err = requireIntRange(path+".sets", w.Sets, 1, 10); err != nil {
		return ex, err
	}
	if ex.RestSeconds, err = requireIntRange(path+".rest_seconds", w.RestSeconds, 0, 600); err != nil {
		return ex, err
	}

	switch {
	case w.Reps != nil && w.DurationSeconds != nil:
		return ex, fmt.Errorf("'%s': exactly one of 'reps' or 'duration_seconds' must be non-null, got both", path)
	case w.Reps == nil && w.DurationSeconds == nil:
		return ex, fmt.Errorf("'%s': exactly one of 'reps' or 'duration_seconds' must be non-null, got neither", path)
	case w.Reps != nil:
		reps, err := requireIntRange(path+".reps", w.Reps, 1, 100)
		if err != nil {
			return ex, err
		}
		ex.Reps = &reps
	default:
		dur, err := requireIntRange(path+".duration_seconds", w.DurationSeconds, 5, 600)
		if err != nil {
			return ex, err
		}
		ex.DurationSeconds = &dur
	}

	if w.SuggestedWeightKg != nil {
		kg := *w.SuggestedWeightKg
		if kg <= 0 || kg > 300 {
			return ex, fmt.Errorf("'%s.suggested_weight_kg' must be null or a number > 0 and <= 300, got %v", path, kg)
		}
		ex.SuggestedWeightKg = &kg
	}

	return ex, nil
}

// toDomain validates a recipe object against the contract rules.
func (w *wireRecipe) toDomain(path string) (domain.Recipe, error) {
	var r domain.Recipe
	var err error

	if w == nil {
		return r, fmt.Errorf("'%s' must be a recipe object", path)
	}
	if r.Name, err = requireString(path+".name", w.Name); err != nil {
		return r, err
	}

	if len(w.Ingredients) == 0 {
		return r, fmt.Errorf("'%s.ingredients' must contain at least one ingredient", path)
	}
	r.Ingredients = make([]domain.Ingredient, 0, len(w.Ingredients))
	for i, ing := range w.Ingredients {
		ip := fmt.Sprintf("%s.ingredients[%d]", path, i)
		name, err := requireString(ip+".name", ing.Name)
		if err != nil {
			return r, err
		}
		if ing.Amount == nil || *ing.Amount <= 0 {
			return r, fmt.Errorf("'%s.amount' must be a number > 0", ip)
		}
		if ing.Unit == nil || !domain.IsOneOf(*ing.Unit, domain.IngredientUnits) {
			return r, fmt.Errorf("'%s.unit' must be one of %v", ip, domain.IngredientUnits)
		}
		r.Ingredients = append(r.Ingredients, domain.Ingredient{Name: name, Amount: *ing.Amount, Unit: *ing.Unit})
	}

	if len(w.Steps) == 0 {
		return r, fmt.Errorf("'%s.steps' must contain at least one step", path)
	}
	r.Steps = make([]string, 0, len(w.Steps))
	for i, step := range w.Steps {
		if strings.TrimSpace(step) == "" {
			return r, fmt.Errorf("'%s.steps[%d]' must be a non-empty string", path, i)
		}
		r.Steps = append(r.Steps, strings.TrimSpace(step))
	}

	if r.PrepMinutes, err = requireIntRange(path+".prep_minutes", w.PrepMinutes, 1, 240); err != nil {
		return r, err
	}

	if w.PerServing == nil {
		return r, fmt.Errorf("'%s.per_serving' is required", path)
	}
	np := path + ".per_serving"
	if w.PerServing.Kcal == nil || *w.PerServing.Kcal <= 0 {
		return r, fmt.Errorf("'%s.kcal' must be an integer > 0", np)
	}
	r.PerServing.Kcal = *w.PerServing.Kcal
	if r.PerServing.ProteinG, err = requireNonNegative(np+".protein_g", w.PerServing.ProteinG); err != nil {
		return r, err
	}
	if r.PerServing.CarbsG, err = requireNonNegative(np+".carbs_g", w.PerServing.CarbsG); err != nil {
		return r, err
	}
	if r.PerServing.FatG, err = requireNonNegative(np+".fat_g", w.PerServing.FatG); err != nil {
		return r, err
	}

	return r, nil
}

// sameName compares two names case-insensitively, ignoring surrounding and repeated whitespace.
func sameName(a, b string) bool {
	return strings.EqualFold(singleLine(a), singleLine(b))
}

// --- Schema fragments for repair prompts ---

const exerciseSchemaFragment = `{
  "name": "string (required, non-empty, Spanish es-CO)",
  "muscle_group": "string (required, non-empty, Spanish, e.g. 'Pecho')",
  "sets": "integer 1-10 (required)",
  "reps": "integer 1-100 or null (exactly one of reps / duration_seconds is non-null)",
  "duration_seconds": "integer 5-600 or null",
  "rest_seconds": "integer 0-600 (required)",
  "suggested_weight_kg": "number > 0 and <= 300, or null (bodyweight)",
  "instructions": "string (required, non-empty, Spanish)"
}`

const recipeSchemaFragment = `{
  "name": "string (required, non-empty, Spanish es-CO)",
  "ingredients": [
    {"name": "string (required, Spanish)", "amount": "number > 0", "unit": "\"G\" | \"ML\""}
  ],
  "steps": ["string (at least one non-empty step, Spanish)"],
  "prep_minutes": "integer 1-240",
  "per_serving": {"kcal": "integer > 0", "protein_g": "number >= 0", "carbs_g": "number >= 0", "fat_g": "number >= 0"}
}`

func indentFragment(fragment, indent string) string {
	return strings.ReplaceAll(fragment, "\n", "\n"+indent)
}
