package strategy

import (
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/All-Fitness-UNAL/llm-service/internal/domain"
	"github.com/All-Fitness-UNAL/llm-service/internal/openrouter"
	"github.com/All-Fitness-UNAL/llm-service/internal/prompt"
)

// RecipeAlternativeStrategy handles GENERATE_RECIPE_ALTERNATIVE requests.
type RecipeAlternativeStrategy struct {
	tm *prompt.TemplateManager
}

// NewRecipeAlternativeStrategy creates a new RecipeAlternativeStrategy.
func NewRecipeAlternativeStrategy(tm *prompt.TemplateManager) *RecipeAlternativeStrategy {
	return &RecipeAlternativeStrategy{tm: tm}
}

func (s *RecipeAlternativeStrategy) RequestType() domain.RequestType {
	return domain.RequestTypeRecipeAlternative
}

func (s *RecipeAlternativeStrategy) BuildMessages(task *domain.TaskPayload) ([]openrouter.ChatMessage, error) {
	var params domain.RecipeAlternativeParams
	if err := task.DecodeParameters(&params); err != nil {
		return nil, err
	}

	return renderPlanMessages(s.tm, "recipe_alternative_v1.tmpl", planView{
		TaskPayload: task,
		Params:      params,
		Constraints: s.constraints(params),
	})
}

func (s *RecipeAlternativeStrategy) constraints(params domain.RecipeAlternativeParams) string {
	return formatConstraints(domain.RequestTypeRecipeAlternative,
		constraintLine{"REASON", params.Reason},
		constraintLine{"MEAL_TYPE", params.MealType},
		constraintLine{"MEAL_TARGET_KCAL", strconv.Itoa(params.MealTargetKcal)},
		constraintLine{"CURRENT_NAME", params.CurrentRecipe.Name},
		constraintLine{"NAME_MUST_DIFFER_FROM_CURRENT", "true"},
	)
}

func (s *RecipeAlternativeStrategy) ValidateAndParse(raw []byte) (interface{}, error) {
	return s.ValidateAndParseForTask(nil, raw)
}

func (s *RecipeAlternativeStrategy) ValidateAndParseForTask(task *domain.TaskPayload, raw []byte) (interface{}, error) {
	var params domain.RecipeAlternativeParams
	if err := decodeParams(task, &params); err != nil {
		return nil, err
	}

	cleaned := CleanJSONResponse(string(raw))

	var wire struct {
		Recipe *wireRecipe `json:"recipe"`
	}
	if err := json.Unmarshal(cleaned, &wire); err != nil {
		return nil, fmt.Errorf("json unmarshal failed: %w", err)
	}

	recipe, err := wire.Recipe.toDomain("recipe")
	if err != nil {
		return nil, err
	}
	if task != nil && sameName(recipe.Name, params.CurrentRecipe.Name) {
		return nil, fmt.Errorf("'recipe.name' must differ from the current recipe %q", params.CurrentRecipe.Name)
	}

	return domain.RecipeAlternative{Recipe: recipe}, nil
}

func (s *RecipeAlternativeStrategy) SchemaDefinition() string {
	return `{
  "recipe": ` + indentFragment(recipeSchemaFragment, "  ") + `
}`
}

func (s *RecipeAlternativeStrategy) SchemaDefinitionForTask(task *domain.TaskPayload) string {
	var params domain.RecipeAlternativeParams
	_ = decodeParams(task, &params)
	return schemaWithConstraints(s.SchemaDefinition(), s.constraints(params))
}
