package strategy

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/All-Fitness-UNAL/llm-service/internal/domain"
	"github.com/All-Fitness-UNAL/llm-service/internal/openrouter"
	"github.com/All-Fitness-UNAL/llm-service/internal/prompt"
)

// DietDayStrategy handles GENERATE_DIET_DAY requests.
type DietDayStrategy struct {
	tm *prompt.TemplateManager
}

// NewDietDayStrategy creates a new DietDayStrategy.
func NewDietDayStrategy(tm *prompt.TemplateManager) *DietDayStrategy {
	return &DietDayStrategy{tm: tm}
}

func (s *DietDayStrategy) RequestType() domain.RequestType {
	return domain.RequestTypeDietDay
}

func (s *DietDayStrategy) BuildMessages(task *domain.TaskPayload) ([]openrouter.ChatMessage, error) {
	var params domain.DietDayParams
	if err := task.DecodeParameters(&params); err != nil {
		return nil, err
	}

	return renderPlanMessages(s.tm, "diet_day_v1.tmpl", planView{
		TaskPayload: task,
		Params:      params,
		Constraints: s.constraints(params),
	})
}

func (s *DietDayStrategy) constraints(params domain.DietDayParams) string {
	targets := make([]int, 0, len(params.MealSlots))
	for _, slot := range params.MealSlots {
		targets = append(targets, slot.TargetKcal)
	}
	return formatConstraints(domain.RequestTypeDietDay,
		constraintLine{"DAY_OF_WEEK", params.DayOfWeek},
		constraintLine{"MEAL_COUNT", fmt.Sprintf("%d", len(params.MealSlots))},
		constraintLine{"MEAL_SLOT_TYPES", strings.Join(params.MealSlotTypes(), ", ")},
		constraintLine{"MEAL_SLOT_TARGET_KCAL", joinInts(targets)},
	)
}

func (s *DietDayStrategy) ValidateAndParse(raw []byte) (interface{}, error) {
	return s.ValidateAndParseForTask(nil, raw)
}

func (s *DietDayStrategy) ValidateAndParseForTask(task *domain.TaskPayload, raw []byte) (interface{}, error) {
	var params domain.DietDayParams
	if err := decodeParams(task, &params); err != nil {
		return nil, err
	}

	cleaned := CleanJSONResponse(string(raw))

	var wire struct {
		DayOfWeek string `json:"day_of_week"`
		Meals     []struct {
			Type   string      `json:"type"`
			Recipe *wireRecipe `json:"recipe"`
		} `json:"meals"`
	}
	if err := json.Unmarshal(cleaned, &wire); err != nil {
		return nil, fmt.Errorf("json unmarshal failed: %w", err)
	}

	if !domain.IsOneOf(wire.DayOfWeek, domain.DaysOfWeek) {
		return nil, fmt.Errorf("'day_of_week' must be one of %v, got %q", domain.DaysOfWeek, wire.DayOfWeek)
	}
	if task != nil && wire.DayOfWeek != params.DayOfWeek {
		return nil, fmt.Errorf("'day_of_week' must equal the requested day %s, got %s", params.DayOfWeek, wire.DayOfWeek)
	}

	if len(wire.Meals) == 0 {
		return nil, fmt.Errorf("'meals' must contain at least one meal")
	}
	if task != nil && len(wire.Meals) != len(params.MealSlots) {
		return nil, fmt.Errorf("'meals' must contain exactly %d meals (one per meal slot), got %d", len(params.MealSlots), len(wire.Meals))
	}

	resp := domain.DietDay{DayOfWeek: wire.DayOfWeek, Meals: make([]domain.Meal, 0, len(wire.Meals))}
	for i, m := range wire.Meals {
		path := fmt.Sprintf("meals[%d]", i)
		if !domain.IsOneOf(m.Type, domain.MealTypes) {
			return nil, fmt.Errorf("'%s.type' must be one of %v, got %q", path, domain.MealTypes, m.Type)
		}
		if task != nil && m.Type != params.MealSlots[i].Type {
			return nil, fmt.Errorf("'%s.type' must be %s (meal types must follow meal_slots order %v), got %s", path, params.MealSlots[i].Type, params.MealSlotTypes(), m.Type)
		}
		recipe, err := m.Recipe.toDomain(path + ".recipe")
		if err != nil {
			return nil, err
		}
		resp.Meals = append(resp.Meals, domain.Meal{Type: m.Type, Recipe: recipe})
	}

	return resp, nil
}

func (s *DietDayStrategy) SchemaDefinition() string {
	return `{
  "day_of_week": "MONDAY | ... | SUNDAY (must equal the requested day)",
  "meals": [
    {
      "type": "BREAKFAST | LUNCH | DINNER | SNACK (one meal per requested slot, same order)",
      "recipe": ` + indentFragment(recipeSchemaFragment, "      ") + `
    }
  ]
}`
}

func (s *DietDayStrategy) SchemaDefinitionForTask(task *domain.TaskPayload) string {
	var params domain.DietDayParams
	_ = decodeParams(task, &params)
	return schemaWithConstraints(s.SchemaDefinition(), s.constraints(params))
}
